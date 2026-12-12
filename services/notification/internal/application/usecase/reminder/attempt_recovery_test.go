package reminder

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type authorityDouble struct {
	authorize func(context.Context, entity.ReminderBinding) (entity.AttemptState, error)
	resolve   func(context.Context, entity.ReminderBinding, bool) (entity.AttemptState, error)
	report    func(context.Context, entity.OutcomeEvidence) (entity.AttemptState, error)
}

func (d authorityDouble) Authorize(c context.Context, b entity.ReminderBinding) (entity.AttemptState, error) {
	return d.authorize(c, b)
}
func (d authorityDouble) Resolve(c context.Context, b entity.ReminderBinding, s bool) (entity.AttemptState, error) {
	return d.resolve(c, b, s)
}
func (d authorityDouble) RecordOutcome(c context.Context, o entity.OutcomeEvidence) (entity.AttemptState, error) {
	return d.report(c, o)
}
func binding() entity.ReminderBinding {
	return entity.ReminderBinding{Fence: entity.Fence{DeliveryID: uuid.New(), AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 7}, ReminderID: uuid.New(), ContestID: uuid.New(), RecipientID: uuid.New(), ScheduleRevision: 9, Channel: entity.Email, Kind: entity.ThirtyMinute, StartsAt: time.Date(2030, 1, 2, 9, 0, 0, 123456789, time.UTC)}
}
func unknown(b entity.ReminderBinding) entity.AttemptState {
	return entity.AttemptState{Decision: entity.ReminderDecision{Binding: b, Decision: entity.DecisionUnknown, Category: entity.RecoveryUnknown}}
}
func deferred(b entity.ReminderBinding, rev int64) entity.AttemptState {
	s := unknown(b)
	s.Decision.Decision = entity.DecisionDeferred
	s.Decision.Category = entity.PredecessorUnresolved
	s.Decision.Revision = rev
	s.Decision.ObservedAt = b.StartsAt.Add(-time.Minute)
	return s
}
func granted(b entity.ReminderBinding, rev int64) entity.AttemptState {
	s := deferred(b, rev)
	s.Decision.Decision = entity.DecisionGranted
	s.Decision.Category = entity.Eligible
	s.Decision.Grant = &entity.Grant{ID: uuid.New(), AuthorizedAt: b.StartsAt.Add(-time.Minute), StartsAt: b.StartsAt, NotAfter: b.StartsAt.Add(-30 * time.Second)}
	return s
}
func outcome(s entity.AttemptState, value entity.Outcome, rev int64) entity.AttemptState {
	s = clone(s)
	o := entity.OutcomeEvidence{ID: uuid.New(), Binding: s.Decision.Binding, GrantID: s.Decision.Grant.ID, Outcome: value, RecordedAt: s.Decision.Grant.AuthorizedAt.Add(time.Second), OutcomeRevision: rev}
	if rev > 0 {
		o.ContestCommittedAt = o.RecordedAt.Add(time.Second)
	}
	s.Outcome = &o
	return s
}
func observe(t *testing.T, b entity.ReminderBinding, next entity.AttemptState) *AttemptRecovery {
	t.Helper()
	return NewAttemptRecovery(authorityDouble{resolve: func(_ context.Context, got entity.ReminderBinding, _ bool) (entity.AttemptState, error) {
		if !sameBinding(b, got) {
			t.Fatal("attempt binding changed")
		}
		return clone(next), nil
	}})
}
func expectError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error=%v, want %v", err, want)
	}
}

