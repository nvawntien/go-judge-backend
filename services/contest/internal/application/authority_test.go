package application

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"testing"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

type authorityTestSlot struct {
	reminder string
	channel  domain.Channel
}

type authorityTestTx struct {
	Tx
	now          time.Time
	secondNow    time.Time
	nowCalls     int
	contest      domain.Contest
	schedules    map[int64]domain.Schedule
	registration *domain.Registration
	registerErr  error
	reminder     domain.Reminder
	slots        map[authorityTestSlot]domain.Slot
	attempts     map[string]domain.Attempt
	history      map[string][]domain.Decision
}

func (tx *authorityTestTx) Now() (time.Time, error) {
	tx.nowCalls++
	if tx.nowCalls > 1 && !tx.secondNow.IsZero() {
		return tx.secondNow, nil
	}
	return tx.now, nil
}

func (tx *authorityTestTx) Contest() (*domain.Contest, error) {
	return &tx.contest, nil
}

func (tx *authorityTestTx) Schedule(revision int64) (*domain.Schedule, error) {
	if schedule, ok := tx.schedules[revision]; ok {
		return &schedule, nil
	}
	return nil, nil
}

func (tx *authorityTestTx) Registration(userID string) (*domain.Registration, error) {
	if tx.registerErr != nil {
		return nil, tx.registerErr
	}
	if tx.registration != nil && tx.registration.UserID == userID {
		return tx.registration, nil
	}
	return nil, nil
}

func (tx *authorityTestTx) Reminder(revision int64, userID string) (*domain.Reminder, error) {
	if tx.reminder.Revision == revision && tx.reminder.UserID == userID {
		return &tx.reminder, nil
	}
	return nil, nil
}

func (tx *authorityTestTx) Slot(id string, channel domain.Channel) (*domain.Slot, error) {
	if slot, ok := tx.slots[authorityTestSlot{id, channel}]; ok {
		return &slot, nil
	}
	return nil, nil
}

func (tx *authorityTestTx) SaveSlot(id string, channel domain.Channel, slot domain.Slot) error {
	if tx.attempts[slot.LastGrantedAttemptID].Decision.Class != domain.Granted {
		return errors.New("slot references absent grant")
	}
	tx.slots[authorityTestSlot{id, channel}] = slot
	return nil
}

func (tx *authorityTestTx) Attempt(id string) (*domain.Attempt, error) {
	if attempt, ok := tx.attempts[id]; ok {
		return &attempt, nil
	}
	return nil, nil
}

func (tx *authorityTestTx) AppendDecision(b domain.Binding, d domain.Decision) error {
	tx.attempts[b.AttemptID] = domain.Attempt{Binding: b, Decision: d}
	history := append([]domain.Decision(nil), tx.history[b.AttemptID]...)
	tx.history[b.AttemptID] = append(history, d)
	return nil
}

func (tx *authorityTestTx) AppendOutcome(id string, outcome domain.Outcome) error {
	attempt := tx.attempts[id]
	attempt.Outcome = &outcome
	tx.attempts[id] = attempt
	return nil
}

type authorityTestStore struct {
	mu           sync.Mutex
	state        authorityTestTx
	loseResponse bool
	rollback     bool
	arrived      chan<- struct{}
	beforeCommit chan<- struct{}
	holdCommit   <-chan struct{}
	commitNow    time.Time
}

