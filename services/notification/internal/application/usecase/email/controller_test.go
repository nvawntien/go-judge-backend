package email

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }
func grantAt(now time.Time) entity.ReminderDecision {
	b := entity.ReminderBinding{Fence: entity.Fence{DeliveryID: uuid.New(), AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 1}, ReminderID: uuid.New(), ContestID: uuid.New(), RecipientID: uuid.New(), ScheduleRevision: 1, Channel: entity.Email, Kind: entity.ThirtyMinute, StartsAt: now.Add(time.Minute)}
	return entity.ReminderDecision{Decision: entity.DecisionGranted, Binding: b, Revision: 1, Category: entity.Eligible, ObservedAt: now, Grant: &entity.Grant{ID: uuid.New(), AuthorizedAt: now, StartsAt: b.StartsAt, NotAfter: now.Add(30 * time.Second)}}
}

type memoryStore struct {
	mu          sync.Mutex
	decision    entity.ReminderDecision
	outcome     *entity.OutcomeEvidence
	launched    bool
	stale       bool
	scheduled   int
	loseCommit  bool
	afterIntent func()
}

func (*memoryStore) Claim(context.Context, uuid.UUID, time.Time) (entity.Fence, error) {
	return entity.Fence{}, domain.ErrUnapproved
}
func (*memoryStore) RenewCAS(context.Context, entity.Fence, time.Time) error { return nil }
func (s *memoryStore) StoreDecisionCAS(_ context.Context, f entity.Fence, d entity.ReminderDecision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stale || f != s.decision.Binding.Fence {
		return domain.ErrStaleFence
	}
	if !EqualDecision(s.decision, d) {
		return domain.ErrConflict
	}
	return nil
}
func (s *memoryStore) BeginLaunchCAS(ctx context.Context, f entity.Fence, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if s.stale || f != s.decision.Binding.Fence {
		return domain.ErrStaleFence
	}
	if s.launched || s.outcome != nil {
		return domain.ErrConflict
	}
	s.launched = true
	if s.afterIntent != nil {
		s.afterIntent()
	}
	return nil
}
func (s *memoryStore) RecordOutcomeCAS(ctx context.Context, f entity.Fence, e entity.OutcomeEvidence) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if s.stale || f != s.decision.Binding.Fence {
		return domain.ErrStaleFence
	}
	if s.outcome != nil {
		return domain.ErrConflict
	}
	copy := e
	s.outcome = &copy
	if s.loseCommit {
		return errors.New("private raw database text")
	}
	return nil
}
func (s *memoryStore) RecoverPrimary(context.Context, entity.Fence) (entity.AttemptState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return entity.AttemptState{Decision: s.decision, Outcome: s.outcome}, nil
}
func (s *memoryStore) ScheduleKnownSafeRetry(_ context.Context, f entity.Fence, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stale || f != s.decision.Binding.Fence {
		return domain.ErrStaleFence
	}
	if s.outcome == nil || s.outcome.Outcome != entity.TransientNotAccepted {
		return domain.ErrConflict
	}
	s.scheduled++
	return nil
}

type recipientFunc func(context.Context, uuid.UUID) (entity.EmailRecipient, error)

func (f recipientFunc) ResolveCurrent(c context.Context, id uuid.UUID) (entity.EmailRecipient, error) {
	return f(c, id)
}

type transportFunc func(context.Context, entity.Fence, outbound.TransientMessage) (outbound.MailOutcome, error)