func TestAttemptLostAuthorizeRecoversSameAttempt(t *testing.T) {
	b := binding()
	want := granted(b, 2)
	calls := []string{}
	r := NewAttemptRecovery(authorityDouble{
		authorize: func(ctx context.Context, got entity.ReminderBinding) (entity.AttemptState, error) {
			calls = append(calls, "authorize")
			if !sameBinding(b, got) {
				t.Fatal("new binding")
			}
			end, ok := ctx.Deadline()
			if !ok || time.Until(end) > 2*time.Second {
				t.Fatal("unbounded call")
			}
			return entity.AttemptState{}, errors.New("private unavailable marker")
		},
		resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
			calls = append(calls, "resolve")
			if seal || !sameBinding(b, got) {
				t.Fatal("recovery changed identity/intent")
			}
			return want, nil
		},
	})
	got, err := r.Authorize(context.Background(), b, deferred(b, 1))
	if err != nil {
		t.Fatal(err)
	}
	if !sameDecision(got.Decision, want.Decision) || !reflect.DeepEqual(calls, []string{"authorize", "resolve"}) {
		t.Fatal("same-attempt recovery failed")
	}
	got.Decision.Grant.ID = uuid.Nil
	if want.Decision.Grant.ID == uuid.Nil {
		t.Fatal("returned pointer aliases dependency evidence")
	}
}
func TestAttemptLostAuthorizeUnknownDoesNotProveNoGrant(t *testing.T) {
	b := binding()
	r := NewAttemptRecovery(authorityDouble{authorize: func(context.Context, entity.ReminderBinding) (entity.AttemptState, error) {
		return entity.AttemptState{}, domain.ErrUnavailable
	}, resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
		if seal || !sameBinding(got, b) {
			t.Fatal("automatic seal or replacement")
		}
		return unknown(b), nil
	}})
	s, err := r.Authorize(context.Background(), b, unknown(b))
	if err != nil {
		t.Fatal(err)
	}
	if s.Decision.Decision != entity.DecisionUnknown || s.Decision.Grant != nil {
		t.Fatal("unknown gained authority")
	}
}
func TestAttemptDeferredReevaluationAndSealRace(t *testing.T) {
	b := binding()
	old := deferred(b, 1)
	for _, kind := range []entity.DecisionClass{entity.DecisionGranted, entity.DecisionClosed, entity.DecisionDenied} {
		t.Run(string(kind), func(t *testing.T) {
			next := granted(b, 2)
			if kind != entity.DecisionGranted {
				next = deferred(b, 2)
				next.Decision.Decision = kind
				next.Decision.Category = entity.Sealed
				if kind == entity.DecisionDenied {
					next.Decision.Category = entity.RegistrationIneligible
				}
			}
			r := NewAttemptRecovery(authorityDouble{resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
				if !seal || !sameBinding(got, b) {
					t.Fatal("wrong seal binding")
				}
				return next, nil
			}})
			got, err := r.Resolve(context.Background(), b, old, true)
			if err != nil || !sameDecision(got.Decision, next.Decision) {
				t.Fatalf("race result lost: %v", err)
			}
		})
	}
}
func TestAttemptLostSealRecoversSameAttempt(t *testing.T) {
	b := binding()
	b.PredecessorID = uuid.New()
	old := deferred(b, 1)
	closed := deferred(b, 2)
	closed.Decision.Decision = entity.DecisionClosed
	closed.Decision.Category = entity.Sealed

	for _, tc := range []struct {
		name  string
		known entity.AttemptState
		reply entity.AttemptState
	}{
		{"seal won", old, closed},
		{"authorize won", old, granted(b, 2)},
		{"still deferred", old, old},
		{"still unknown", unknown(b), unknown(b)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []bool
			r := NewAttemptRecovery(authorityDouble{
				resolve: func(ctx context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
					if !sameBinding(got, b) {
						t.Fatal("seal recovery changed the admitted binding")
					}
					if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 2*time.Second {
						t.Fatal("seal recovery used an unbounded call")
					}
					calls = append(calls, seal)
					if seal {
						return entity.AttemptState{}, context.DeadlineExceeded
					}
					return tc.reply, nil
				},
			})
			got, err := r.Resolve(context.Background(), b, tc.known, true)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(calls, []bool{true, false}) || !sameDecision(got.Decision, tc.reply.Decision) {
				t.Fatal("expected one seal and one observation returning the authoritative state unchanged")
			}
		})
	}
}

func TestAttemptRejectedSealDoesNotObserve(t *testing.T) {
	b := binding()
	for _, failure := range []error{domain.ErrForbidden, domain.ErrStaleFence, domain.ErrConflict} {
		t.Run(failure.Error(), func(t *testing.T) {
			r := NewAttemptRecovery(authorityDouble{
				resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
					if !seal || !sameBinding(got, b) {
						t.Fatal("rejected seal must not be retried or observed")
					}
					return entity.AttemptState{}, failure
				},
			})
			_, err := r.Resolve(context.Background(), b, unknown(b), true)
			expectError(t, err, failure)
		})
	}
}

func TestAttemptDeferredPredecessorReevaluatesSameBinding(t *testing.T) {
	b := binding()
	b.PredecessorID = uuid.New()
	waiting := deferred(b, 1)
	firstGrant := granted(b, 2)
	calls := 0
	r := NewAttemptRecovery(authorityDouble{
		authorize: func(_ context.Context, got entity.ReminderBinding) (entity.AttemptState, error) {
			if !sameBinding(got, b) {
				t.Fatal("reevaluation replaced the attempt, predecessor or fence")
			}
			calls++
			if calls == 1 {
				return waiting, nil
			}
			return firstGrant, nil
		},
	})

	deferredState, err := r.Authorize(context.Background(), b, unknown(b))
	if err != nil || !sameDecision(deferredState.Decision, waiting.Decision) || deferredState.Decision.Grant != nil {
		t.Fatalf("first assessment must retain the deferred attempt without a grant: %v", err)
	}
	got, err := r.Authorize(context.Background(), b, deferredState)
	if err != nil || !sameDecision(got.Decision, firstGrant.Decision) || calls != 2 {
		t.Fatalf("expected the first grant for the same attempt after reevaluation: %v", err)
	}
}