func (s *authorityTestStore) Transact(_ context.Context, _ string, fn func(Tx) error) error {
	if s.arrived != nil {
		s.arrived <- struct{}{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx := s.state
	tx.nowCalls = 0
	tx.schedules = maps.Clone(tx.schedules)
	tx.slots = maps.Clone(tx.slots)
	tx.attempts = maps.Clone(tx.attempts)
	tx.history = maps.Clone(tx.history)
	if err := fn(&tx); err != nil {
		return err
	}
	if s.holdCommit != nil {
		s.beforeCommit <- struct{}{}
		<-s.holdCommit
	}
	if s.rollback {
		s.rollback = false
		return errors.New("private rollback diagnostic")
	}
	if !s.commitNow.IsZero() {
		tx.now = s.commitNow
		s.commitNow = time.Time{}
	}
	s.state = tx
	if s.loseResponse {
		s.loseResponse = false
		return errors.New("private commit diagnostic")
	}
	return nil
}

func authorityTestID(n int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
}

func newAuthorityTest() (*ReminderAuthority, *authorityTestStore, domain.Binding) {
	start := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	b := domain.Binding{
		ContestID: authorityTestID(1), UserID: authorityTestID(2), ReminderID: authorityTestID(3),
		DeliveryID: authorityTestID(4), AttemptID: authorityTestID(5), WorkerFence: "owner:1",
		Revision: 1, StartsAt: start, Channel: domain.Email,
	}
	s := &authorityTestStore{state: authorityTestTx{
		now: start.Add(-time.Minute), contest: domain.Contest{ID: b.ContestID, CurrentRevision: b.Revision},
		schedules:    map[int64]domain.Schedule{b.Revision: {Revision: b.Revision, StartsAt: start, EndsAt: start.Add(time.Hour)}},
		registration: &domain.Registration{ID: authorityTestID(6), UserID: b.UserID},
		reminder:     domain.Reminder{ID: b.ReminderID, FactID: authorityTestID(7), ContestID: b.ContestID, Revision: b.Revision, UserID: b.UserID},
		slots:        make(map[authorityTestSlot]domain.Slot), attempts: make(map[string]domain.Attempt),
		history: make(map[string][]domain.Decision),
	}}
	n := 100
	a := NewReminderAuthority(s, func() (string, error) {
		n++
		return authorityTestID(n), nil
	})
	return a, s, b
}

func mustAuthorize(t *testing.T, a *ReminderAuthority, b domain.Binding, want domain.DecisionClass) domain.Attempt {
	t.Helper()
	state, err := a.AuthorizeReminderAttempt(context.Background(), NotificationReminderCaller, b)
	if err != nil || state.Decision.Class != want {
		t.Fatalf("Authorize class = %q, error = %v, want %q", state.Decision.Class, err, want)
	}
	return state
}

func mustResolve(t *testing.T, a *ReminderAuthority, b domain.Binding, mode domain.ResolveMode, want domain.DecisionClass) domain.Attempt {
	t.Helper()
	state, err := a.ResolveReminderAttempt(context.Background(), NotificationReminderCaller, b, mode)
	if err != nil || state.Decision.Class != want {
		t.Fatalf("Resolve class = %q, error = %v, want %q", state.Decision.Class, err, want)
	}
	return state
}

func reportFor(state domain.Attempt, outcome domain.OutcomeKind) domain.OutcomeReport {
	return domain.OutcomeReport{
		AuthorizationID: state.Decision.Grant.ID, Kind: outcome, EvidenceID: authorityTestID(99),
		RecordedAt: state.Decision.Grant.AuthorizedAt.Add(time.Nanosecond),
	}
}

func TestAuthorityExactExclusiveGrantDeadline(t *testing.T) {
	tests := []struct {
		name          string
		untilStart    time.Duration
		want          domain.DecisionClass
		grantLifetime time.Duration
	}{
		{"at trigger", 30 * time.Minute, domain.Granted, 30 * time.Second},
		{"before trigger", 30*time.Minute + time.Nanosecond, domain.DeferredNoGrant, 0},
		{"thirty seconds", 30*time.Second + time.Nanosecond, domain.Granted, 30 * time.Second},
		{"tie", 30 * time.Second, domain.Granted, 30 * time.Second},
		{"revision start", 10 * time.Second, domain.Granted, 10 * time.Second},
		{"one nanosecond before start", time.Nanosecond, domain.Granted, time.Nanosecond},
		{"at start", 0, domain.DeniedIneligible, 0},
		{"after start", -time.Nanosecond, domain.DeniedIneligible, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a, s, b := newAuthorityTest()
			s.state.now = b.StartsAt.Add(-tc.untilStart)
			state := mustAuthorize(t, a, b, tc.want)
			if tc.want == domain.Granted {
				g := state.Decision.Grant
				if g == nil || !g.AuthorizedAt.Equal(s.state.now) || !g.NotAfter.Equal(s.state.now.Add(tc.grantLifetime)) {
					t.Fatalf("unexpected exact deadline: %#v", g)
				}
			} else if state.Decision.Grant != nil {
				t.Fatal("non-grant decision carried a grant")
			}
		})
	}
}

func TestAuthorityWaitCrossingStartCannotBackdateGrant(t *testing.T) {
	a, s, b := newAuthorityTest()
	s.state.secondNow = b.StartsAt
	d := mustAuthorize(t, a, b, domain.DeniedIneligible).Decision
	if d.Reason != domain.ContestStarted || !d.ObservedAt.Equal(b.StartsAt) || len(s.state.slots) != 0 {
		t.Fatal("elapsed authorization window left grant evidence")
	}
}

type authorityResult struct {
	state domain.Attempt
	err   error
}

func runAuthorityRace(t *testing.T, s *authorityTestStore, first, second func() (domain.Attempt, error)) (domain.Attempt, domain.Attempt) {
	t.Helper()
	arrived := make(chan struct{}, 2)
	beforeCommit := make(chan struct{}, 2)
	release := make(chan struct{})
	s.arrived, s.beforeCommit, s.holdCommit = arrived, beforeCommit, release
	finishedFirst, finishedSecond := make(chan authorityResult, 1), make(chan authorityResult, 1)
	run := func(op func() (domain.Attempt, error), result chan<- authorityResult) {
		state, err := op()
		result <- authorityResult{state, err}
	}
	// Hold the first transaction after it reaches its commit boundary. The
	// second enters the store while the first owns the contest lock.
	go run(first, finishedFirst)
	<-arrived
	select {
	case <-beforeCommit:
	case result := <-finishedFirst:
		t.Fatalf("first transaction did not reach commit: %v", result.err)
	}
	go run(second, finishedSecond)
	<-arrived
	close(release)
	left, right := <-finishedFirst, <-finishedSecond
	s.arrived, s.beforeCommit, s.holdCommit = nil, nil, nil
	if left.err != nil || right.err != nil {
		t.Fatalf("race transactions failed: %v, %v", left.err, right.err)
	}
	return left.state, right.state
}

func TestAuthorityConcurrentAuthorizeAndSeal(t *testing.T) {
	for _, sealFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("seal first %t", sealFirst), func(t *testing.T) {
			a, s, b := newAuthorityTest()
			ctx := context.Background()
			authorize := func() (domain.Attempt, error) { return a.AuthorizeReminderAttempt(ctx, NotificationReminderCaller, b) }
			seal := func() (domain.Attempt, error) {
				return a.ResolveReminderAttempt(ctx, NotificationReminderCaller, b, domain.SealNoGrant)
			}
			first, second, want := authorize, seal, domain.Granted
			if sealFirst {
				first, second, want = seal, authorize, domain.ClosedNoGrant
			}
			x, y := runAuthorityRace(t, s, first, second)
			if x.Decision.Class != want || y.Decision.Class != want || x.Decision.Revision != 1 || y.Decision.Revision != 1 ||
				len(s.state.history[b.AttemptID]) != 1 {
				t.Fatalf("race changed winning evidence: %#v, %#v", x, y)
			}
		})
	}
}

