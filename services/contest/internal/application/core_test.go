package application

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

const coreContestID = "a0000000-0000-4000-8000-000000000001"

func TestCoreRecoversIntentAndRequiresCompleteProblemEvidence(t *testing.T) {
	ctx := context.Background()
	core, store := newCoreFixture()
	draft := coreDraft(store.now.Add(time.Hour))
	intent, err := core.BeginSchedule(ctx, coreContestID, 0, draft)
	if err != nil || intent.OperationID == "" || intent.Schedule.Revision != 1 {
		t.Fatalf("begin = %+v, %v", intent, err)
	}

	draft.ProblemIDs[0] = 99
	intent.Schedule.ProblemIDs[0] = 98
	intent, err = core.BeginSchedule(ctx, coreContestID, 0, coreDraft(store.now.Add(time.Hour)))
	if err != nil || intent.OperationID != "d0000000-0000-4000-8000-000000000001" || intent.Schedule.ProblemIDs[0] != 1 {
		t.Fatalf("recovered intent = %+v, %v", intent, err)
	}

	if _, err := core.BeginSchedule(ctx, coreContestID, 0, coreDraft(store.now.Add(2*time.Hour))); !errors.Is(err, ErrConflict) {
		t.Fatalf("competing pending intent returned %v", err)
	}
	partial := coreEvidence(intent)
	partial.ConfirmedProblemIDs = partial.ConfirmedProblemIDs[:3]
	duplicate := coreEvidence(intent)
	duplicate.ConfirmedProblemIDs[0] = duplicate.ConfirmedProblemIDs[1]
	stale := coreEvidence(intent)
	stale.OperationID = "d0000000-0000-4000-8000-000000000090"
	foreign := coreEvidence(intent)
	foreign.ContestID = "a0000000-0000-4000-8000-000000000002"
	wrongStart := coreEvidence(intent)
	wrongStart.StartsAt = wrongStart.StartsAt.Add(time.Minute)
	wrongEnd := coreEvidence(intent)
	wrongEnd.EndsAt = wrongEnd.EndsAt.Add(time.Minute)
	for _, evidence := range []domain.ReservationEvidence{partial, duplicate, stale, foreign, wrongStart, wrongEnd} {
		if _, err := core.ConfirmSchedule(ctx, evidence); !errors.Is(err, ErrConflict) {
			t.Fatalf("unmatched evidence returned %v", err)
		}
	}
	if store.state.contest.CurrentRevision != 0 || len(store.state.schedules) != 0 || store.state.contest.Pending == nil {
		t.Fatal("unmatched evidence changed the authoritative revision")
	}
	if _, err := core.Register(ctx, coreContestID, "c0000000-0000-4000-8000-000000000001"); !errors.Is(err, ErrConflict) {
		t.Fatalf("unconfirmed schedule allowed registration: %v", err)
	}

	evidence := coreEvidence(intent)
	slices.Reverse(evidence.ConfirmedProblemIDs)
	first, err := core.ConfirmSchedule(ctx, evidence)
	if err != nil || first.Revision != 1 || !first.StartsAt.Equal(intent.Schedule.StartsAt) {
		t.Fatalf("confirm = %+v, %v", first, err)
	}
	got, err := core.ConfirmSchedule(ctx, evidence)
	if err != nil || !sameSchedule(got, first) || store.state.contest.Pending != nil {
		t.Fatalf("lost confirmation recovery = %+v, %v", got, err)
	}
	beginReplay, err := core.BeginSchedule(ctx, coreContestID, 0, coreDraft(first.StartsAt))
	if err != nil || beginReplay.OperationID != intent.OperationID {
		t.Fatalf("lost begin/confirm recovery = %+v, %v", beginReplay, err)
	}
}

