package reviewdigest

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	domain "go-judge-system/services/problem/internal/domain/reviewdigest"
)

type repositoryFunc func(context.Context, domain.Binding) (domain.Snapshot, error)

func (f repositoryFunc) GetOrCreate(ctx context.Context, b domain.Binding) (domain.Snapshot, error) {
	return f(ctx, b)
}

type clockFunc func() time.Time

func (f clockFunc) Now() time.Time { return f() }

const requestID = "8bf9d3fe-96d5-4d66-9746-01d945bf0321"
const caller = "spiffe://astracode/notification"

func dueTime() time.Time { return time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC) }
func evidence() domain.Snapshot {
	return domain.Snapshot{ID: "f1432faa-7839-42b9-a016-6c2af7efb021", ObservedAt: domain.NewInstant(dueTime().Add(time.Minute)), ExpiresAt: domain.NewInstant(dueTime().Add(15 * time.Minute)), ProblemCount: 3, QuizCount: 4}
}
func fixedClock() domain.Clock {
	return clockFunc(func() time.Time { return dueTime().Add(2 * time.Minute) })
}

// The repository double supplies evidence only. These application tests do not
// establish database durability, actual queue coverage or SQL acceptance.
func TestReviewDigestReplay(t *testing.T) {
	want := evidence()
	want.ObservedAt.Nanos = 123456789
	calls := 0
	service := New(repositoryFunc(func(_ context.Context, binding domain.Binding) (domain.Snapshot, error) {
		calls++
		if binding.RequestID != requestID || binding.Caller != caller || binding.Purpose != domain.CountsPurpose || binding.Due != domain.NewInstant(dueTime()) {
			t.Fatal("incorrect immutable binding")
		}
		return want, nil
	}), fixedClock())
	for i := 0; i < 2; i++ {
		got, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller)
		if err != nil || got != want {
			t.Fatalf("replay changed evidence: %#v %v", got, err)
		}
	}
	if calls != 2 {
		t.Fatal("unexpected internal retry")
	}
}

func TestReviewDigestLostResponse(t *testing.T) {
	var first domain.Binding
	calls := 0
	service := New(repositoryFunc(func(_ context.Context, binding domain.Binding) (domain.Snapshot, error) {
		calls++
		if calls == 1 {
			first = binding
			return domain.Snapshot{}, domain.ErrUnavailable
		}
		if binding != first {
			t.Fatal("recovery replaced request binding")
		}
		return evidence(), nil
	}), fixedClock())
	if _, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("retried uncertain outcome internally")
	}
	if got, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller); err != nil || got != evidence() {
		t.Fatalf("same-request recovery: %#v %v", got, err)
	}
}

func TestReviewDigestBindingConflict(t *testing.T) {
	service := New(repositoryFunc(func(_ context.Context, _ domain.Binding) (domain.Snapshot, error) {
		return domain.Snapshot{}, fmt.Errorf("private binding detail: %w", domain.ErrFailedPrecondition)
	}), fixedClock())
	_, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller)
	if err != domain.ErrFailedPrecondition {
		t.Fatal("binding error was leaked or changed")
	}
}

func TestReviewDigestAuthoritativeEmpty(t *testing.T) {
	empty := evidence()
	empty.ProblemCount, empty.QuizCount = 0, 0
	service := New(repositoryFunc(func(context.Context, domain.Binding) (domain.Snapshot, error) { return empty, nil }), fixedClock())
	got, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller)
	if err != nil || got != empty {
		t.Fatalf("complete empty evidence: %#v %v", got, err)
	}
}

func TestReviewDigestApplicationCountBounds(t *testing.T) {
	for _, tc := range []struct {
		problem, quiz int64
		want          error
	}{
		{domain.MaxCount, domain.MaxCount, nil},
		{domain.MaxCount + 1, 0, domain.ErrOutOfRange},
		{0, domain.MaxCount + 1, domain.ErrOutOfRange},
		{-1, 0, domain.ErrOutOfRange},
		{0, -1, domain.ErrOutOfRange},
	} {
		response := evidence()
		response.ProblemCount, response.QuizCount = tc.problem, tc.quiz
		service := New(repositoryFunc(func(context.Context, domain.Binding) (domain.Snapshot, error) { return response, nil }), fixedClock())
		got, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller)
		if !errors.Is(err, tc.want) {
			t.Fatalf("counts (%d,%d): %v", tc.problem, tc.quiz, err)
		}
		if err == nil && got != response {
			t.Fatal("rounded exact maximum")
		}
		if err != nil && got != (domain.Snapshot{}) {
			t.Fatal("returned partial overflow evidence")
		}
	}
}

func TestReviewDigestCoverageUnavailable(t *testing.T) {
	service := New(repositoryFunc(func(context.Context, domain.Binding) (domain.Snapshot, error) {
		return domain.Snapshot{}, domain.ErrUnavailable
	}), fixedClock())
	if got, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller); !errors.Is(err, domain.ErrUnavailable) || got != (domain.Snapshot{}) {
		t.Fatal("missing coverage became a successful zero")
	}
}

