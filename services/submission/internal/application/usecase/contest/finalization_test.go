package contest

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
)

type finalizationReaderFunc func(context.Context, op.FinalizationRequest) (op.FinalizationSnapshot, error)

func (f finalizationReaderFunc) FinalizationSnapshot(ctx context.Context, r op.FinalizationRequest) (op.FinalizationSnapshot, error) {
	return f(ctx, r)
}

func finalizationInput() (string, string, []op.Admission) {
	request := "10000000-0000-4000-8000-000000000001"
	contest := "20000000-0000-4000-8000-000000000001"
	a := op.Admission{Binding: op.Binding{OperationID: "30000000-0000-4000-8000-000000000001", ContestID: contest, UserID: "40000000-0000-4000-8000-000000000001", ProblemID: 42, SubmissionID: 101}, RegistrationID: "50000000-0000-4000-8000-000000000001", ScheduleRevision: 7, AdmittedAt: time.Date(2026, 12, 11, 10, 0, 0, 123456789, time.FixedZone("local", 7*3600))}
	b := a
	b.OperationID = "30000000-0000-4000-8000-000000000002"
	b.SubmissionID++
	return request, contest, []op.Admission{b, a}
}
func finalizationPending(r op.FinalizationRequest) op.FinalizationSnapshot {
	return op.FinalizationSnapshot{RequestID: r.RequestID, ContestID: r.ContestID}
}

func TestFinalizationApplicationDoesNotTrustMutatedAdapterManifest(t *testing.T) {
	request, contest, input := finalizationInput()
	reader := finalizationReaderFunc(func(_ context.Context, r op.FinalizationRequest) (op.FinalizationSnapshot, error) {
		r.Admissions[0].ScheduleRevision++
		completed := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
		result := op.FinalizationSnapshot{RequestID: r.RequestID, ContestID: r.ContestID, SnapshotID: "90000000-0000-4000-8000-000000000001", Cutoff: completed, Complete: true}
		for _, a := range r.Admissions {
			admission := a
			result.Operations = append(result.Operations, op.FinalizedOperation{Snapshot: op.Snapshot{
				Binding: a.Binding, State: op.Committed, Admission: &admission, ReceivedAt: a.AdmittedAt,
				AttemptID: "80000000-0000-4000-8000-000000000001", AttemptRevision: 1,
				Status: entity.StatusAccepted, Verdict: entity.StatusAccepted, CompletedAt: &completed,
			}})
		}
		if result.Validate(r) != nil {
			t.Fatal("regression fixture must be valid against the mutated adapter request")
		}
		return result, nil
	})
	result, err := NewFinalizationSnapshots(reader).FinalizationSnapshot(context.Background(), request, contest, input)
	requireFinalizationFailure(t, result, err, op.ErrUnavailable)
}
func requireFinalizationFailure(t *testing.T, result op.FinalizationSnapshot, err, want error) {
	t.Helper()
	if err != want || !reflect.DeepEqual(result, op.FinalizationSnapshot{}) {
		t.Fatalf("got result=%+v error=%v; want zero result and %v", result, err, want)
	}
}

func TestFinalizationApplicationCanonicalManifestAndBudget(t *testing.T) {
	for _, shortParent := range []bool{false, true} {
		t.Run(fmt.Sprint(shortParent), func(t *testing.T) {
			request, contest, input := finalizationInput()
			original := append([]op.Admission(nil), input...)
			ctx := context.Background()
			cancel := func() {}
			if shortParent {
				ctx, cancel = context.WithTimeout(ctx, 500*time.Millisecond)
			}
			defer cancel()
			started := time.Now()
			calls := 0
			reader := finalizationReaderFunc(func(c context.Context, r op.FinalizationRequest) (op.FinalizationSnapshot, error) {
				calls++
				deadline, ok := c.Deadline()
				if !ok || deadline.After(started.Add(2*time.Second+50*time.Millisecond)) || (!shortParent && deadline.Before(started.Add(1900*time.Millisecond))) {
					t.Fatal("missing two-second budget")
				}
				if shortParent {
					parent, _ := ctx.Deadline()
					if !deadline.Equal(parent) {
						t.Fatal("parent deadline extended")
					}
				}
				if r.RequestID != request || r.ContestID != contest || r.Admissions[0].SubmissionID != 101 || r.Admissions[0].AdmittedAt.Location() != time.UTC || r.Admissions[0].AdmittedAt.Nanosecond() != 123456789 {
					t.Fatal("repository received noncanonical request")
				}
				// The reader receives its own canonical slice.
				r.Admissions[0].ScheduleRevision++
				return finalizationPending(r), nil
			})
			result, err := NewFinalizationSnapshots(reader).FinalizationSnapshot(ctx, request, contest, input)
			if err != nil || result.Complete || result.RequestID != request || calls != 1 || !reflect.DeepEqual(input, original) {
				t.Fatalf("canonical pending response: %+v %v calls=%d", result, err, calls)
			}
		})
	}
}

func TestFinalizationApplicationCancellationBeforeAndAfterIgnoringReader(t *testing.T) {
	request, contest, input := finalizationInput()
	for _, mode := range []string{"before", "after_success", "after_error", "parent_deadline"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			want := error(context.Canceled)
			if mode == "parent_deadline" {
				var deadlineCancel context.CancelFunc
				ctx, deadlineCancel = context.WithTimeout(context.Background(), 10*time.Millisecond)
				defer deadlineCancel()
				want = context.DeadlineExceeded
			}
			if mode == "before" {
				cancel()
			}
			calls := 0
			reader := finalizationReaderFunc(func(c context.Context, r op.FinalizationRequest) (op.FinalizationSnapshot, error) {
				calls++
				if mode == "parent_deadline" {
					<-c.Done()
				} else {
					cancel()
				}
				// Deliberately return a valid successful reply despite cancellation.
				if mode == "after_error" {
					return finalizationPending(r), errors.New("private reader diagnostics")
				}
				return finalizationPending(r), nil
			})
			result, err := NewFinalizationSnapshots(reader).FinalizationSnapshot(ctx, request, contest, input)
			requireFinalizationFailure(t, result, err, want)
			if (mode == "before" && calls != 0) || (mode != "before" && calls != 1) {
				t.Fatalf("reader calls=%d", calls)
			}
		})
	}
}