func (f transportFunc) SendBounded(c context.Context, b entity.Fence, m outbound.TransientMessage) (outbound.MailOutcome, error) {
	return f(c, b, m)
}
func controller(now time.Time, outcome entity.Outcome, joined bool, transportErr error) (Controller, *memoryStore, *atomic.Int64) {
	d := grantAt(now)
	store := &memoryStore{decision: d}
	calls := &atomic.Int64{}
	c := Controller{Store: store, Clock: fixedClock{now}, Timeout: 20 * time.Second, Recipients: recipientFunc(func(context.Context, uuid.UUID) (entity.EmailRecipient, error) {
		return entity.EmailRecipient{Eligible: true, Address: "synthetic@example.invalid"}, nil
	}), Transport: transportFunc(func(context.Context, entity.Fence, outbound.TransientMessage) (outbound.MailOutcome, error) {
		calls.Add(1)
		return outbound.MailOutcome{Outcome: outcome, CleanupJoined: joined}, transportErr
	})}
	return c, store, calls
}
func TestSingleWinningLaunchAndRestartRecovery(t *testing.T) {
	now := time.Now()
	c, s, calls := controller(now, entity.RelayAccepted, true, nil)
	var group sync.WaitGroup
	var successful atomic.Int64
	for i := 0; i < 32; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			result, _ := c.Send(context.Background(), s.decision, "subject", "body")
			if result.Durable {
				successful.Add(1)
			}
		}()
	}
	group.Wait()
	if calls.Load() != 1 || successful.Load() != 1 {
		t.Fatalf("launch=%d durable=%d", calls.Load(), successful.Load())
	}
	restarted := c
	recovered, err := restarted.Recover(context.Background(), s.decision)
	if err != nil || recovered.Evidence.Outcome != entity.RelayAccepted {
		t.Fatalf("recovery=%+v %v", recovered, err)
	}
	if _, err = restarted.Send(context.Background(), s.decision, "subject", "body"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("restart resend: %v", err)
	}
}
func TestOutcomeClassificationAndImmutableRetryBoundaries(t *testing.T) {
	cases := []struct {
		name    string
		outcome entity.Outcome
		joined  bool
		raw     error
		want    entity.Outcome
		retry   bool
	}{
		{"accepted-data-quit-error", entity.RelayAccepted, true, errors.New("secret SMTP address"), entity.RelayAccepted, false},
		{"accepted-unjoined", entity.RelayAccepted, false, errors.New("QUIT failed"), entity.RelayAccepted, false},
		{"lost-final-reply", entity.Indeterminate, true, errors.New("private reply"), entity.Indeterminate, false},
		{"unjoined-transient", entity.TransientNotAccepted, false, nil, entity.Indeterminate, false},
		{"transient", entity.TransientNotAccepted, true, nil, entity.TransientNotAccepted, true},
		{"permanent", entity.PermanentNotAccepted, true, nil, entity.PermanentNotAccepted, false},
		{"false-not-started-after-intent", entity.NotStarted, true, nil, entity.Indeterminate, false},
		{"invalid-channel-outcome", entity.EffectNotCommitted, true, nil, entity.Indeterminate, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			c, s, calls := controller(now, tc.outcome, tc.joined, tc.raw)
			result, err := c.Send(context.Background(), s.decision, "synthetic", "body")
			if result.Evidence.Outcome != tc.want || !result.Durable || calls.Load() != 1 {
				t.Fatalf("result=%+v err=%v calls=%d", result, err, calls.Load())
			}
			if tc.raw != nil && err != domain.ErrUnavailable {
				t.Fatalf("unsafe or lost transport error: %v", err)
			}
			if err != nil && strings.Contains(err.Error(), "secret") {
				t.Fatal("private cause leaked")
			}
			retryErr := c.ScheduleRetry(context.Background(), s.decision, now.Add(2*time.Second))
			if (retryErr == nil) != tc.retry {
				t.Fatalf("retry=%v", retryErr)
			}
			if calls.Load() != 1 {
				t.Fatal("retry coordination must not send")
			}
		})
	}
}
func TestUnknownCommitRecoversSameEvidenceWithoutSend(t *testing.T) {
	c, s, calls := controller(time.Now(), entity.RelayAccepted, true, nil)
	s.loseCommit = true
	result, err := c.Send(context.Background(), s.decision, "synthetic", "body")
	if err != domain.ErrUnavailable || !result.Recovering || result.Durable {
		t.Fatalf("uncertain result=%+v %v", result, err)
	}
	recovered, err := c.Recover(context.Background(), s.decision)
	if err != nil || recovered.Evidence.ID != result.Evidence.ID || !recovered.Durable {
		t.Fatalf("recovered=%+v %v", recovered, err)
	}
	if _, err = c.Send(context.Background(), s.decision, "synthetic", "body"); err == nil || calls.Load() != 1 {
		t.Fatal("uncertain commit permitted another launch")
	}
}
func TestMissingOutcomeIsNotNoEffectProof(t *testing.T) {
	c, s, calls := controller(time.Now(), entity.TransientNotAccepted, true, nil)
	s.launched = true
	r, err := c.Recover(context.Background(), s.decision)
	if !r.Recovering || err != domain.ErrUnavailable {
		t.Fatal(r, err)
	}
	if err = c.ScheduleRetry(context.Background(), s.decision, c.Clock.Now().Add(time.Second)); err == nil {
		t.Fatal("absent outcome authorized retry")
	}
	if _, err = c.Send(context.Background(), s.decision, "subject", "body"); err == nil || calls.Load() != 0 {
		t.Fatal("unresolved predecessor sent")
	}
}
func TestFreshRecipientLookupAndIneligibility(t *testing.T) {
	now := time.Now()
	c, s, _ := controller(now, entity.TransientNotAccepted, true, nil)
	var lookups int
	c.Recipients = recipientFunc(func(context.Context, uuid.UUID) (entity.EmailRecipient, error) {
		lookups++
		return entity.EmailRecipient{Eligible: lookups == 1, Address: "current@example.invalid"}, nil
	})
	if _, err := c.Send(context.Background(), s.decision, "synthetic", "body"); err != nil {
		t.Fatal(err)
	}
	if err := c.ScheduleRetry(context.Background(), s.decision, now.Add(2*time.Second)); err != domain.ErrForbidden || lookups != 2 || s.scheduled != 0 {
		t.Fatalf("fresh lookup=%d schedule=%d err=%v", lookups, s.scheduled, err)
	}
}
func TestInvalidRecipientAndLookupErrorsAreSanitized(t *testing.T) {
	for _, address := range []string{"Display <x@example.invalid>", "a@example.invalid\r\nBcc: marker@example.invalid", ""} {
		c, s, calls := controller(time.Now(), entity.RelayAccepted, true, nil)
		c.Recipients = recipientFunc(func(context.Context, uuid.UUID) (entity.EmailRecipient, error) {
			return entity.EmailRecipient{Eligible: true, Address: address}, nil
		})
		if _, err := c.Send(context.Background(), s.decision, "synthetic", "body"); err != domain.ErrUnavailable || calls.Load() != 0 {
			t.Fatal(err, calls.Load())
		}
	}
	c, s, calls := controller(time.Now(), entity.RelayAccepted, true, nil)
	c.Recipients = recipientFunc(func(context.Context, uuid.UUID) (entity.EmailRecipient, error) {
		return entity.EmailRecipient{}, errors.New("secret lookup data")
	})
	if _, err := c.Send(context.Background(), s.decision, "synthetic", "body"); err != domain.ErrUnavailable || calls.Load() != 0 {
		t.Fatal(err)
	}
}
func TestCancellationAndExclusiveDeadlineNeverStart(t *testing.T) {
	for _, cancelBefore := range []bool{true, false} {
		now := time.Now()
		c, s, calls := controller(now, entity.RelayAccepted, true, nil)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if cancelBefore {
			cancel()
		} else {
			c.Clock = fixedClock{s.decision.Grant.NotAfter}
		}
		if _, err := c.Send(ctx, s.decision, "subject", "body"); err == nil || calls.Load() != 0 {
			t.Fatalf("cancel=%v err=%v", cancelBefore, err)
		}
	}
}
func TestCancellationAfterLaunchLeavesRecoveryWithoutResend(t *testing.T) {
	c, s, _ := controller(time.Now(), entity.RelayAccepted, true, nil)
	ctx, cancel := context.WithCancel(context.Background())
	var calls int
	c.Transport = transportFunc(func(ctx context.Context, _ entity.Fence, _ outbound.TransientMessage) (outbound.MailOutcome, error) {
		calls++
		cancel()
		return outbound.MailOutcome{Outcome: entity.Indeterminate, CleanupJoined: true}, ctx.Err()
	})
	r, err := c.Send(ctx, s.decision, "subject", "body")
	if !r.Recovering || r.Durable || err != domain.ErrUnavailable {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err = c.Send(context.Background(), s.decision, "subject", "body"); err == nil || calls != 1 {
		t.Fatal("cancelled launch repeated")
	}
}
func TestStaleFenceAndGrantCannotLaunch(t *testing.T) {
	c, s, calls := controller(time.Now(), entity.RelayAccepted, true, nil)
	s.stale = true
	if _, err := c.Send(context.Background(), s.decision, "subject", "body"); err != domain.ErrStaleFence || calls.Load() != 0 {
		t.Fatal(err)
	}
	c, s, calls = controller(time.Now(), entity.RelayAccepted, true, nil)
	s.decision.Grant.NotAfter = s.decision.Grant.NotAfter.Add(-time.Nanosecond)
	if _, err := c.Send(context.Background(), s.decision, "subject", "body"); err != domain.ErrConflict || calls.Load() != 0 {
		t.Fatal(err)
	}
}
func TestDecisionCategoryAndDeadlineValidation(t *testing.T) {
	now := time.Now()
	d := grantAt(now)
	cases := []struct {
		class    entity.DecisionClass
		category entity.DecisionCategory
		grant    bool
		valid    bool
	}{
		{entity.DecisionGranted, entity.Eligible, true, true}, {entity.DecisionGranted, entity.RecoveryUnknown, true, false},
		{entity.DecisionClosed, entity.Sealed, false, true}, {entity.DecisionClosed, entity.RecoveryUnknown, false, false},
		{entity.DecisionDeferred, entity.PredecessorUnresolved, false, true}, {entity.DecisionDeferred, entity.Eligible, false, false},
		{entity.DecisionDenied, entity.RegistrationIneligible, false, true}, {entity.DecisionDenied, entity.ScheduleUnconfirmed, false, false},
	}
	for _, tc := range cases {
		copy := d
		copy.Decision = tc.class
		copy.Category = tc.category
		if !tc.grant {
			copy.Grant = nil
		}
		if (ValidateDecision(copy) == nil) != tc.valid {
			t.Fatal(tc)
		}
	}
	clipped := grantAt(now)
	clipped.Binding.StartsAt = now.Add(4 * time.Second)
	clipped.Grant.StartsAt = clipped.Binding.StartsAt
	clipped.Grant.NotAfter = clipped.Binding.StartsAt
	if ValidateGranted(clipped) != nil {
		t.Fatal("valid start-clipped grant rejected")
	}
}

func TestEmailR2DeferredDecisionsRemainAdvisory(t *testing.T) {
	decision := grantAt(time.Now())
	decision.Decision = entity.DecisionDeferred
	decision.Grant = nil
	for _, category := range []entity.DecisionCategory{entity.EligibilityUncertain, entity.TriggerPending, entity.RetryBlocked} {
		t.Run(string(category), func(t *testing.T) {
			d := decision
			d.Category = category
			inside := d.Binding.StartsAt.Add(-time.Nanosecond)
			d.RetryAfter = &inside
			if err := ValidateDecision(d); err != nil {
				t.Fatalf("rejected the approved r2 deferred category: %v", err)
			}
			if err := ValidateGranted(d); err != domain.ErrConflict {
				t.Fatalf("deferred evidence was accepted as a grant: %v", err)
			}
			d.RetryAfter = &d.Binding.StartsAt
			if err := ValidateDecision(d); err != domain.ErrConflict {
				t.Fatalf("accepted a retry hint at the exclusive start: %v", err)
			}
		})
	}
}

func TestLocalAndCallerDeadlinesDoNotRewriteAuthoritativeGrant(t *testing.T) {
	for _, callerShorter := range []bool{false, true} {
		t.Run(map[bool]string{false: "configured", true: "caller"}[callerShorter], func(t *testing.T) {
			now := time.Now()
			c, s, _ := controller(now, entity.RelayAccepted, true, nil)
			c.Timeout = 10 * time.Second
			expected := now.Add(c.Timeout)
			ctx := context.Background()
			if callerShorter {
				expected = now.Add(5 * time.Second)
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, expected)
				defer cancel()
			}
			authoritative := s.decision.Grant.NotAfter
			c.Transport = transportFunc(func(operation context.Context, _ entity.Fence, _ outbound.TransientMessage) (outbound.MailOutcome, error) {
				actual, ok := operation.Deadline()
				if !ok || !actual.Equal(expected) {
					t.Errorf("deadline=%s want=%s", actual, expected)
				}
				return outbound.MailOutcome{Outcome: entity.RelayAccepted, CleanupJoined: true}, nil
			})
			if _, err := c.Send(ctx, s.decision, "synthetic", "body"); err != nil {
				t.Fatal(err)
			}
			if !s.decision.Grant.NotAfter.Equal(authoritative) {
				t.Fatal("local budget rewrote immutable grant")
			}
		})
	}
}
func TestRecoveredContradictoryOutcomeFailsClosed(t *testing.T) {
	c, s, _ := controller(time.Now(), entity.TransientNotAccepted, true, nil)
	e := entity.OutcomeEvidence{ID: uuid.New(), Binding: s.decision.Binding, GrantID: uuid.New(), Outcome: entity.RelayAccepted, RecordedAt: c.Clock.Now()}
	s.outcome = &e
	if result, err := c.Recover(context.Background(), s.decision); err != domain.ErrConflict || !result.Recovering {
		t.Fatal(result, err)
	}
}

