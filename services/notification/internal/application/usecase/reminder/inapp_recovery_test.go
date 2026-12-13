package reminder

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type inAppStoreDouble struct {
	recover func(context.Context, entity.Fence) (entity.AttemptState, error)
}

func (d inAppStoreDouble) RecoverPrimary(c context.Context, f entity.Fence) (entity.AttemptState, error) {
	return d.recover(c, f)
}
func (inAppStoreDouble) Claim(context.Context, uuid.UUID, time.Time) (entity.Fence, error) {
	panic("new attempt allocated")
}
func (inAppStoreDouble) RenewCAS(context.Context, entity.Fence, time.Time) error {
	panic("owner changed")
}
func (inAppStoreDouble) StoreDecisionCAS(context.Context, entity.Fence, entity.ReminderDecision) error {
	panic("recovery wrote decision")
}
func (inAppStoreDouble) BeginLaunchCAS(context.Context, entity.Fence, time.Time) error {
	panic("recovery launched")
}
func (inAppStoreDouble) RecordOutcomeCAS(context.Context, entity.Fence, entity.OutcomeEvidence) error {
	panic("recovery invented outcome")
}
func (inAppStoreDouble) ScheduleKnownSafeRetry(context.Context, entity.Fence, time.Time) error {
	panic("recovery scheduled replacement")
}

type inAppBarrierDouble struct {
	admit func(context.Context, time.Time) (time.Duration, error)
}

func (d inAppBarrierDouble) Admit(c context.Context, t time.Time) (time.Duration, error) {
	return d.admit(c, t)
}

type inAppExecutorTrap struct{}

func (inAppExecutorTrap) CommitAuthorized(context.Context, entity.ReminderBinding, entity.Grant, time.Time) (entity.OutcomeEvidence, error) {
	panic("unproven physical execution")
}
func inAppFixture() (entity.ReminderBinding, entity.AttemptState) {
	b := binding()
	b.Channel = entity.InApp
	b.StartsAt = time.Now().UTC().Add(time.Hour)
	return b, granted(b, 2)
}
func primaryDouble(t *testing.T, b entity.ReminderBinding, state entity.AttemptState) *InAppRecovery {
	t.Helper()
	return NewInAppRecovery(inAppStoreDouble{recover: func(_ context.Context, f entity.Fence) (entity.AttemptState, error) {
		if f != b.Fence {
			t.Error("wrong recovery fence")
		}
		return state, nil
	}}, nil)
}