func TestReviewDigestStorageUnavailable(t *testing.T) {
	for _, storageErr := range []error{errors.New("private storage diagnostic"), fmt.Errorf("private wrapped diagnostic: %w", domain.ErrUnavailable)} {
		service := New(repositoryFunc(func(context.Context, domain.Binding) (domain.Snapshot, error) { return domain.Snapshot{}, storageErr }), fixedClock())
		if got, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller); err != domain.ErrUnavailable || got != (domain.Snapshot{}) {
			t.Fatal("storage error was exposed or treated as zero")
		}
	}
}

func TestReviewDigestClockDisagreement(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*domain.Snapshot)
		want   error
	}{
		{"future_database", func(s *domain.Snapshot) { s.ObservedAt = domain.NewInstant(dueTime().Add(3 * time.Minute)) }, domain.ErrUnavailable},
		{"prewindow_database", func(s *domain.Snapshot) { s.ObservedAt = domain.NewInstant(dueTime().Add(-time.Nanosecond)) }, domain.ErrUnavailable},
		{"database_at_exclusive_cutoff", func(s *domain.Snapshot) { s.ObservedAt = s.ExpiresAt }, domain.ErrUnavailable},
		{"changed_expiry", func(s *domain.Snapshot) { s.ExpiresAt = domain.NewInstant(dueTime().Add(16 * time.Minute)) }, domain.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := evidence()
			tc.mutate(&response)
			service := New(repositoryFunc(func(context.Context, domain.Binding) (domain.Snapshot, error) { return response, nil }), fixedClock())
			if _, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller); !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
		})
	}
}

func TestReviewDigestCutoffDuringStorage(t *testing.T) {
	clockCalls := 0
	clock := clockFunc(func() time.Time {
		clockCalls++
		if clockCalls == 1 {
			return dueTime().Add(time.Minute)
		}
		return dueTime().Add(15 * time.Minute)
	})
	service := New(repositoryFunc(func(context.Context, domain.Binding) (domain.Snapshot, error) { return evidence(), nil }), clock)
	if got, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller); !errors.Is(err, domain.ErrFailedPrecondition) || got != (domain.Snapshot{}) {
		t.Fatal("returned success at exclusive cutoff")
	}
}

func TestReviewDigestApplicationValidation(t *testing.T) {
	service := New(repositoryFunc(func(context.Context, domain.Binding) (domain.Snapshot, error) {
		t.Fatal("invalid input reached storage")
		return evidence(), nil
	}), fixedClock())
	for _, tc := range []struct {
		id   string
		due  domain.Instant
		who  string
		want error
	}{
		{"invalid", domain.NewInstant(dueTime()), caller, domain.ErrInvalidArgument},
		{requestID, domain.Instant{Seconds: 1, Nanos: -1}, caller, domain.ErrInvalidArgument},
		{requestID, domain.NewInstant(dueTime()), "", domain.ErrInvalidArgument},
		{requestID, domain.NewInstant(dueTime().Add(-24 * time.Hour)), caller, domain.ErrFailedPrecondition},
	} {
		if _, err := service.Execute(context.Background(), tc.id, tc.due, tc.who); !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
	}
}

func TestReviewDigestApplicationCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	service := New(repositoryFunc(func(got context.Context, _ domain.Binding) (domain.Snapshot, error) {
		if got != ctx {
			t.Fatal("lost cancellation context")
		}
		cancel()
		return evidence(), nil
	}), fixedClock())
	if got, err := service.Execute(ctx, requestID, domain.NewInstant(dueTime()), caller); !errors.Is(err, context.Canceled) || got != (domain.Snapshot{}) {
		t.Fatal("late success after cancellation")
	}
	service = New(repositoryFunc(func(context.Context, domain.Binding) (domain.Snapshot, error) {
		t.Fatal("canceled call reached storage")
		return evidence(), nil
	}), fixedClock())
	if _, err := service.Execute(ctx, requestID, domain.NewInstant(dueTime()), caller); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestReviewDigestApplicationFinalValidationCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clockCalls, repositoryCalls := 0, 0
	clock := clockFunc(func() time.Time {
		clockCalls++
		if clockCalls == 2 {
			// The earlier post-repository check has already passed. Cancellation
			// during the final clock read must still suppress valid evidence.
			cancel()
		}
		return dueTime().Add(2 * time.Minute)
	})
	service := New(repositoryFunc(func(context.Context, domain.Binding) (domain.Snapshot, error) {
		repositoryCalls++
		return evidence(), nil
	}), clock)
	got, err := service.Execute(ctx, requestID, domain.NewInstant(dueTime()), caller)
	if err != context.Canceled || got != (domain.Snapshot{}) {
		t.Fatal("final validation returned success after cancellation")
	}
	if clockCalls != 2 || repositoryCalls != 1 {
		t.Fatal("regression did not cancel in final validation or retried storage")
	}
}

func TestReviewDigestApplicationFailClosedConfiguration(t *testing.T) {
	for _, service := range []*Service{nil, New(nil, fixedClock()), New(repositoryFunc(func(context.Context, domain.Binding) (domain.Snapshot, error) { return evidence(), nil }), nil)} {
		if _, err := service.Execute(context.Background(), requestID, domain.NewInstant(dueTime()), caller); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatal("invalid configuration accepted")
		}
	}
}