func rescheduleAuthorityTest(s *authorityTestStore, b domain.Binding) (domain.Attempt, error) {
	err := s.Transact(context.Background(), b.ContestID, func(transaction Tx) error {
		tx := transaction.(*authorityTestTx)
		revision := b.Revision + 1
		tx.contest.CurrentRevision = revision
		tx.schedules[revision] = domain.Schedule{Revision: revision, StartsAt: b.StartsAt.Add(-time.Second)}
		return nil
	})
	return domain.Attempt{}, err
}

func TestAuthorityConcurrentAuthorizeAndReschedule(t *testing.T) {
	for _, rescheduleFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("reschedule first %t", rescheduleFirst), func(t *testing.T) {
			a, s, b := newAuthorityTest()
			authorize := func() (domain.Attempt, error) {
				return a.AuthorizeReminderAttempt(context.Background(), NotificationReminderCaller, b)
			}
			reschedule := func() (domain.Attempt, error) { return rescheduleAuthorityTest(s, b) }
			first, second, want := authorize, reschedule, domain.Granted
			if rescheduleFirst {
				first, second, want = reschedule, authorize, domain.DeniedIneligible
			}
			x, y := runAuthorityRace(t, s, first, second)
			won := x
			if rescheduleFirst {
				won = y
			}
			recovered := mustAuthorize(t, a, b, want)
			if won.Decision.Class != want || recovered.Decision != won.Decision {
				t.Fatal("rescheduling changed committed evidence")
			}
			newAttempt := b
			newAttempt.AttemptID = authorityTestID(8)
			if d := mustAuthorize(t, a, newAttempt, domain.DeniedIneligible).Decision; d.Reason != domain.ObsoleteRevision {
				t.Fatalf("new old-revision attempt: %#v", d)
			}
		})
	}
}