func TestAttemptTerminalAuthorizeIsAuditOnlyAndDoesNotRenew(t *testing.T) {
	b := binding()
	s := granted(b, 1)
	r := NewAttemptRecovery(authorityDouble{})
	got, err := r.Authorize(context.Background(), b, s)
	if err != nil || !sameDecision(got.Decision, s.Decision) {
		t.Fatal("immutable grant was renewed")
	}
}
func TestAttemptBindingMismatchEveryFieldFailsClosed(t *testing.T) {
	b := binding()
	old := unknown(b)
	changes := map[string]func(*entity.ReminderBinding){
		"delivery": func(v *entity.ReminderBinding) { v.Fence.DeliveryID = uuid.New() }, "attempt": func(v *entity.ReminderBinding) { v.Fence.AttemptID = uuid.New() }, "owner": func(v *entity.ReminderBinding) { v.Fence.OwnerID = uuid.New() }, "generation": func(v *entity.ReminderBinding) { v.Fence.Generation++ }, "reminder": func(v *entity.ReminderBinding) { v.ReminderID = uuid.New() }, "contest": func(v *entity.ReminderBinding) { v.ContestID = uuid.New() }, "recipient": func(v *entity.ReminderBinding) { v.RecipientID = uuid.New() }, "predecessor": func(v *entity.ReminderBinding) { v.PredecessorID = uuid.New() }, "revision": func(v *entity.ReminderBinding) { v.ScheduleRevision++ }, "channel": func(v *entity.ReminderBinding) { v.Channel = entity.InApp }, "kind": func(v *entity.ReminderBinding) { v.Kind = "other" }, "start_nanosecond": func(v *entity.ReminderBinding) { v.StartsAt = v.StartsAt.Add(time.Nanosecond) },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			next := granted(b, 1)
			change(&next.Decision.Binding)
			_, err := observe(t, b, next).Resolve(context.Background(), b, old, false)
			expectError(t, err, domain.ErrConflict)
			if old.Decision.Decision != entity.DecisionUnknown {
				t.Fatal("durable evidence mutated")
			}
		})
	}
}
func TestAttemptMalformedAdmissionMakesNoCalls(t *testing.T) {
	for _, change := range []func(*entity.ReminderBinding){func(v *entity.ReminderBinding) { v.Fence.AttemptID = uuid.Nil }, func(v *entity.ReminderBinding) { v.Fence.DeliveryID = uuid.Nil }, func(v *entity.ReminderBinding) { v.Fence.OwnerID = uuid.Nil }, func(v *entity.ReminderBinding) { v.ContestID = uuid.Nil }, func(v *entity.ReminderBinding) { v.RecipientID = uuid.Nil }, func(v *entity.ReminderBinding) { v.ReminderID = uuid.Nil }, func(v *entity.ReminderBinding) { v.Fence.Generation = 0 }, func(v *entity.ReminderBinding) { v.ScheduleRevision = 0 }, func(v *entity.ReminderBinding) { v.StartsAt = time.Time{} }, func(v *entity.ReminderBinding) { v.PredecessorID = v.Fence.AttemptID }, func(v *entity.ReminderBinding) { v.Channel = "bad" }, func(v *entity.ReminderBinding) { v.Kind = "bad" }} {
		b := binding()
		change(&b)
		_, err := NewAttemptRecovery(authorityDouble{}).Authorize(context.Background(), b, unknown(b))
		expectError(t, err, domain.ErrConflict)
	}
	b := binding()
	_, err := NewAttemptRecovery(authorityDouble{}).Authorize(context.Background(), b, unknown(binding()))
	expectError(t, err, domain.ErrConflict)
}
func TestAttemptGrantAndDecisionCorruption(t *testing.T) {
	changes := map[string]func(*entity.AttemptState){"missing_grant": func(s *entity.AttemptState) { s.Decision.Grant = nil }, "zero_grant": func(s *entity.AttemptState) { s.Decision.Grant.ID = uuid.Nil }, "start": func(s *entity.AttemptState) {
		s.Decision.Grant.StartsAt = s.Decision.Grant.StartsAt.Add(time.Nanosecond)
	}, "extended": func(s *entity.AttemptState) {
		s.Decision.Grant.NotAfter = s.Decision.Grant.NotAfter.Add(time.Nanosecond)
	}, "empty_window": func(s *entity.AttemptState) { s.Decision.Grant.NotAfter = s.Decision.Grant.AuthorizedAt }, "after_start": func(s *entity.AttemptState) { s.Decision.Grant.AuthorizedAt = s.Decision.Grant.StartsAt }, "before_trigger": func(s *entity.AttemptState) {
		s.Decision.Grant.AuthorizedAt = s.Decision.Grant.StartsAt.Add(-31 * time.Minute)
	}, "revision": func(s *entity.AttemptState) { s.Decision.Revision = 0 }, "observed": func(s *entity.AttemptState) { s.Decision.ObservedAt = time.Time{} }, "category": func(s *entity.AttemptState) { s.Decision.Category = "private unsupported" }, "class": func(s *entity.AttemptState) { s.Decision.Decision = "other" }, "grant_on_deferral": func(s *entity.AttemptState) { s.Decision.Decision = entity.DecisionDeferred }, "retry_on_grant": func(s *entity.AttemptState) { v := s.Decision.ObservedAt.Add(time.Second); s.Decision.RetryAfter = &v }}
	b := binding()
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			next := granted(b, 1)
			change(&next)
			_, err := observe(t, b, next).Resolve(context.Background(), b, unknown(b), false)
			expectError(t, err, domain.ErrConflict)
		})
	}
}
func TestAttemptOutOfOrderAndImmutableDecisionHistory(t *testing.T) {
	b := binding()
	known := granted(b, 3)
	old := deferred(b, 2)
	got, err := observe(t, b, old).Resolve(context.Background(), b, known, false)
	if err != nil || !sameDecision(got.Decision, known.Decision) {
		t.Fatal("older deferral regressed grant")
	}
	for _, change := range []func(*entity.AttemptState){func(s *entity.AttemptState) { s.Decision.Grant.ID = uuid.New() }, func(s *entity.AttemptState) {
		s.Decision.Grant.NotAfter = s.Decision.Grant.NotAfter.Add(-time.Nanosecond)
	}, func(s *entity.AttemptState) { s.Decision.Revision++ }, func(s *entity.AttemptState) { s.Decision.ObservedAt = s.Decision.ObservedAt.Add(time.Nanosecond) }} {
		next := clone(known)
		change(&next)
		_, err := observe(t, b, next).Resolve(context.Background(), b, known, false)
		expectError(t, err, domain.ErrConflict)
	}
	next := clone(known)
	next.Decision.Decision = entity.DecisionDeferred
	next.Decision.Grant = nil
	next.Decision.Category = entity.ScheduleUnconfirmed
	_, err = observe(t, b, next).Resolve(context.Background(), b, known, false)
	expectError(t, err, domain.ErrConflict)
	_, err = observe(t, b, unknown(b)).Resolve(context.Background(), b, known, false)
	expectError(t, err, domain.ErrUnavailable)
	// A prior terminal grant cannot coexist with a later deferral either.
	_, err = observe(t, b, known).Resolve(context.Background(), b, deferred(b, 4), false)
	expectError(t, err, domain.ErrConflict)
}
func TestAttemptOutcomeRevisionIsIndependentAndReplayExact(t *testing.T) {
	b := binding()
	local := outcome(granted(b, 100), entity.RelayAccepted, 0)
	remote := clone(local)
	remote.Outcome.OutcomeRevision = 1
	remote.Outcome.ContestCommittedAt = local.Outcome.RecordedAt.Add(time.Second)
	r := NewAttemptRecovery(authorityDouble{report: func(_ context.Context, got entity.OutcomeEvidence) (entity.AttemptState, error) {
		if !sameOutcome(got, *local.Outcome) {
			t.Fatal("local evidence rewritten")
		}
		return clone(remote), nil
	}})
	got, err := r.Report(context.Background(), b, local, *local.Outcome)
	if err != nil || !sameOutcome(*got.Outcome, *remote.Outcome) {
		t.Fatalf("outcome revision compared to decision: %v", err)
	}
	replay, err := observe(t, b, remote).Resolve(context.Background(), b, got, false)
	if err != nil || !sameOutcome(*replay.Outcome, *got.Outcome) {
		t.Fatal("identical replay rejected")
	}
	for _, change := range []func(*entity.AttemptState){func(s *entity.AttemptState) { s.Outcome.ID = uuid.New() }, func(s *entity.AttemptState) { s.Outcome.GrantID = uuid.New() }, func(s *entity.AttemptState) { s.Outcome.Outcome = entity.Indeterminate }, func(s *entity.AttemptState) { s.Outcome.RecordedAt = s.Outcome.RecordedAt.Add(time.Nanosecond) }, func(s *entity.AttemptState) {
		s.Outcome.ContestCommittedAt = s.Outcome.ContestCommittedAt.Add(time.Nanosecond)
	}, func(s *entity.AttemptState) { s.Outcome.OutcomeRevision++ }} {
		next := clone(remote)
		change(&next)
		_, err := observe(t, b, next).Resolve(context.Background(), b, remote, false)
		expectError(t, err, domain.ErrConflict)
	}
}
func TestAttemptLostReportObservesWithoutResending(t *testing.T) {
	b := binding()
	local := outcome(granted(b, 2), entity.Indeterminate, 0)
	remote := clone(local)
	remote.Outcome.OutcomeRevision = 8
	remote.Outcome.ContestCommittedAt = local.Outcome.RecordedAt.Add(time.Second)
	reports, resolves := 0, 0
	r := NewAttemptRecovery(authorityDouble{report: func(context.Context, entity.OutcomeEvidence) (entity.AttemptState, error) {
		reports++
		return entity.AttemptState{}, domain.ErrUnavailable
	}, resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
		resolves++
		if seal || !sameBinding(got, b) {
			t.Fatal("report recovery changed binding")
		}
		return remote, nil
	}})
	got, err := r.Report(context.Background(), b, local, *local.Outcome)
	if err != nil || got.Outcome.Outcome != entity.Indeterminate || reports != 1 || resolves != 1 {
		t.Fatalf("lost report recovery failed: %v", err)
	}
	// A successful lookup without stored outcome is not an ACK or resend permission.
	r.authority = authorityDouble{report: func(context.Context, entity.OutcomeEvidence) (entity.AttemptState, error) {
		return entity.AttemptState{}, domain.ErrUnavailable
	}, resolve: func(context.Context, entity.ReminderBinding, bool) (entity.AttemptState, error) {
		s := clone(remote)
		s.Outcome = nil
		return s, nil
	}}
	_, err = r.Report(context.Background(), b, local, *local.Outcome)
	expectError(t, err, domain.ErrUnavailable)
}
func TestAttemptReportRequiresDurableLocalEvidence(t *testing.T) {
	b := binding()
	g := granted(b, 1)
	local := outcome(g, entity.RelayAccepted, 0)
	r := NewAttemptRecovery(authorityDouble{})
	_, err := r.Report(context.Background(), b, g, *local.Outcome)
	expectError(t, err, domain.ErrConflict)
	changed := *local.Outcome
	changed.Outcome = entity.Indeterminate
	_, err = r.Report(context.Background(), b, local, changed)
	expectError(t, err, domain.ErrConflict)
	changed = *local.Outcome
	changed.OutcomeRevision = 1
	changed.ContestCommittedAt = changed.RecordedAt
	_, err = r.Report(context.Background(), b, local, changed)
	expectError(t, err, domain.ErrConflict)
}
func TestAttemptChannelOutcomeValidation(t *testing.T) {
	outcomes := []entity.Outcome{entity.NotStarted, entity.TransientNotAccepted, entity.PermanentNotAccepted, entity.RelayAccepted, entity.Indeterminate, entity.EffectCommitted, entity.EffectNotCommitted, "bad"}
	for _, channel := range []entity.Channel{entity.Email, entity.InApp} {
		for _, value := range outcomes {
			t.Run(string(channel)+"/"+string(value), func(t *testing.T) {
				b := binding()
				b.Channel = channel
				s := outcome(granted(b, 1), value, 1)
				_, err := observe(t, b, s).Resolve(context.Background(), b, unknown(b), false)
				if value.ValidFor(channel) {
					if err != nil {
						t.Fatal(err)
					}
				} else {
					expectError(t, err, domain.ErrConflict)
				}
			})
		}
	}
}
func TestAttemptCancellationDeadlinesAndSanitizedFailures(t *testing.T) {
	b := binding()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewAttemptRecovery(authorityDouble{}).Authorize(ctx, b, unknown(b))
	expectError(t, err, context.Canceled)
	expired, stop := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer stop()
	_, err = NewAttemptRecovery(authorityDouble{}).Resolve(expired, b, unknown(b), true)
	expectError(t, err, context.DeadlineExceeded)
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	r := NewAttemptRecovery(authorityDouble{authorize: func(context.Context, entity.ReminderBinding) (entity.AttemptState, error) {
		cancel()
		return entity.AttemptState{}, context.Canceled
	}})
	_, err = r.Authorize(ctx, b, unknown(b))
	expectError(t, err, context.Canceled) // nil Resolve would panic on an extra call.
	for _, failure := range []error{domain.ErrForbidden, domain.ErrUnauthenticated, domain.ErrStaleFence, domain.ErrConflict, domain.ErrUnapproved} {
		r := NewAttemptRecovery(authorityDouble{authorize: func(context.Context, entity.ReminderBinding) (entity.AttemptState, error) {
			return entity.AttemptState{}, failure
		}})
		_, err = r.Authorize(context.Background(), b, unknown(b))
		expectError(t, err, failure)
	}
	r = NewAttemptRecovery(authorityDouble{resolve: func(context.Context, entity.ReminderBinding, bool) (entity.AttemptState, error) {
		return entity.AttemptState{}, errors.New("sensitive-marker")
	}})
	_, err = r.Resolve(context.Background(), b, unknown(b), false)
	expectError(t, err, domain.ErrUnavailable)
	if strings.Contains(err.Error(), "sensitive-marker") {
		t.Fatal("private error escaped")
	}
}
func TestAttemptConcurrentCallersDoNotShareMutableEvidence(t *testing.T) {
	b := binding()
	want := granted(b, 1)
	r := observe(t, b, want)
	var wait sync.WaitGroup
	for i := 0; i < 16; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			got, err := r.Resolve(context.Background(), b, unknown(b), false)
			if err != nil {
				t.Error(err)
				return
			}
			got.Decision.Grant.ID = uuid.Nil
		}()
	}
	wait.Wait()
	if want.Decision.Grant.ID == uuid.Nil {
		t.Fatal("shared evidence mutated")
	}
}