func TestGrantBeforeAuthoritativeTriggerIsRejected(t *testing.T) {
	now := time.Now()
	d := grantAt(now)
	d.Grant.AuthorizedAt = d.Binding.StartsAt.Add(-30*time.Minute - time.Nanosecond)
	d.Grant.NotAfter = d.Grant.AuthorizedAt.Add(30 * time.Second)
	if err := ValidateGranted(d); err != domain.ErrConflict {
		t.Fatalf("grant before trigger: %v", err)
	}
}

func TestIntentCommitConsumesAdmissionWithoutTransport(t *testing.T) {
	for _, mode := range []string{"caller-cancelled", "exclusive-deadline", "configured-deadline"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Now()
			c, s, calls := controller(now, entity.RelayAccepted, true, nil)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			// Controller is copied at call admission, so use a shared deterministic clock
			// to model advancement during the successful intent CAS.
			clock := &intentClock{now: now}
			c.Clock = clock
			s.afterIntent = func() {
				if mode == "caller-cancelled" {
					cancel()
				} else if mode == "exclusive-deadline" {
					clock.now = s.decision.Grant.NotAfter
				} else {
					clock.now = now.Add(c.Timeout)
				}
			}
			result, err := c.Send(ctx, s.decision, "synthetic", "body")
			if err != domain.ErrDeadline || !result.Recovering || result.Durable || result.Evidence.ID != uuid.Nil || calls.Load() != 0 || !s.launched || s.outcome != nil {
				t.Fatalf("result=%+v err=%v sends=%d intent=%v", result, err, calls.Load(), s.launched)
			}
			// A new caller with a fresh local context/clock still cannot replay the same
			// committed intent. No NOT_STARTED tombstone or replacement was manufactured.
			clock.now = now
			s.afterIntent = nil
			if _, err = c.Send(context.Background(), s.decision, "synthetic", "body"); err == nil || calls.Load() != 0 {
				t.Fatalf("same-attempt replay sent: err=%v calls=%d", err, calls.Load())
			}
			recovered, recoveryErr := c.Recover(context.Background(), s.decision)
			if recoveryErr != domain.ErrUnavailable || !recovered.Recovering || recovered.Durable {
				t.Fatalf("recovery=%+v %v", recovered, recoveryErr)
			}
		})
	}
}

