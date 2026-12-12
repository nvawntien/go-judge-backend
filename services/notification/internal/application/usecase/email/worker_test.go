package email

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type workerFixture struct {
	due     func(context.Context, int) ([]uuid.UUID, error)
	recover func(context.Context, int) ([]entity.Fence, error)
	claim   func(context.Context, uuid.UUID) (entity.Fence, entity.AttemptState, error)
	process func(context.Context, entity.Fence) (entity.AttemptState, error)
	retry   func(context.Context, entity.ReminderDecision, time.Time) error
}

func (f workerFixture) DueEmailIDs(ctx context.Context, n int) ([]uuid.UUID, error) {
	return f.due(ctx, n)
}
func (f workerFixture) RecoverableEmailFences(ctx context.Context, n int) ([]entity.Fence, error) {
	return f.recover(ctx, n)
}
func (f workerFixture) ClaimAndProcess(ctx context.Context, id uuid.UUID) (entity.Fence, entity.AttemptState, error) {
	return f.claim(ctx, id)
}
func (f workerFixture) Process(ctx context.Context, fence entity.Fence) (entity.AttemptState, error) {
	return f.process(ctx, fence)
}
func (f workerFixture) ScheduleRetry(ctx context.Context, d entity.ReminderDecision, next time.Time) error {
	return f.retry(ctx, d, next)
}

func TestWorkerRecoversOriginalFenceThenPollsUntilCanceled(t *testing.T) {
	now := time.Now()
	d := grantAt(now)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := []string{}
	polls := 0
	f := workerFixture{
		recover: func(ctx context.Context, limit int) ([]entity.Fence, error) {
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) > workerReadTimeout || limit != workerBatchSize {
				t.Fatal("unbounded poll")
			}
			calls = append(calls, "recover")
			polls++
			if polls == 2 {
				return nil, nil
			}
			return []entity.Fence{d.Binding.Fence, d.Binding.Fence}, nil
		},
		process: func(_ context.Context, fence entity.Fence) (entity.AttemptState, error) {
			calls = append(calls, "process original")
			if fence != d.Binding.Fence {
				t.Fatal("recovery changed durable identity")
			}
			return entity.AttemptState{}, domain.ErrConflict
		},
		due: func(context.Context, int) ([]uuid.UUID, error) {
			calls = append(calls, "due")
			if polls == 2 {
				cancel()
			}
			return []uuid.UUID{d.Binding.Fence.DeliveryID}, nil
		},
	}
	if err := runWorker(ctx, f, f, fixedClock{now}, time.Millisecond, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("worker termination = %v", err)
	}
	want := []string{"recover", "process original", "due", "recover", "due"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("worker order = %v, want %v", calls, want)
	}
}

func TestWorkerSchedulesOnlyAcknowledgedTransientRejection(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name       string
		outcome    entity.Outcome
		ack        bool
		err        error
		generation int64
		retry      bool
	}{
		{"transient_acknowledged", entity.TransientNotAccepted, true, nil, 1, true},
		{"transient_without_ack", entity.TransientNotAccepted, false, nil, 1, false},
		{"ack_commit_failed", entity.TransientNotAccepted, true, domain.ErrUnavailable, 1, false},
		{"accepted", entity.RelayAccepted, true, nil, 1, false},
		{"indeterminate", entity.Indeterminate, true, nil, 1, false},
		{"last_attempt", entity.TransientNotAccepted, true, nil, 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := grantAt(now)
			d.Binding.Fence.Generation = tc.generation
			evidence := entity.OutcomeEvidence{Binding: d.Binding, GrantID: d.Grant.ID, Outcome: tc.outcome}
			if tc.ack {
				evidence.ContestCommittedAt, evidence.OutcomeRevision = now, 7
			}
			claims, retries := 0, 0
			f := workerFixture{
				recover: func(context.Context, int) ([]entity.Fence, error) { return nil, nil },
				due: func(context.Context, int) ([]uuid.UUID, error) {
					id := d.Binding.Fence.DeliveryID
					return []uuid.UUID{id, id}, nil
				},
				claim: func(_ context.Context, id uuid.UUID) (entity.Fence, entity.AttemptState, error) {
					if id != d.Binding.Fence.DeliveryID {
						t.Fatal("wrong delivery")
					}
					claims++
					return d.Binding.Fence, entity.AttemptState{Decision: d, Outcome: &evidence}, tc.err
				},
				retry: func(_ context.Context, prior entity.ReminderDecision, next time.Time) error {
					retries++
					if claims != 1 || !EqualDecision(d, prior) || next.Sub(now) < 800*time.Millisecond || next.Sub(now) > time.Second {
						t.Fatal("retry did not follow durable claim with bounded backoff")
					}
					return nil
				},
			}
			runPass(t.Context(), f, f, fixedClock{now}, nil)
			if claims != 1 || (retries == 1) != tc.retry {
				t.Fatalf("claims=%d retries=%d", claims, retries)
			}
		})
	}
}