func TestAttemptDecisionCategoryMatrix(t *testing.T) {
	classes := []entity.DecisionClass{entity.DecisionGranted, entity.DecisionDenied, entity.DecisionDeferred, entity.DecisionClosed, entity.DecisionUnknown, "unsupported"}
	categories := []entity.DecisionCategory{entity.Eligible, entity.ObsoleteRevision, entity.StartReached, entity.RegistrationIneligible, entity.ScheduleUnconfirmed, entity.PredecessorUnresolved, entity.Sealed, entity.RecoveryUnknown, entity.EligibilityUncertain, entity.TriggerPending, entity.RetryBlocked, "unsupported", ""}
	// Explicit expected protocol combinations, independent of the validator.
	allowed := map[entity.DecisionClass]map[entity.DecisionCategory]bool{
		entity.DecisionGranted:  {entity.Eligible: true},
		entity.DecisionDenied:   {entity.ObsoleteRevision: true, entity.StartReached: true, entity.RegistrationIneligible: true},
		entity.DecisionDeferred: {entity.ScheduleUnconfirmed: true, entity.PredecessorUnresolved: true, entity.EligibilityUncertain: true, entity.TriggerPending: true, entity.RetryBlocked: true},
		entity.DecisionClosed:   {entity.Sealed: true},
		entity.DecisionUnknown:  {entity.RecoveryUnknown: true},
	}
	for _, class := range classes {
		for _, category := range categories {
			t.Run(string(class)+"/"+string(category), func(t *testing.T) {
				b := binding()
				next := deferred(b, 1)
				if class == entity.DecisionGranted {
					next = granted(b, 1)
				}
				if class == entity.DecisionUnknown {
					next = unknown(b)
				}
				next.Decision.Decision = class
				next.Decision.Category = category
				got, err := observe(t, b, next).Resolve(context.Background(), b, unknown(b), false)
				if allowed[class][category] {
					if err != nil || !sameDecision(got.Decision, next.Decision) {
						t.Fatalf("valid assessment rejected: %v", err)
					}
				} else {
					expectError(t, err, domain.ErrConflict)
					// Reject corrupt stored evidence before cached terminal shortcuts or any RPC.
					_, err = NewAttemptRecovery(authorityDouble{}).Authorize(context.Background(), b, next)
					expectError(t, err, domain.ErrConflict)
				}
			})
		}
	}
}