func TestAuthorityCompetingAttemptsAndChannelIndependence(t *testing.T) {
	a, s, first := newAuthorityTest()
	second := first
	second.AttemptID = authorityTestID(8)
	ctx := context.Background()
	x, y := runAuthorityRace(t, s, func() (domain.Attempt, error) {
		return a.AuthorizeReminderAttempt(ctx, NotificationReminderCaller, first)
	}, func() (domain.Attempt, error) {
		return a.AuthorizeReminderAttempt(ctx, NotificationReminderCaller, second)
	})
	if x.Decision.Class != domain.Granted || y.Decision.Class != domain.DeferredNoGrant || y.Decision.Grant != nil {
		t.Fatal("competing channel attempts did not converge on one grant")
	}
	inApp := second
	inApp.AttemptID, inApp.DeliveryID, inApp.Channel = authorityTestID(9), authorityTestID(10), domain.InApp
	mustAuthorize(t, a, inApp, domain.Granted)
}

func TestAuthorityDeferredEligibilitySameBindingOnly(t *testing.T) {
	a, s, b := newAuthorityTest()
	s.state.registerErr = ErrEligibilityUncertain
	first := mustAuthorize(t, a, b, domain.DeferredNoGrant)
	if first.Decision.Revision != 1 || first.Decision.Reason != domain.EligibilityUncertain ||
		first.Decision.RetryAfter <= 0 ||
		!first.Decision.ObservedAt.Add(first.Decision.RetryAfter).Before(b.StartsAt) {
		t.Fatalf("invalid eligibility deferral: %#v", first.Decision)
	}
	changed := b
	changed.WorkerFence = "owner:2"
	state, err := a.AuthorizeReminderAttempt(context.Background(), NotificationReminderCaller, changed)
	if state != (domain.Attempt{}) || err != ErrConflict {
		t.Fatalf("changed binding exposed state or wrong conflict: %#v, %v", state, err)
	}
	s.state.registerErr = nil
	s.state.now = s.state.now.Add(time.Second)
	grant := mustAuthorize(t, a, b, domain.Granted)
	if grant.Decision.Revision != 2 || !grant.Decision.Grant.AuthorizedAt.Equal(s.state.now) ||
		len(s.state.history[b.AttemptID]) != 2 {
		t.Fatal("same-attempt eligibility recovery rewrote or backdated evidence")
	}
}

func TestAuthorityPendingScheduleAndImmutableDefinitiveDenial(t *testing.T) {
	a, s, b := newAuthorityTest()
	s.state.contest.Pending = &domain.Intent{
		OperationID: authorityTestID(10),
		Schedule:    domain.Schedule{Revision: b.Revision + 1, StartsAt: b.StartsAt.Add(time.Minute)},
	}
	d := mustAuthorize(t, a, b, domain.DeferredNoGrant).Decision
	if d.Reason != domain.ScheduleUnconfirmed {
		t.Fatalf("pending reschedule decision: %#v", d)
	}
	s.state.contest.Pending = nil
	registration := s.state.registration
	s.state.registration = nil
	d = mustAuthorize(t, a, b, domain.DeniedIneligible).Decision
	if d.Reason != domain.RegistrationIneligible || d.Revision != 2 {
		t.Fatalf("definitive registration decision: %#v", d)
	}
	s.state.registration = registration
	if got := mustAuthorize(t, a, b, domain.DeniedIneligible).Decision; got != d {
		t.Fatal("terminal denial changed after registration")
	}
	if got := mustResolve(t, a, b, domain.SealNoGrant, domain.DeniedIneligible).Decision; got != d {
		t.Fatal("explicit seal rewrote terminal denial")
	}
}