func TestFinalizationApplicationSanitizesReaderErrors(t *testing.T) {
	request, contest, input := finalizationInput()
	for _, known := range []error{op.ErrInvalid, op.ErrConflict, op.ErrAborted, op.ErrUnauthorized, op.ErrUnavailable, errors.New("private SQL source diagnostic"), context.Canceled, context.DeadlineExceeded} {
		t.Run(known.Error(), func(t *testing.T) {
			reader := finalizationReaderFunc(func(_ context.Context, r op.FinalizationRequest) (op.FinalizationSnapshot, error) {
				return finalizationPending(r), fmt.Errorf("private details: %w", known)
			})
			want := op.ErrUnavailable
			for _, allowed := range []error{op.ErrInvalid, op.ErrConflict, op.ErrAborted, op.ErrUnauthorized} {
				if known == allowed {
					want = allowed
				}
			}
			result, err := NewFinalizationSnapshots(reader).FinalizationSnapshot(context.Background(), request, contest, input)
			requireFinalizationFailure(t, result, err, want)
		})
	}
}

func TestFinalizationApplicationRejectsInvalidInputBeforeReader(t *testing.T) {
	for _, mode := range []string{"request", "contest", "admission", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			request, contest, input := finalizationInput()
			switch mode {
			case "request":
				request = "bad"
			case "contest":
				contest = "bad"
			case "admission":
				input[0].RegistrationID = "bad"
			case "duplicate":
				input[0] = input[1]
			}
			reader := finalizationReaderFunc(func(context.Context, op.FinalizationRequest) (op.FinalizationSnapshot, error) {
				t.Fatal("invalid input reached repository")
				return op.FinalizationSnapshot{}, nil
			})
			result, err := NewFinalizationSnapshots(reader).FinalizationSnapshot(context.Background(), request, contest, input)
			requireFinalizationFailure(t, result, err, op.ErrInvalid)
		})
	}
}

func TestFinalizationApplicationRejectsRequestDriftAndCorruptReplies(t *testing.T) {
	for _, mode := range []string{"request", "contest", "snapshot_on_pending", "cutoff_on_pending", "rows_on_pending", "incomplete_complete", "admission_drift"} {
		t.Run(mode, func(t *testing.T) {
			request, contest, input := finalizationInput()
			reader := finalizationReaderFunc(func(_ context.Context, r op.FinalizationRequest) (op.FinalizationSnapshot, error) {
				s := finalizationPending(r)
				switch mode {
				case "request":
					s.RequestID = "abcdefab-0000-4000-8000-000000000001"
				case "contest":
					s.ContestID = "abcdefab-0000-4000-8000-000000000001"
				case "snapshot_on_pending":
					s.SnapshotID = request
				case "cutoff_on_pending":
					s.Cutoff = time.Now().UTC()
				case "rows_on_pending":
					s.Operations = []op.FinalizedOperation{{}}
				case "incomplete_complete":
					s.Complete = true
				case "admission_drift":
					s.Complete = true
					s.SnapshotID = request
					s.Cutoff = time.Now().UTC()
					for _, a := range r.Admissions {
						s.Operations = append(s.Operations, op.FinalizedOperation{Snapshot: op.Snapshot{Binding: a.Binding, State: op.Aborted}, FenceID: a.OperationID})
					}
					s.Operations[0].SubmissionID++
				}
				return s, nil
			})
			result, err := NewFinalizationSnapshots(reader).FinalizationSnapshot(context.Background(), request, contest, input)
			requireFinalizationFailure(t, result, err, op.ErrUnavailable)
		})
	}
}

func TestFinalizationApplicationCompleteEmptyAndFencedResults(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprint(empty), func(t *testing.T) {
			request, contest, input := finalizationInput()
			if empty {
				input = nil
			}
			var expected op.FinalizationSnapshot
			reader := finalizationReaderFunc(func(_ context.Context, r op.FinalizationRequest) (op.FinalizationSnapshot, error) {
				expected = op.FinalizationSnapshot{RequestID: r.RequestID, ContestID: r.ContestID, SnapshotID: request, Cutoff: time.Date(2026, 12, 11, 10, 0, 0, 123456789, time.UTC), Complete: true}
				for _, a := range r.Admissions {
					expected.Operations = append(expected.Operations, op.FinalizedOperation{Snapshot: op.Snapshot{Binding: a.Binding, State: op.Aborted}, FenceID: a.OperationID})
				}
				return expected, nil
			})
			result, err := NewFinalizationSnapshots(reader).FinalizationSnapshot(context.Background(), request, contest, input)
			if err != nil || !reflect.DeepEqual(result, expected) {
				t.Fatalf("complete result changed: %+v %v", result, err)
			}
		})
	}
}

func TestFinalizationApplicationNilRepositoryAndReceiver(t *testing.T) {
	request, contest, input := finalizationInput()
	for _, service := range []*FinalizationSnapshots{nil, NewFinalizationSnapshots(nil), {}} {
		result, err := service.FinalizationSnapshot(context.Background(), request, contest, input)
		requireFinalizationFailure(t, result, err, op.ErrUnavailable)
	}
}