func TestCoreReschedulePreservesHistoryAndRejectsClosedOrStaleTransitions(t *testing.T) {
	ctx := context.Background()
	core, store := newCoreFixture()
	start := store.now.Add(time.Hour)
	baseline := confirmCoreDraft(t, core, 0, coreDraft(start))
	noChange := coreDraft(start)
	if _, err := core.BeginSchedule(ctx, coreContestID, 1, noChange); !errors.Is(err, ErrConflict) {
		t.Fatalf("unchanged start returned %v", err)
	}

	replacement := coreDraft(start.Add(15 * time.Minute))
	replacement.ProblemIDs[0] = 5
	if _, err := core.BeginSchedule(ctx, coreContestID, 1, replacement); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed reservation set returned %v", err)
	}
	next := confirmCoreDraft(t, core, 1, coreDraft(start.Add(30*time.Minute)))
	if store.state.contest.CurrentRevision != 2 || !sameSchedule(store.state.schedules[1], baseline.Schedule) {
		t.Fatal("valid reschedule failed to preserve immutable history")
	}
	if _, err := core.ConfirmSchedule(ctx, coreEvidence(baseline)); !errors.Is(err, ErrConflict) {
		t.Fatalf("superseded evidence returned %v", err)
	}

	pending, err := core.BeginSchedule(ctx, coreContestID, 2, coreDraft(start.Add(2*time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	store.now = next.Schedule.StartsAt
	if _, err := core.ConfirmSchedule(ctx, coreEvidence(pending)); !errors.Is(err, ErrConflict) {
		t.Fatalf("confirmation after the current start returned %v", err)
	}
	if store.state.contest.CurrentRevision != 2 || store.state.contest.Pending.OperationID != pending.OperationID {
		t.Fatal("rejected transition changed the confirmed revision or lost the pending operation")
	}
}

func TestCoreValidatesContestScheduleShape(t *testing.T) {
	ctx := context.Background()
	core, store := newCoreFixture()
	draft := coreDraft(store.now.Add(time.Hour))
	draft.EndsAt = draft.StartsAt.Add(time.Hour)
	if _, err := core.BeginSchedule(ctx, coreContestID, 0, draft); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid duration returned %v", err)
	}
	draft = coreDraft(store.now.Add(time.Hour))
	draft.ProblemIDs = draft.ProblemIDs[:3]
	if _, err := core.BeginSchedule(ctx, coreContestID, 0, draft); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid count returned %v", err)
	}
	draft = coreDraft(store.now.Add(time.Hour))
	draft.ProblemIDs[0] = draft.ProblemIDs[1]
	if _, err := core.BeginSchedule(ctx, coreContestID, 0, draft); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate problem returned %v", err)
	}
	for _, id := range []int64{0, -1} {
		draft = coreDraft(store.now.Add(time.Hour))
		draft.ProblemIDs[0] = id
		if _, err := core.BeginSchedule(ctx, coreContestID, 0, draft); !errors.Is(err, ErrInvalid) {
			t.Fatalf("nonpositive problem %d returned %v", id, err)
		}
	}
}

func TestCoreRegistrationIsAtomicAndIdempotentAcrossConcurrentRequests(t *testing.T) {
	ctx := context.Background()
	core, store := newCoreFixture()
	draft := coreDraft(store.now.Add(time.Hour))
	confirmCoreDraft(t, core, 0, draft)
	store.now = draft.StartsAt.Add(time.Minute)
	store.publishErr = errors.New("fixture internal publication details")
	registration, err := core.Register(ctx, coreContestID, "c0000000-0000-4000-8000-000000000001")
	if err != ErrUnavailable || registration != (domain.Registration{}) ||
		len(store.state.registrations) != 0 || len(store.state.publications) != 0 {
		t.Fatalf("failed atomic registration = %+v, %v", registration, err)
	}
	store.publishErr = nil

	type response struct {
		registration domain.Registration
		err          error
	}
	results := make(chan response, 2)
	begin := make(chan struct{})
	for range 2 {
		go func() {
			<-begin
			registration, err := core.Register(ctx, coreContestID, "c0000000-0000-4000-8000-000000000001")
			results <- response{registration, err}
		}()
	}
	close(begin)
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.registration.ID == "" || first.registration != second.registration {
		t.Fatalf("concurrent results = %+v and %+v", first, second)
	}
	if len(store.state.registrations) != 1 || len(store.state.publications) != 1 {
		t.Fatal("concurrent registration did not produce exactly one registration and publication")
	}
	publication := store.state.publications[0]
	if publication.ContestID != coreContestID || publication.Registration != first.registration ||
		!publication.OccurredAt.Equal(store.now) {
		t.Fatalf("publication = %+v", publication)
	}

	store.now = draft.EndsAt
	if _, err := core.Register(ctx, coreContestID, "c0000000-0000-4000-8000-000000000002"); !errors.Is(err, ErrConflict) {
		t.Fatalf("new registration at exclusive end returned %v", err)
	}
	got, err := core.Register(ctx, coreContestID, "c0000000-0000-4000-8000-000000000001")
	if err != nil || got != first.registration || len(store.state.publications) != 1 {
		t.Fatalf("existing registration recovery after end = %+v, %v", got, err)
	}
}