func TestAuthorityLostResponsesAndRollback(t *testing.T) {
	ctx := context.Background()
	for _, mode := range []domain.ResolveMode{domain.Observe, domain.SealNoGrant} {
		t.Run(string(mode), func(t *testing.T) {
			a, s, b := newAuthorityTest()
			s.rollback = true
			state, err := a.AuthorizeReminderAttempt(ctx, NotificationReminderCaller, b)
			if state != (domain.Attempt{}) || err != ErrUnavailable || len(s.state.slots) != 0 {
				t.Fatal("rollback exposed a grant or kept a slot")
			}
			unknown := mustResolve(t, a, b, domain.Observe, domain.Unknown)
			if unknown.Decision.Revision != 0 || unknown.Decision.Grant != nil {
				t.Fatal("observation of absence carried authoritative evidence")
			}
			s.loseResponse = true
			want := domain.Granted
			switch mode {
			case domain.Observe:
				state, err = a.AuthorizeReminderAttempt(ctx, NotificationReminderCaller, b)
			case domain.SealNoGrant:
				state, err = a.ResolveReminderAttempt(ctx, NotificationReminderCaller, b, mode)
				want = domain.ClosedNoGrant
			}
			if state != (domain.Attempt{}) || err != ErrUnavailable {
				t.Fatal("lost response returned unverified commit evidence")
			}
			s.state.now = b.StartsAt.Add(time.Minute)
			mustResolve(t, a, b, domain.Observe, want)
			mustAuthorize(t, a, b, want)
			if len(s.state.history[b.AttemptID]) != 1 {
				t.Fatal("lost response caused a duplicate assessment")
			}
		})
	}
}

func TestAuthoritySealsExistingDeferral(t *testing.T) {
	a, s, b := newAuthorityTest()
	s.state.registerErr = ErrEligibilityUncertain
	mustAuthorize(t, a, b, domain.DeferredNoGrant)
	sealed := mustResolve(t, a, b, domain.SealNoGrant, domain.ClosedNoGrant)
	if sealed.Decision.Revision != 2 || sealed.Decision.Reason != domain.ExplicitSeal {
		t.Fatalf("deferral seal: %#v", sealed)
	}
	s.state.registerErr = nil
	if restored := mustAuthorize(t, a, b, domain.ClosedNoGrant); restored != sealed {
		t.Fatal("eligibility recovery reopened a sealed attempt")
	}
	replacement := b
	replacement.AttemptID = authorityTestID(8)
	replacement.PredecessorAttemptID = b.AttemptID
	mustAuthorize(t, a, replacement, domain.Granted)
}

func TestAuthorityLostOutcomeAndSamePredecessorReevaluation(t *testing.T) {
	a, s, first := newAuthorityTest()
	ctx := context.Background()
	second := first
	second.AttemptID, second.PredecessorAttemptID = authorityTestID(8), first.AttemptID
	// Missing predecessor evidence is temporary even if there is no current
	// grant. A later committed predecessor grant still blocks while unresolved.
	waiting := mustAuthorize(t, a, second, domain.DeferredNoGrant)
	if waiting.Decision.Reason != domain.PredecessorUnresolved {
		t.Fatal("missing predecessor was not deferred")
	}
	grant := mustAuthorize(t, a, first, domain.Granted)
	s.state.now = grant.Decision.Grant.NotAfter.Add(time.Nanosecond)
	waiting = mustAuthorize(t, a, second, domain.DeferredNoGrant)
	if waiting.Decision.Reason != domain.PredecessorUnresolved || waiting.Decision.Revision != 2 {
		t.Fatal("expired grant was treated as proof of no effect")
	}
	report := reportFor(grant, domain.TransientNotAccepted)
	s.loseResponse = true
	ok, err := a.RecordReminderAttemptOutcome(ctx, NotificationReminderCaller, first, report)
	if ok != (domain.Attempt{}) || err != ErrUnavailable {
		t.Fatal("lost report response exposed unverified authoritative outcome")
	}
	stored := mustResolve(t, a, first, domain.Observe, domain.Granted)
	if stored.Outcome == nil || stored.Outcome.Report != report || stored.Outcome.Revision != 1 ||
		!stored.Outcome.CommittedAt.Equal(s.state.now) {
		t.Fatalf("lost report did not recover exact outcome: %#v", stored)
	}
	s.state.now = s.state.now.Add(time.Second)
	replayed, err := a.RecordReminderAttemptOutcome(ctx, NotificationReminderCaller, first, report)
	if err != nil || replayed.Outcome == nil || *replayed.Outcome != *stored.Outcome {
		t.Fatal("outcome replay changed committed evidence")
	}
	report.RecordedAt = report.RecordedAt.Add(time.Nanosecond)
	if changed, err := a.RecordReminderAttemptOutcome(ctx, NotificationReminderCaller, first, report); changed != (domain.Attempt{}) || err != ErrConflict {
		t.Fatal("contradictory evidence was accepted")
	}
	newGrant := mustAuthorize(t, a, second, domain.Granted)
	if newGrant.Decision.Revision != 3 || newGrant.Outcome != nil {
		t.Fatal("predecessor outcome was merged into waiting decision evidence")
	}
	third := first
	third.AttemptID, third.PredecessorAttemptID = authorityTestID(9), first.AttemptID
	if state, err := a.AuthorizeReminderAttempt(ctx, NotificationReminderCaller, third); state != (domain.Attempt{}) || err != ErrConflict {
		t.Fatal("stale predecessor bypassed the newer channel grant")
	}
}