func TestAttemptUnknownCannotCarryObservationAuthority(t *testing.T) {
	for _, channel := range []entity.Channel{entity.InApp, entity.Email} {
		t.Run(string(channel), func(t *testing.T) {
			b := binding()
			b.Channel = channel
			invalid := unknown(b)
			invalid.Decision.ObservedAt = b.StartsAt.Add(-time.Minute)
			// Reject malformed primary evidence before any call, including an
			// Authorize that might otherwise turn UNKNOWN into a new assessment.
			_, err := NewAttemptRecovery(authorityDouble{}).Authorize(context.Background(), b, invalid)
			expectError(t, err, domain.ErrConflict)
			// A remote absence observation also cannot invent committed timing.
			_, err = observe(t, b, invalid).Resolve(context.Background(), b, unknown(b), false)
			expectError(t, err, domain.ErrConflict)
		})
	}
}

func TestAttemptTimestampRangeUsesUTCInstant(t *testing.T) {
	east := time.FixedZone("east", 14*60*60)
	west := time.FixedZone("west", -12*60*60)
	for _, tc := range []struct {
		name  string
		start time.Time
		valid bool
	}{
		{"local year one but UTC year zero", time.Date(1, 1, 1, 0, 0, 0, 1, east), false},
		{"local year 9999 but UTC year 10000", time.Date(9999, 12, 31, 23, 59, 59, 999999999, west), false},
		{"UTC minimum plus one nanosecond", time.Date(1, 1, 1, 0, 0, 0, 1, time.UTC), true},
		{"UTC maximum nanosecond", time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC), true},
		{"local year zero but valid UTC instant", time.Date(1, 1, 1, 0, 0, 0, 1, time.UTC).In(west), true},
		{"local year 10000 but valid UTC instant", time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC).In(east), true},
		{"nanosecond binding in another zone", binding().StartsAt.In(east), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := binding()
			b.StartsAt = tc.start
			calls := 0
			r := NewAttemptRecovery(authorityDouble{resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
				calls++
				if seal || !got.StartsAt.Equal(tc.start) {
					t.Fatal("recovery changed immutable instant")
				}
				return unknown(got), nil
			}})
			got, err := r.Resolve(context.Background(), b, unknown(b), false)
			if !tc.valid {
				expectError(t, err, domain.ErrConflict)
				if calls != 0 {
					t.Fatal("invalid native timestamp reached authority")
				}
			} else if err != nil || calls != 1 || !got.Decision.Binding.StartsAt.Equal(tc.start) {
				t.Fatalf("valid native instant rejected or changed: calls=%d error=%v", calls, err)
			}
		})
	}
}