type intentClock struct{ now time.Time }

func (c *intentClock) Now() time.Time { return c.now }

// Retry callbacks exercise dependency waits without replacing the durable-outcome
// and no-resend behavior already covered by memoryStore.
type retryStore struct {
	outbound.DeliveryStore
	recover  func(context.Context, entity.Fence) (entity.AttemptState, error)
	schedule func(context.Context, entity.Fence, time.Time) error
}

func (s retryStore) RecoverPrimary(ctx context.Context, f entity.Fence) (entity.AttemptState, error) {
	if s.recover != nil {
		return s.recover(ctx, f)
	}
	return s.DeliveryStore.RecoverPrimary(ctx, f)
}
func (s retryStore) ScheduleKnownSafeRetry(ctx context.Context, f entity.Fence, next time.Time) error {
	if s.schedule != nil {
		return s.schedule(ctx, f, next)
	}
	return s.DeliveryStore.ScheduleKnownSafeRetry(ctx, f, next)
}

func TestRetryOperationAndRecipientDeadlines(t *testing.T) {
	for _, mode := range []string{"operation", "configured", "next-eligible", "caller"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Now()
			c, s, sends := controller(now, entity.TransientNotAccepted, true, nil)
			if _, err := c.Send(context.Background(), s.decision, "synthetic", "body"); err != nil {
				t.Fatal(err)
			}
			next := now.Add(10 * time.Second)
			expected := now.Add(5 * time.Second)
			ctx := context.Background()
			switch mode {
			case "configured":
				c.Timeout = time.Second
				expected = now.Add(c.Timeout)
			case "next-eligible":
				next = now.Add(time.Second)
				expected = next
			case "caller":
				expected = now.Add(time.Second)
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, expected)
				defer cancel()
			}
			check := func(ctx context.Context) {
				t.Helper()
				if actual, ok := ctx.Deadline(); !ok || !actual.Equal(expected) {
					t.Fatalf("retry deadline=%s want=%s", actual, expected)
				}
			}
			c.Store = retryStore{DeliveryStore: s,
				recover: func(ctx context.Context, f entity.Fence) (entity.AttemptState, error) {
					check(ctx)
					return s.RecoverPrimary(ctx, f)
				},
				schedule: func(ctx context.Context, f entity.Fence, next time.Time) error {
					check(ctx)
					return s.ScheduleKnownSafeRetry(ctx, f, next)
				},
			}
			c.Recipients = recipientFunc(func(ctx context.Context, _ uuid.UUID) (entity.EmailRecipient, error) {
				actual, ok := ctx.Deadline()
				if !ok || actual.After(expected) || actual.After(time.Now().Add(2*time.Second)) {
					t.Fatal("recipient lookup exceeded operation or two-second call budget")
				}
				return entity.EmailRecipient{Eligible: true, Address: "fresh@example.invalid"}, nil
			})
			if err := c.ScheduleRetry(ctx, s.decision, next); err != nil || s.scheduled != 1 || sends.Load() != 1 {
				t.Fatalf("retry=%v scheduled=%d sends=%d", err, s.scheduled, sends.Load())
			}
		})
	}
}