func TestAuthorityOutcomeLegalityByChannel(t *testing.T) {
	tests := []struct {
		outcome    domain.OutcomeKind
		emailLegal bool
		inAppLegal bool
		emailRetry bool
		inAppRetry bool
	}{
		{domain.NotStarted, true, true, true, true},
		{domain.TransientNotAccepted, true, false, true, false},
		{domain.PermanentNotAccepted, true, false, false, false},
		{domain.RelayAccepted, true, false, false, false},
		{domain.Indeterminate, true, false, false, false},
		{domain.EffectCommitted, false, true, false, false},
		{domain.EffectNotCommitted, false, true, false, true},
	}
	for _, tc := range tests {
		for _, channel := range []domain.Channel{domain.Email, domain.InApp} {
			t.Run(string(channel)+"/"+string(tc.outcome), func(t *testing.T) {
				a, s, b := newAuthorityTest()
				b.Channel = channel
				grant := mustAuthorize(t, a, b, domain.Granted)
				s.state.now = b.StartsAt.Add(-10 * time.Second)
				report := reportFor(grant, tc.outcome)
				state, err := a.RecordReminderAttemptOutcome(context.Background(), NotificationReminderCaller, b, report)
				legal, retry := tc.emailLegal, tc.emailRetry
				if channel == domain.InApp {
					legal, retry = tc.inAppLegal, tc.inAppRetry
				}
				if legal {
					if err != nil || state.Outcome == nil {
						t.Fatalf("legal report rejected: %v", err)
					}
				} else if err != ErrInvalid || state != (domain.Attempt{}) ||
					mustResolve(t, a, b, domain.Observe, domain.Granted).Outcome != nil {
					t.Fatalf("illegal report mutated outcome: %#v, %v", state, err)
				}
				next := b
				next.AttemptID, next.PredecessorAttemptID = authorityTestID(8), b.AttemptID
				want := domain.DeferredNoGrant
				if retry {
					want = domain.Granted
				}
				mustAuthorize(t, a, next, want)
			})
		}
	}
}

func TestAuthoritySanitizesFailuresAndRejectsForeignBinding(t *testing.T) {
	a, s, b := newAuthorityTest()
	ctx := context.Background()
	if state, err := a.AuthorizeReminderAttempt(ctx, ReminderCaller(0), b); state != (domain.Attempt{}) || err != ErrReminderCaller {
		t.Fatal("unauthenticated caller reached authority")
	}
	s.state.registerErr = errors.New("private database diagnostic for recipient")
	if state, err := a.AuthorizeReminderAttempt(ctx, NotificationReminderCaller, b); state != (domain.Attempt{}) ||
		err != ErrUnavailable || len(s.state.attempts) != 0 {
		t.Fatal("database issue became durable evidence or an unsanitized error")
	}
	s.state.registerErr = nil
	grant := mustAuthorize(t, a, b, domain.Granted)
	foreign := b
	foreign.UserID = authorityTestID(50)
	if state, err := a.ResolveReminderAttempt(ctx, NotificationReminderCaller, foreign, domain.Observe); state != (domain.Attempt{}) ||
		err != ErrConflict {
		t.Fatal("foreign binding recovered another recipient's state")
	}
	foreign = b
	foreign.Channel = domain.InApp
	if state, err := a.RecordReminderAttemptOutcome(ctx, NotificationReminderCaller, foreign, reportFor(grant, domain.NotStarted)); state != (domain.Attempt{}) ||
		err != ErrConflict {
		t.Fatal("cross-channel binding recovered or mutated evidence")
	}
}