func TestInAppAbsentOutcomeStaysRecoveringAcrossExpiry(t *testing.T) {
	b, s := inAppFixture()
	// There is no local clock gate on read-only primary recovery after expiry.
	for _, state := range []entity.AttemptState{s, unknown(b), deferred(b, 1)} {
		got, recovering, err := primaryDouble(t, b, state).Recover(context.Background(), b, state)
		if err != nil || !recovering || got.Outcome != nil {
			t.Fatalf("absence became no-effect proof: %v", err)
		}
	}
}
func TestInAppPrimaryRecoversCommittedAndKnownRollbackEvidence(t *testing.T) {
	b, s := inAppFixture()
	for _, value := range []entity.Outcome{entity.EffectCommitted, entity.EffectNotCommitted, entity.NotStarted} {
		t.Run(string(value), func(t *testing.T) {
			next := outcome(s, value, 0)
			got, recovering, err := primaryDouble(t, b, next).Recover(context.Background(), b, s)
			if err != nil || recovering || got.Outcome == nil || !sameOutcome(*got.Outcome, *next.Outcome) {
				t.Fatalf("lost durable evidence: %v", err)
			}
			got.Outcome.ID = uuid.New()
			if sameOutcome(*got.Outcome, *next.Outcome) {
				t.Fatal("mutable primary alias")
			}
		})
	}
}
func TestInAppPrimaryFailsClosedOnBindingAndEvidenceConflicts(t *testing.T) {
	b, s := inAppFixture()
	known := outcome(s, entity.EffectCommitted, 0)
	cases := map[string]entity.AttemptState{
		"missing prior outcome": s,
		"different effect":      outcome(s, entity.EffectCommitted, 0),
		"SMTP uncertainty":      outcome(s, entity.Indeterminate, 0),
		"regressed decision":    granted(b, 1),
	}
	wrong := clone(known)
	wrong.Decision.Binding.Fence.Generation++
	cases["stale owner"] = wrong
	wrong = clone(known)
	wrong.Outcome.GrantID = uuid.New()
	cases["wrong authorization"] = wrong
	wrong = clone(known)
	wrong.Decision.Grant.NotAfter = wrong.Decision.Grant.NotAfter.Add(-time.Nanosecond)
	cases["mutated grant"] = wrong
	wrong = clone(known)
	wrong.Outcome.RecordedAt = wrong.Outcome.RecordedAt.Add(time.Nanosecond)
	cases["changed durable timestamp"] = wrong
	for name, next := range cases {
		t.Run(name, func(t *testing.T) {
			_, recovering, err := primaryDouble(t, b, next).Recover(context.Background(), b, known)
			if err == nil || !recovering {
				t.Fatal("conflicting primary evidence accepted")
			}
		})
	}
}
func TestInAppExecutionDisabledEvenWithPositiveBarrier(t *testing.T) {
	b, s := inAppFixture()
	calls := 0
	barrier := inAppBarrierDouble{admit: func(_ context.Context, deadline time.Time) (time.Duration, error) {
		calls++
		if !deadline.Equal(s.Decision.Grant.NotAfter) {
			t.Error("immutable deadline changed")
		}
		return time.Second, nil
	}}
	if _, err := ExecuteInApp(context.Background(), b, s, s.Decision.Grant.AuthorizedAt, barrier, inAppExecutorTrap{}); !errors.Is(err, domain.ErrUnapproved) {
		t.Fatalf("duration treated as physical authority: %v", err)
	}
	if calls != 1 {
		t.Fatal("barrier not checked")
	}
	for _, now := range []time.Time{s.Decision.Grant.AuthorizedAt.Add(-time.Nanosecond), s.Decision.Grant.NotAfter, s.Decision.Grant.NotAfter.Add(time.Nanosecond)} {
		if _, err := ExecuteInApp(context.Background(), b, s, now, barrier, inAppExecutorTrap{}); !errors.Is(err, domain.ErrDeadline) {
			t.Fatalf("exclusive deadline: %v", err)
		}
	}
	if calls != 1 {
		t.Fatal("expired execution consulted barrier")
	}
	ended := outcome(s, entity.EffectNotCommitted, 0)
	if _, err := ExecuteInApp(context.Background(), b, ended, s.Decision.Grant.AuthorizedAt, barrier, inAppExecutorTrap{}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("terminal attempt reopened")
	}
}
func TestInAppRecoverAndReportIsSameAttemptAndIdempotent(t *testing.T) {
	b, s := inAppFixture()
	local := outcome(s, entity.EffectCommitted, 0)
	remote := clone(local)
	remote.Outcome.OutcomeRevision = 11
	remote.Outcome.ContestCommittedAt = local.Outcome.RecordedAt.Add(time.Second)
	calls := 0
	resolves := 0
	authority := authorityDouble{report: func(_ context.Context, e entity.OutcomeEvidence) (entity.AttemptState, error) {
		calls++
		if !sameOutcome(e, *local.Outcome) {
			t.Error("new evidence")
		}
		return entity.AttemptState{}, errors.New("lost response")
	}, resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
		resolves++
		if !sameBinding(got, b) || seal {
			t.Error("recovery changed attempt")
		}
		return remote, nil
	}}
	r := NewInAppRecovery(inAppStoreDouble{recover: func(context.Context, entity.Fence) (entity.AttemptState, error) { return local, nil }}, authority)
	got, recovering, err := r.RecoverAndReport(context.Background(), b, s)
	if err != nil || recovering || got.Outcome == nil || !sameOutcome(*got.Outcome, *remote.Outcome) || calls != 1 || resolves != 1 {
		t.Fatalf("report recovery: %v", err)
	}
	// Once authoritative report evidence is durable, an ordinary replay is read-only.
	r.store = inAppStoreDouble{recover: func(context.Context, entity.Fence) (entity.AttemptState, error) { return remote, nil }}
	if _, recovering, err = r.RecoverAndReport(context.Background(), b, remote); err != nil || recovering || calls != 1 {
		t.Fatalf("duplicate report: %v", err)
	}
}
func TestInAppMissingReportAndFailedPrimaryCannotOpenReplacement(t *testing.T) {
	b, s := inAppFixture()
	local := outcome(s, entity.EffectCommitted, 0)
	r := NewInAppRecovery(inAppStoreDouble{recover: func(context.Context, entity.Fence) (entity.AttemptState, error) { return local, nil }}, authorityDouble{report: func(context.Context, entity.OutcomeEvidence) (entity.AttemptState, error) { return s, nil }})
	got, recovering, err := r.RecoverAndReport(context.Background(), b, s)
	if !errors.Is(err, domain.ErrUnavailable) || recovering || got.Outcome == nil || !sameOutcome(*got.Outcome, *local.Outcome) {
		t.Fatalf("local effect lost: %v", err)
	}
	for _, private := range []error{errors.New("private-address@example.invalid secret"), domain.ErrStaleFence, context.DeadlineExceeded} {
		r.store = inAppStoreDouble{recover: func(context.Context, entity.Fence) (entity.AttemptState, error) {
			return entity.AttemptState{}, private
		}}
		_, recovering, err := r.Recover(context.Background(), b, s)
		if err == nil || !recovering || strings.Contains(err.Error(), "private-address") {
			t.Fatalf("unsafe failed recovery: %v", err)
		}
	}
}
func TestInAppCancellationAndConcurrentRecoveryCopies(t *testing.T) {
	b, s := inAppFixture()
	next := outcome(s, entity.EffectCommitted, 0)
	r := primaryDouble(t, b, next)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, recovering, err := r.Recover(ctx, b, s); !errors.Is(err, context.Canceled) || !recovering {
		t.Fatal("ignored caller cancellation")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, _, err := r.Recover(context.Background(), b, s)
			if err != nil {
				t.Error(err)
				return
			}
			got.Decision.Grant.ID = uuid.New()
			got.Outcome.ID = uuid.New()
		}()
	}
	wg.Wait()
	if next.Decision.Grant.ID != s.Decision.Grant.ID {
		t.Fatal("recovery mutated durable grant")
	}
}