func TestAttemptAuthoritativeGrantDeadlineFormula(t *testing.T) {
	for _, beforeStart := range []time.Duration{time.Minute, 30 * time.Second, 10 * time.Second} {
		t.Run(beforeStart.String(), func(t *testing.T) {
			b := binding()
			valid := granted(b, 1)
			g := valid.Decision.Grant
			g.AuthorizedAt = b.StartsAt.Add(-beforeStart)
			expected := g.AuthorizedAt.Add(30 * time.Second)
			if b.StartsAt.Before(expected) {
				expected = b.StartsAt
			}
			g.NotAfter = expected
			got, err := observe(t, b, valid).Resolve(context.Background(), b, unknown(b), false)
			if err != nil || !sameGrant(got.Decision.Grant, g) {
				t.Fatalf("exact formula rejected: %v", err)
			}
			for _, offset := range []time.Duration{-time.Nanosecond, time.Nanosecond, -time.Second, time.Second} {
				t.Run(offset.String(), func(t *testing.T) {
					invalid := clone(valid)
					invalid.Decision.Grant.NotAfter = expected.Add(offset)
					_, err := observe(t, b, invalid).Resolve(context.Background(), b, unknown(b), false)
					expectError(t, err, domain.ErrConflict)
					// The same invalid window must not bypass checks as cached primary evidence.
					_, err = NewAttemptRecovery(authorityDouble{}).Authorize(context.Background(), b, invalid)
					expectError(t, err, domain.ErrConflict)
				})
			}
		})
	}
}