func TestAuthorityReplacementThroughSealedRetryRequiresSafeGrantOutcome(t *testing.T) {
	a, _, first := newAuthorityTest()
	grant := mustAuthorize(t, a, first, domain.Granted)
	second := first
	second.AttemptID, second.PredecessorAttemptID = authorityTestID(8), first.AttemptID
	mustResolve(t, a, second, domain.SealNoGrant, domain.ClosedNoGrant)
	third := second
	third.AttemptID, third.PredecessorAttemptID = authorityTestID(9), second.AttemptID
	waiting := mustAuthorize(t, a, third, domain.DeferredNoGrant)
	if waiting.Decision.Reason != domain.PredecessorUnresolved {
		t.Fatal("seal incorrectly resolved an earlier physical grant")
	}
	if _, err := a.RecordReminderAttemptOutcome(context.Background(), NotificationReminderCaller, first, reportFor(grant, domain.NotStarted)); err != nil {
		t.Fatal(err)
	}
	granted := mustAuthorize(t, a, third, domain.Granted)
	if granted.Decision.Revision != 2 {
		t.Fatal("did not recover the same waiting attempt")
	}
}

func TestAuthorityDeferredRetryCanonicalizesRevisionStart(t *testing.T) {
	a, s, b := newAuthorityTest()
	s.state.registerErr = ErrEligibilityUncertain
	mustAuthorize(t, a, b, domain.DeferredNoGrant)
	s.state.registerErr = nil
	b.StartsAt = b.StartsAt.In(time.FixedZone("offset", 3600))
	result := mustAuthorize(t, a, b, domain.Granted)
	if result.Binding.StartsAt.Location() != time.UTC || result.Decision.Revision != 2 {
		t.Fatal("same revision instant did not recover its canonical binding")
	}
}

func TestAuthorityDelayedCommitPreservesExpiredGrantEvidence(t *testing.T) {
	a, s, binding := newAuthorityTest()
	s.state.now = binding.StartsAt.Add(-time.Nanosecond)
	s.commitNow = binding.StartsAt.Add(time.Second)
	s.loseResponse = true
	result, err := a.AuthorizeReminderAttempt(context.Background(), NotificationReminderCaller, binding)
	if result != (domain.Attempt{}) || err != ErrUnavailable {
		t.Fatalf("ambiguous commit returned evidence: %v, %v", result.Decision.Class, err)
	}
	recovered := mustResolve(t, a, binding, domain.SealNoGrant, domain.Granted)
	grant := recovered.Decision.Grant
	if grant == nil || !grant.NotAfter.Equal(binding.StartsAt) || !s.state.now.After(grant.NotAfter) {
		t.Fatal("delayed durable grant was renewed or sealed instead of recovered")
	}
}

func TestAuthoritySealedPredecessorKeepsEarlierUncertainty(t *testing.T) {
	for _, hasDeferral := range []bool{false, true} {
		t.Run(fmt.Sprintf("earlier deferral %t", hasDeferral), func(t *testing.T) {
			authority, store, first := newAuthorityTest()
			if hasDeferral {
				store.state.registerErr = ErrEligibilityUncertain
				mustAuthorize(t, authority, first, domain.DeferredNoGrant)
				store.state.registerErr = nil
			} else {
				mustResolve(t, authority, first, domain.Observe, domain.Unknown)
			}
			second := first
			second.AttemptID = authorityTestID(8)
			second.PredecessorAttemptID = first.AttemptID
			mustResolve(t, authority, second, domain.SealNoGrant, domain.ClosedNoGrant)

			third := second
			third.AttemptID = authorityTestID(9)
			third.PredecessorAttemptID = second.AttemptID
			waiting := mustAuthorize(t, authority, third, domain.DeferredNoGrant)
			if waiting.Decision.Reason != domain.PredecessorUnresolved || waiting.Decision.Revision != 1 ||
				waiting.Decision.Grant != nil || len(store.state.slots) != 0 {
				t.Fatalf("seal erased earlier uncertainty: %#v", waiting.Decision)
			}

			mustResolve(t, authority, first, domain.SealNoGrant, domain.ClosedNoGrant)
			grant := mustAuthorize(t, authority, third, domain.Granted)
			if grant.Decision.Revision != 2 || grant.Decision.Grant == nil {
				t.Fatalf("same attempt did not recover after terminal predecessor evidence: %#v", grant.Decision)
			}
		})
	}
}