func TestWorkerCancellationJoinsInFlightAttempt(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	now := time.Now()
	fence := grantAt(now).Binding.Fence
	entered, canceled, cleaned := make(chan struct{}), make(chan struct{}), make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	f := workerFixture{
		recover: func(context.Context, int) ([]entity.Fence, error) { return []entity.Fence{fence}, nil },
		process: func(ctx context.Context, _ entity.Fence) (entity.AttemptState, error) {
			close(entered)
			<-ctx.Done()
			close(canceled)
			<-release
			close(cleaned)
			return entity.AttemptState{}, ctx.Err()
		},
	}
	done := make(chan error, 1)
	go func() { done <- RunWorker(ctx, f, f, fixedClock{now}, nil) }()
	await := func(ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(time.Second):
			t.Fatal("worker lifecycle did not advance")
		}
	}
	await(entered)
	cancel()
	await(canceled)
	select {
	case <-done:
		t.Fatal("worker returned before transport cleanup")
	default:
	}
	select {
	case release <- struct{}{}:
	case <-time.After(time.Second):
		t.Fatal("transport cleanup did not accept release")
	}
	await(cleaned)
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not join")
	}
}

func TestWorkerRecoversPendingReportBeforeSchedulingRetry(t *testing.T) {
	now := time.Now()
	d := grantAt(now)
	d.Binding.Fence.Generation = 2
	fence := d.Binding.Fence
	got := []string{}
	f := workerFixture{
		recover: func(context.Context, int) ([]entity.Fence, error) {
			return []entity.Fence{fence}, nil
		},
		process: func(_ context.Context, original entity.Fence) (entity.AttemptState, error) {
			if original != fence {
				t.Fatal("a different fence was used to recover the report")
			}
			got = append(got, "acknowledge")
			return entity.AttemptState{Decision: d, Outcome: &entity.OutcomeEvidence{
				Binding: d.Binding, GrantID: d.Grant.ID, Outcome: entity.TransientNotAccepted,
				OutcomeRevision: 8, ContestCommittedAt: now,
			}}, nil
		},
		retry: func(_ context.Context, decision entity.ReminderDecision, next time.Time) error {
			got = append(got, "schedule")
			if !EqualDecision(decision, d) || next.Sub(now) < 4*time.Second || next.Sub(now) > 5*time.Second {
				t.Fatal("recovered retry used a different binding or exceeded the second cap")
			}
			return nil
		},
		due: func(context.Context, int) ([]uuid.UUID, error) {
			return []uuid.UUID{fence.DeliveryID}, nil
		},
	}
	runPass(t.Context(), f, f, fixedClock{now}, nil)
	if !reflect.DeepEqual(got, []string{"acknowledge", "schedule"}) {
		t.Fatalf("recovery order = %v", got)
	}

	// Even an acknowledged rejection cannot be scheduled at or after start.
	got = nil
	runPass(t.Context(), f, f, fixedClock{d.Binding.StartsAt.Add(-4 * time.Second)}, nil)
	if !reflect.DeepEqual(got, []string{"acknowledge"}) {
		t.Fatalf("retry crossed exclusive start: %v", got)
	}
}

func TestWorkerCanceledBeforeStartDoesNotReadQueue(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f := workerFixture{}
	if err := RunWorker(ctx, f, f, fixedClock{time.Now()}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("startup result = %v", err)
	}
}