func TestAttemptLocalCallDeadlineDoesNotChangeAuthoritativeGrant(t *testing.T) {
	b := binding()
	b.StartsAt = time.Now().Add(time.Hour).UTC()
	valid := granted(b, 1)
	r := NewAttemptRecovery(authorityDouble{authorize: func(ctx context.Context, got entity.ReminderBinding) (entity.AttemptState, error) {
		deadline, ok := ctx.Deadline()
		if !ok || !deadline.Before(valid.Decision.Grant.NotAfter) {
			t.Fatal("missing shorter local operation deadline")
		}
		if !sameBinding(got, b) {
			t.Fatal("binding changed")
		}
		return valid, nil
	}})
	got, err := r.Authorize(context.Background(), b, unknown(b))
	if err != nil || !sameGrant(got.Decision.Grant, valid.Decision.Grant) {
		t.Fatalf("local deadline rewrote immutable grant: %v", err)
	}
}

func TestAttemptSuccessfulSealRejectsNonterminalResponse(t *testing.T) {
	b := binding()
	for _, tc := range []struct {
		name            string
		known, response entity.AttemptState
	}{
		{"unknown", unknown(b), unknown(b)},
		{"deferred", deferred(b, 1), deferred(b, 2)},
		{"stale deferral after grant", granted(b, 3), deferred(b, 2)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			r := NewAttemptRecovery(authorityDouble{
				resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
					calls++
					if !seal || !sameBinding(got, b) {
						t.Fatal("explicit seal changed the binding or sent an observation")
					}
					return tc.response, nil
				},
			})
			got, err := r.Resolve(context.Background(), b, tc.known, true)
			expectError(t, err, domain.ErrConflict)
			if got != (entity.AttemptState{}) || calls != 1 {
				t.Fatal("malformed seal success yielded evidence or triggered recovery")
			}
		})
	}
}

func TestAttemptDeferredRetryHintMustBeInsideExclusiveWindow(t *testing.T) {
	b := binding()
	known := deferred(b, 1)
	for _, tc := range []struct {
		name  string
		hint  time.Time
		valid bool
	}{
		{"older than observation", known.Decision.ObservedAt.Add(-time.Nanosecond), false},
		{"equal to observation", known.Decision.ObservedAt, false},
		{"one nanosecond after observation", known.Decision.ObservedAt.Add(time.Nanosecond), true},
		{"one nanosecond before start", b.StartsAt.Add(-time.Nanosecond), true},
		{"equal to start", b.StartsAt, false},
		{"after start", b.StartsAt.Add(time.Nanosecond), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply := deferred(b, 2)
			reply.Decision.RetryAfter = &tc.hint
			got, err := observe(t, b, reply).Resolve(context.Background(), b, known, false)
			if !tc.valid {
				expectError(t, err, domain.ErrConflict)
				if got != (entity.AttemptState{}) {
					t.Fatal("invalid retry hint yielded evidence")
				}
				return
			}
			if err != nil || !sameDecision(got.Decision, reply.Decision) || got.Outcome != nil {
				t.Fatalf("valid deferral changed or acquired authority: %v", err)
			}
		})
	}
}

