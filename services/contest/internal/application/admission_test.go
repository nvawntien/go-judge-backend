package application

import (
	"context"
	"errors"
	"maps"
	"sync"
	"testing"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

type admissionMemory struct {
	mu        sync.Mutex
	state     coreState
	now       time.Time
	records   map[string]domain.Admission
	loseReply bool
	rollback  bool
}

type admissionMemoryTx struct {
	*coreTx
	records map[string]domain.Admission
}

func (s *admissionMemory) Transact(ctx context.Context, contestID string, fn func(Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if contestID != coreContestID {
		return ErrConflict
	}
	tx := &admissionMemoryTx{coreTx: &coreTx{state: s.state, now: s.now}, records: maps.Clone(s.records)}
	if err := fn(tx); err != nil {
		return err
	}
	if s.rollback {
		return ErrUnavailable
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.records = tx.records
	if s.loseReply {
		s.loseReply = false
		return ErrUnavailable
	}
	return nil
}

func (tx *admissionMemoryTx) Admission(operationID string) (*domain.Admission, error) {
	admission, found := tx.records[operationID]
	if !found {
		return nil, nil
	}
	return &admission, nil
}

func (tx *admissionMemoryTx) InsertAdmission(admission domain.Admission) error {
	for _, old := range tx.records {
		if old.Binding.OperationID == admission.Binding.OperationID || old.Binding.SubmissionID == admission.Binding.SubmissionID {
			return ErrConflict
		}
	}
	tx.records[admission.Binding.OperationID] = admission
	return nil
}

func admissionFixture(t *testing.T) (*Admissions, *admissionMemory, domain.AdmissionBinding) {
	t.Helper()
	core, store := newCoreFixture()
	intent := confirmCoreDraft(t, core, 0, coreDraft(store.now.Add(time.Hour)))
	const user = "c0000000-0000-4000-8000-000000000001"
	if _, err := core.Register(context.Background(), coreContestID, user); err != nil {
		t.Fatal(err)
	}
	s := &admissionMemory{state: store.state, now: intent.Schedule.StartsAt, records: make(map[string]domain.Admission)}
	b := domain.AdmissionBinding{ContestID: coreContestID, OperationID: "e0000000-0000-4000-8000-000000000001", UserID: user, ProblemID: 1, SubmissionID: 1}
	return NewAdmissions(s), s, b
}

func TestAdmissionWindowAndMembership(t *testing.T) {
	for _, name := range []string{"before start", "at start", "before end", "at end", "unregistered", "foreign problem"} {
		t.Run(name, func(t *testing.T) {
			a, s, b := admissionFixture(t)
			start := s.now
			switch name {
			case "before start":
				s.now = start.Add(-time.Nanosecond)
			case "before end":
				s.now = start.Add(90*time.Minute - time.Nanosecond)
			case "at end":
				s.now = start.Add(90 * time.Minute)
			case "unregistered":
				b.UserID = "c0000000-0000-4000-8000-000000000099"
			case "foreign problem":
				b.ProblemID = 5
			}
			got, err := a.Admit(context.Background(), SubmissionAdmissionCaller, b)
			allowed := name == "at start" || name == "before end"
			if allowed {
				if err != nil || got.Binding != b || !got.AdmittedAt.Equal(s.now) || got.ScheduleRevision != 1 {
					t.Fatalf("admission = %+v, %v", got, err)
				}
			} else if !errors.Is(err, ErrConflict) || len(s.records) != 0 {
				t.Fatalf("denial = %+v, %v", got, err)
			}
		})
	}
}

func TestAdmissionLostReplyRecoveryAfterClosureAndBindingConflicts(t *testing.T) {
	a, s, b := admissionFixture(t)
	s.loseReply = true
	if _, err := a.Admit(context.Background(), SubmissionAdmissionCaller, b); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	want := s.records[b.OperationID]
	s.now = s.now.Add(2 * time.Hour)
	got, err := a.Admit(context.Background(), SubmissionAdmissionCaller, b)
	if err != nil || got != want {
		t.Fatalf("lost-reply recovery = %+v, %v", got, err)
	}
	resolved, err := a.Resolve(context.Background(), SubmissionAdmissionCaller, b)
	if err != nil || resolved == nil || *resolved != want {
		t.Fatalf("resolve = %+v, %v", resolved, err)
	}
	for _, name := range []string{"user", "problem", "submission"} {
		t.Run(name, func(t *testing.T) {
			changed := b
			switch name {
			case "user":
				changed.UserID = "c0000000-0000-4000-8000-000000000099"
			case "problem":
				changed.ProblemID++
			case "submission":
				changed.SubmissionID++
			}
			if _, err := a.Admit(context.Background(), SubmissionAdmissionCaller, changed); !errors.Is(err, ErrConflict) {
				t.Fatal(err)
			}
			if _, err := a.Resolve(context.Background(), SubmissionAdmissionCaller, changed); !errors.Is(err, ErrConflict) {
				t.Fatal(err)
			}
		})
	}
	if len(s.records) != 1 {
		t.Fatal("retry replaced admission")
	}
}

func TestAdmissionRollbackAndConcurrentRetry(t *testing.T) {
	a, s, b := admissionFixture(t)
	s.rollback = true
	if _, err := a.Admit(context.Background(), SubmissionAdmissionCaller, b); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	s.rollback = false
	if got, err := a.Resolve(context.Background(), SubmissionAdmissionCaller, b); got != nil || err != nil {
		t.Fatalf("rollback recovery = %+v, %v", got, err)
	}
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.Admit(context.Background(), SubmissionAdmissionCaller, b); err != nil {
				t.Errorf("concurrent admission: %v", err)
			}
		}()
	}
	wg.Wait()
	if len(s.records) != 1 {
		t.Fatalf("committed %d admissions", len(s.records))
	}
	other := b
	other.OperationID = "e0000000-0000-4000-8000-000000000002"
	if _, err := a.Admit(context.Background(), SubmissionAdmissionCaller, other); !errors.Is(err, ErrConflict) {
		t.Fatalf("reused submission: %v", err)
	}
	other.SubmissionID++
	if _, err := a.Admit(context.Background(), SubmissionAdmissionCaller, other); err != nil {
		t.Fatalf("distinct operation: %v", err)
	}
}

func TestAdmissionUntrustedCallerCancellationAndNumericValidation(t *testing.T) {
	a, s, b := admissionFixture(t)
	if _, err := a.Admit(context.Background(), "public", b); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := a.Resolve(context.Background(), "public", b); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Admit(ctx, SubmissionAdmissionCaller, b); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	for _, id := range []int64{0, -1} {
		changed := b
		changed.ProblemID = id
		if _, err := a.Admit(context.Background(), SubmissionAdmissionCaller, changed); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	if len(s.records) != 0 {
		t.Fatal("invalid request persisted")
	}
}

func TestAdmissionDurableClosureSurvivesClockRollbackAndRecoversReceipt(t *testing.T) {
	a, s, b := admissionFixture(t)
	original, err := a.Admit(context.Background(), SubmissionAdmissionCaller, b)
	if err != nil {
		t.Fatal(err)
	}
	s.state.contest.AdmissionClosedAt = s.now.Add(time.Hour)
	s.now = s.now.Add(time.Minute) // Time is inside the old window despite durable closure.
	recovered, err := a.Admit(context.Background(), SubmissionAdmissionCaller, b)
	if err != nil || recovered != original {
		t.Fatalf("receipt recovery: %+v %v", recovered, err)
	}
	b.OperationID = "e0000000-0000-4000-8000-000000000002"
	b.SubmissionID++
	if _, err := a.Admit(context.Background(), SubmissionAdmissionCaller, b); !errors.Is(err, ErrConflict) {
		t.Fatalf("closed manifest admitted new operation: %v", err)
	}
}