func TestInAppBarrierAndPrimaryCancellationAreBounded(t *testing.T) {
	b, s := inAppFixture()
	ctx, cancel := context.WithCancel(context.Background())
	barrier := inAppBarrierDouble{admit: func(c context.Context, _ time.Time) (time.Duration, error) {
		if _, ok := c.Deadline(); !ok {
			t.Fatal("unbounded barrier")
		}
		cancel()
		return time.Second, nil
	}}
	if _, err := ExecuteInApp(ctx, b, s, s.Decision.Grant.AuthorizedAt, barrier, inAppExecutorTrap{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("barrier cancellation ignored: %v", err)
	}
	primaryCtx, primaryCancel := context.WithCancel(context.Background())
	r := NewInAppRecovery(inAppStoreDouble{recover: func(c context.Context, _ entity.Fence) (entity.AttemptState, error) {
		if _, ok := c.Deadline(); !ok {
			t.Fatal("unbounded primary")
		}
		primaryCancel()
		return outcome(s, entity.EffectCommitted, 0), nil
	}}, nil)
	if _, recovering, err := r.Recover(primaryCtx, b, s); !errors.Is(err, context.Canceled) || !recovering {
		t.Fatalf("cancelled primary advertised evidence: %v", err)
	}
}

func TestInAppAdmissionUsesEarliestCutoff(t *testing.T) {
	b, s := inAppFixture()
	grant := *s.Decision.Grant
	earlier := grant.NotAfter.Add(-10 * time.Second)
	later := grant.NotAfter.Add(time.Minute)

	for _, tc := range []struct {
		name                        string
		now, callerDeadline, cutoff time.Time
		wantErr                     error
	}{
		{"before caller cutoff", earlier.Add(-time.Nanosecond), earlier, earlier, domain.ErrUnapproved},
		{"at caller cutoff", earlier, earlier, time.Time{}, domain.ErrDeadline},
		{"after caller cutoff", earlier.Add(time.Nanosecond), earlier, time.Time{}, domain.ErrDeadline},
		{"grant remains earlier", grant.NotAfter.Add(-time.Nanosecond), later, grant.NotAfter, domain.ErrUnapproved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithDeadline(context.Background(), tc.callerDeadline)
			defer cancel()
			called := false
			barrier := inAppBarrierDouble{admit: func(call context.Context, cutoff time.Time) (time.Duration, error) {
				called = true
				if !cutoff.Equal(tc.cutoff) {
					t.Errorf("barrier cutoff = %v, want %v", cutoff, tc.cutoff)
				}
				if deadline, ok := call.Deadline(); !ok || deadline.After(cutoff) {
					t.Error("barrier call exceeds the effective cutoff")
				}
				return time.Second, nil
			}}
			got, err := ExecuteInApp(ctx, b, s, tc.now, barrier, inAppExecutorTrap{})
			expectError(t, err, tc.wantErr)
			wantBarrier := !tc.cutoff.IsZero()
			if called != wantBarrier || got != (entity.OutcomeEvidence{}) || !sameGrant(s.Decision.Grant, &grant) {
				t.Fatal("unexpected barrier call, outcome or grant mutation")
			}
		})
	}
}