func TestAttemptLostReportRejectsConflictingOutcomeBinding(t *testing.T) {
	b := binding()
	b.PredecessorID = uuid.New()
	local := outcome(granted(b, 8), entity.Indeterminate, 0)
	stored := clone(local)
	stored.Outcome.OutcomeRevision = 1
	stored.Outcome.ContestCommittedAt = stored.Outcome.RecordedAt.Add(time.Nanosecond)

	for _, tc := range []struct {
		name   string
		change func(*entity.OutcomeEvidence)
	}{
		{"immutable start at nanosecond precision", func(e *entity.OutcomeEvidence) {
			e.Binding.StartsAt = e.Binding.StartsAt.Add(time.Nanosecond)
		}},
		{"predecessor", func(e *entity.OutcomeEvidence) { e.Binding.PredecessorID = uuid.Nil }},
		{"worker generation", func(e *entity.OutcomeEvidence) { e.Binding.Fence.Generation++ }},
		{"worker owner", func(e *entity.OutcomeEvidence) { e.Binding.Fence.OwnerID = uuid.New() }},
		{"channel", func(e *entity.OutcomeEvidence) { e.Binding.Channel = entity.InApp }},
		{"terminal email outcome", func(e *entity.OutcomeEvidence) { e.Outcome = entity.RelayAccepted }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := *local.Outcome
			reply := clone(stored)
			tc.change(reply.Outcome)
			reports, observations := 0, 0
			r := NewAttemptRecovery(authorityDouble{
				report: func(_ context.Context, got entity.OutcomeEvidence) (entity.AttemptState, error) {
					reports++
					if !sameOutcome(got, original) {
						t.Fatal("report changed the original attempt evidence")
					}
					return entity.AttemptState{}, domain.ErrUnavailable
				},
				resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
					observations++
					if seal || !sameBinding(got, b) {
						t.Fatal("lost report changed the recovery binding or intent")
					}
					return reply, nil
				},
			})
			got, err := r.Report(context.Background(), b, local, original)
			expectError(t, err, domain.ErrConflict)
			if got != (entity.AttemptState{}) || reports != 1 || observations != 1 || !sameOutcome(*local.Outcome, original) {
				t.Fatal("conflicting observation yielded evidence, retried a report or modified local state")
			}
		})
	}
}

func TestAttemptReportDiscardsLateOutcomeAfterCallerCancellation(t *testing.T) {
	b := binding()
	local := outcome(granted(b, 7), entity.RelayAccepted, 0)
	stored := clone(local)
	stored.Outcome.OutcomeRevision = 1
	stored.Outcome.ContestCommittedAt = stored.Outcome.RecordedAt.Add(time.Nanosecond)

	for _, stage := range []string{"report", "resolve"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reports, observations := 0, 0
			r := NewAttemptRecovery(authorityDouble{
				report: func(context.Context, entity.OutcomeEvidence) (entity.AttemptState, error) {
					reports++
					if stage == "report" {
						cancel()
						return stored, nil
					}
					return entity.AttemptState{}, domain.ErrUnavailable
				},
				resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
					observations++
					if seal || !sameBinding(got, b) {
						t.Fatal("late response changed the recovery attempt")
					}
					cancel()
					return stored, nil
				},
			})
			got, err := r.Report(ctx, b, local, *local.Outcome)
			expectError(t, err, context.Canceled)
			wantObservations := 0
			if stage == "resolve" {
				wantObservations = 1
			}
			if got != (entity.AttemptState{}) || reports != 1 || observations != wantObservations || local.Outcome.OutcomeRevision != 0 {
				t.Fatal("cancelled operation accepted late evidence or made an extra call")
			}
		})
	}
}

func TestAttemptExpiredTerminalEmailOutcomeReportsAreIdempotent(t *testing.T) {
	for _, value := range []entity.Outcome{entity.RelayAccepted, entity.Indeterminate} {
		t.Run(string(value), func(t *testing.T) {
			b := binding()
			b.StartsAt = time.Now().UTC().Add(-time.Hour)
			local := outcome(granted(b, 100), value, 0)
			stored := clone(local)
			stored.Outcome.OutcomeRevision = 1
			stored.Outcome.ContestCommittedAt = stored.Outcome.RecordedAt.Add(time.Nanosecond)
			original := *local.Outcome
			reports := 0
			r := NewAttemptRecovery(authorityDouble{
				report: func(_ context.Context, got entity.OutcomeEvidence) (entity.AttemptState, error) {
					reports++
					if !sameOutcome(got, original) {
						t.Fatal("explicit report replay changed the original local evidence")
					}
					return stored, nil
				},
			})
			// A crash before local CAS leaves the same evidence available for explicit reporting.
			for i := 0; i < 2; i++ {
				got, err := r.Report(context.Background(), b, local, original)
				if err != nil || !sameDecision(got.Decision, stored.Decision) || got.Outcome == nil || !sameOutcome(*got.Outcome, *stored.Outcome) {
					t.Fatalf("report replay did not return immutable stored evidence: %v", err)
				}
			}
			if reports != 2 || !sameOutcome(*local.Outcome, original) {
				t.Fatal("report replay made an extra call or overwrote the local evidence")
			}
		})
	}
}