func TestRetryCancellationAndExpiryCannotSchedule(t *testing.T) {
	for _, mode := range []string{"cancelled-before", "cancelled-recovery", "expired-recovery", "cancelled-lookup", "expired-lookup", "blocked-lookup"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Now()
			c, s, sends := controller(now, entity.TransientNotAccepted, true, nil)
			if _, err := c.Send(context.Background(), s.decision, "synthetic", "body"); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			clock := &intentClock{now: now}
			c.Clock = clock
			next := now.Add(time.Second)
			lookups := 0
			if mode == "cancelled-before" {
				cancel()
			}
			c.Store = retryStore{DeliveryStore: s, recover: func(ctx context.Context, f entity.Fence) (entity.AttemptState, error) {
				if mode == "cancelled-recovery" {
					cancel()
				} else if mode == "expired-recovery" {
					clock.now = next
				}
				return s.RecoverPrimary(ctx, f)
			}}
			c.Recipients = recipientFunc(func(ctx context.Context, _ uuid.UUID) (entity.EmailRecipient, error) {
				lookups++
				switch mode {
				case "cancelled-lookup":
					cancel()
				case "expired-lookup":
					clock.now = next
				case "blocked-lookup":
					select {
					case <-ctx.Done():
					case <-time.After(time.Second):
						t.Fatal("lookup did not receive bounded cancellation")
					}
				}
				// Even a dependency returning success after cancellation cannot
				// authorize retry scheduling.
				return entity.EmailRecipient{Eligible: true, Address: "fresh@example.invalid"}, nil
			})
			if mode == "blocked-lookup" {
				c.Timeout = 10 * time.Millisecond
			}
			if err := c.ScheduleRetry(ctx, s.decision, next); err != domain.ErrDeadline || s.scheduled != 0 || sends.Load() != 1 {
				t.Fatalf("retry=%v scheduled=%d sends=%d", err, s.scheduled, sends.Load())
			}
			if strings.HasSuffix(mode, "recovery") || mode == "cancelled-before" {
				if lookups != 0 {
					t.Fatal("expired or cancelled recovery reached recipient lookup")
				}
			}
		})
	}
}

func TestRetryUsesFreshBudgetAfterPreviousGrantExpires(t *testing.T) {
	now := time.Now()
	c, s, sends := controller(now, entity.TransientNotAccepted, true, nil)
	s.decision = grantAt(now.Add(-40 * time.Second))
	// The previous grant is expired, but the contest and retry remain in the future.
	s.outcome = &entity.OutcomeEvidence{ID: uuid.New(), Binding: s.decision.Binding, GrantID: s.decision.Grant.ID, Outcome: entity.TransientNotAccepted, RecordedAt: now.Add(-20 * time.Second)}
	if err := c.ScheduleRetry(context.Background(), s.decision, now.Add(time.Second)); err != nil || s.scheduled != 1 || sends.Load() != 0 {
		t.Fatalf("retry=%v scheduled=%d sends=%d", err, s.scheduled, sends.Load())
	}
}