func TestAuthoritySlotlessPredecessorRejectsForeignAndCyclicChains(t *testing.T) {
	for _, cycle := range []bool{false, true} {
		t.Run(fmt.Sprintf("cycle %t", cycle), func(t *testing.T) {
			authority, store, first := newAuthorityTest()
			second := first
			second.AttemptID = authorityTestID(8)
			second.PredecessorAttemptID = first.AttemptID
			if cycle {
				first.PredecessorAttemptID = second.AttemptID
			} else {
				first.DeliveryID = authorityTestID(80)
			}
			mustResolve(t, authority, first, domain.SealNoGrant, domain.ClosedNoGrant)
			mustResolve(t, authority, second, domain.SealNoGrant, domain.ClosedNoGrant)
			third := second
			third.AttemptID = authorityTestID(9)
			third.PredecessorAttemptID = second.AttemptID
			state, err := authority.AuthorizeReminderAttempt(context.Background(), NotificationReminderCaller, third)
			if err != ErrConflict || state != (domain.Attempt{}) || len(store.state.slots) != 0 {
				t.Fatalf("invalid predecessor chain supplied authority: %#v, %v", state, err)
			}
			mustResolve(t, authority, third, domain.Observe, domain.Unknown)
		})
	}
}

func TestAuthoritySlotlessPredecessorWalkHasBound(t *testing.T) {
	authority, store, b := newAuthorityTest()
	var predecessor string
	for i := 0; i <= maxPredecessorDepth; i++ {
		link := b
		link.AttemptID = authorityTestID(200 + i)
		link.PredecessorAttemptID = predecessor
		mustResolve(t, authority, link, domain.SealNoGrant, domain.ClosedNoGrant)
		predecessor = link.AttemptID
	}
	b.PredecessorAttemptID = predecessor
	state, err := authority.AuthorizeReminderAttempt(context.Background(), NotificationReminderCaller, b)
	if err != ErrUnavailable || state != (domain.Attempt{}) || len(store.state.slots) != 0 {
		t.Fatalf("over-budget predecessor chain supplied authority: %#v, %v", state, err)
	}
	mustResolve(t, authority, b, domain.Observe, domain.Unknown)
	b.PredecessorAttemptID = authorityTestID(200 + maxPredecessorDepth - 1)
	mustAuthorize(t, authority, b, domain.Granted)
}

type cancelingPredecessorStore struct {
	Store
	attemptID string
	cancel    context.CancelFunc
}

func (s cancelingPredecessorStore) Transact(ctx context.Context, contestID string, fn func(Tx) error) error {
	return s.Store.Transact(ctx, contestID, func(tx Tx) error {
		return fn(cancelingPredecessorTx{Tx: tx, attemptID: s.attemptID, cancel: s.cancel})
	})
}

type cancelingPredecessorTx struct {
	Tx
	attemptID string
	cancel    context.CancelFunc
}

func (tx cancelingPredecessorTx) Attempt(id string) (*domain.Attempt, error) {
	prior, err := tx.Tx.Attempt(id)
	if id == tx.attemptID {
		tx.cancel()
	}
	return prior, err
}

func TestAuthorityCancellationDuringPredecessorWalkWithholdsEvidence(t *testing.T) {
	authority, store, first := newAuthorityTest()
	mustResolve(t, authority, first, domain.SealNoGrant, domain.ClosedNoGrant)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	authority.store = cancelingPredecessorStore{Store: store, attemptID: first.AttemptID, cancel: cancel}
	second := first
	second.AttemptID = authorityTestID(8)
	second.PredecessorAttemptID = first.AttemptID
	state, err := authority.AuthorizeReminderAttempt(ctx, NotificationReminderCaller, second)
	if ctx.Err() == nil || err != ErrUnavailable || state != (domain.Attempt{}) || len(store.state.slots) != 0 {
		t.Fatalf("canceled predecessor walk supplied authority: %#v, %v", state, err)
	}
	mustResolve(t, authority, second, domain.Observe, domain.Unknown)
}