func TestInAppAdmissionDoesNotUseExpiredGrantAfterClockSample(t *testing.T) {
	b, _ := inAppFixture()
	b.StartsAt = time.Now().UTC().Add(-time.Hour)
	s := granted(b, 2)
	barrier := inAppBarrierDouble{admit: func(context.Context, time.Time) (time.Duration, error) {
		t.Error("expired grant reached admission barrier")
		return time.Second, nil
	}}
	got, err := ExecuteInApp(context.Background(), b, s, s.Decision.Grant.NotAfter.Add(-time.Nanosecond), barrier, inAppExecutorTrap{})
	expectError(t, err, context.DeadlineExceeded)
	if got != (entity.OutcomeEvidence{}) {
		t.Fatal("expired grant yielded evidence")
	}
}

func TestInAppUnresolvedPrimaryWaitRecoversOriginalCommitAfterExpiry(t *testing.T) {
	b, _ := inAppFixture()
	b.StartsAt = time.Now().UTC().Add(-time.Hour)
	s := granted(b, 2)
	committed := outcome(s, entity.EffectCommitted, 0)

	var calls int
	r := NewInAppRecovery(inAppStoreDouble{recover: func(_ context.Context, fence entity.Fence) (entity.AttemptState, error) {
		if fence != b.Fence {
			t.Fatal("primary queried a different fence")
		}
		calls++
		switch calls {
		case 1:
			return s, nil // No outcome is visible while the old execution is unresolved.
		case 2:
			return entity.AttemptState{}, context.DeadlineExceeded // Model an expired lock-wait budget.
		default:
			return committed, nil
		}
	}}, authorityDouble{})

	// While the COMMIT result is uncertain, recovery must neither report an
	// outcome to Contest nor allocate or launch another attempt.
	got, recovering, err := r.RecoverAndReport(context.Background(), b, s)
	if err != nil || !recovering || got.Outcome != nil {
		t.Fatalf("absence changed the recovery state: recovering=%v err=%v", recovering, err)
	}
	got, recovering, err = r.RecoverAndReport(context.Background(), b, s)
	if !errors.Is(err, context.DeadlineExceeded) || !recovering || got.Outcome != nil {
		t.Fatalf("primary wait timeout manufactured evidence: recovering=%v err=%v", recovering, err)
	}
	got, recovering, err = r.Recover(context.Background(), b, s)
	if err != nil || recovering || got.Outcome == nil || !sameOutcome(*got.Outcome, *committed.Outcome) || calls != 3 {
		t.Fatalf("read-only recovery did not return the original commit: recovering=%v err=%v", recovering, err)
	}
}