func confirmCoreDraft(t *testing.T, core *Core, expectedRevision int64, schedule domain.Schedule) domain.Intent {
	t.Helper()
	intent, err := core.BeginSchedule(context.Background(), coreContestID, expectedRevision, schedule)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := core.ConfirmSchedule(context.Background(), coreEvidence(intent)); err != nil {
		t.Fatal(err)
	}
	return intent
}

func coreDraft(start time.Time) domain.Schedule {
	return domain.Schedule{StartsAt: start, EndsAt: start.Add(90 * time.Minute), ProblemIDs: []int64{1, 2, 3, 4}}
}

func coreEvidence(intent domain.Intent) domain.ReservationEvidence {
	return domain.ReservationEvidence{
		OperationID: intent.OperationID, ContestID: coreContestID, Revision: intent.Schedule.Revision,
		StartsAt: intent.Schedule.StartsAt, EndsAt: intent.Schedule.EndsAt,
		ConfirmedProblemIDs: slices.Clone(intent.Schedule.ProblemIDs),
	}
}

func newCoreFixture() (*Core, *coreStore) {
	store := &coreStore{
		now: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC),
		state: coreState{
			schedules: make(map[int64]domain.Schedule), registrations: make(map[string]domain.Registration),
		},
	}
	var allocated int
	return NewCore(store, func() (string, error) {
		allocated++
		return fmt.Sprintf("d0000000-0000-4000-8000-%012x", allocated), nil
	}), store
}

type coreState struct {
	contest       *domain.Contest
	schedules     map[int64]domain.Schedule
	registrations map[string]domain.Registration
	publications  []domain.RegistrationPublication
}

type coreStore struct {
	mu         sync.Mutex
	now        time.Time
	publishErr error
	state      coreState
}

func (s *coreStore) Transact(_ context.Context, contestID string, fn func(Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if contestID != coreContestID {
		return fn(&coreTx{})
	}
	next := s.state
	if next.contest != nil {
		contest := *next.contest
		next.contest = &contest
	}
	next.schedules = maps.Clone(next.schedules)
	next.registrations = maps.Clone(next.registrations)
	next.publications = slices.Clone(next.publications)
	tx := &coreTx{state: next, now: s.now, publishErr: s.publishErr}
	if err := fn(tx); err != nil {
		return err
	}
	s.state = tx.state
	return nil
}

type coreTx struct {
	Tx
	state      coreState
	now        time.Time
	publishErr error
}

func (tx *coreTx) Now() (time.Time, error)           { return tx.now, nil }
func (tx *coreTx) Contest() (*domain.Contest, error) { return tx.state.contest, nil }

func (tx *coreTx) SaveContest(contest domain.Contest) error {
	// Snapshot pending evidence at the write, as the SQL adapter does.
	if contest.Pending != nil {
		pending := *contest.Pending
		pending.Schedule.ProblemIDs = slices.Clone(pending.Schedule.ProblemIDs)
		contest.Pending = &pending
	}
	tx.state.contest = &contest
	return nil
}

func (tx *coreTx) Schedule(revision int64) (*domain.Schedule, error) {
	schedule, ok := tx.state.schedules[revision]
	if !ok {
		return nil, nil
	}
	return &schedule, nil
}

func (tx *coreTx) InsertSchedule(schedule domain.Schedule) error {
	if _, exists := tx.state.schedules[schedule.Revision]; exists {
		return errors.New("duplicate schedule")
	}
	tx.state.schedules[schedule.Revision] = schedule
	return nil
}

func (tx *coreTx) Registration(userID string) (*domain.Registration, error) {
	registration, ok := tx.state.registrations[userID]
	if !ok {
		return nil, nil
	}
	return &registration, nil
}

func (tx *coreTx) InsertRegistration(registration domain.Registration) error {
	if _, exists := tx.state.registrations[registration.UserID]; exists {
		return errors.New("duplicate registration")
	}
	tx.state.registrations[registration.UserID] = registration
	return nil
}

func (tx *coreTx) PublishRegistration(publication domain.RegistrationPublication) error {
	if tx.publishErr != nil {
		return tx.publishErr
	}
	tx.state.publications = append(tx.state.publications, publication)
	return nil
}
