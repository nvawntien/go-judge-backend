package result

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	judge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/outbox"
	"go-judge-system/services/submission/internal/domain"
	"go-judge-system/services/submission/internal/domain/entity"
)

type judgedPublisherFunc func(context.Context, int64, string) error

func (f judgedPublisherFunc) PublishJudged(ctx context.Context, id int64, attempt string) error {
	return f(ctx, id, attempt)
}

type judgedTxFunc func(context.Context, func(context.Context) error) error

func (f judgedTxFunc) ExecuteInTx(ctx context.Context, work func(context.Context) error) error {
	return f(ctx, work)
}

type judgedTxMarker struct{}

func TestApplyJudgeResultPublicationFailureRollsBackBeforeSSE(t *testing.T) {
	for _, cancelPublication := range []bool{false, true} {
		t.Run(map[bool]string{false: "publication error", true: "cancel after publication"}[cancelPublication], func(t *testing.T) {
			submissions := &fakeSubmissionRepo{submission: matchingSubmission()}
			results := &fakeSubmissionResultRepo{}
			attempts := &fakeAttemptRepo{}
			hub := &fakeSubmissionEventHub{}
			original := *submissions.submission
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			tx := judgedTxFunc(func(ctx context.Context, work func(context.Context) error) error {
				// A transactional fake restores the entire write set when work fails.
				priorResults, priorAttempts := *results, *attempts
				err := work(context.WithValue(ctx, judgedTxMarker{}, true))
				if err != nil {
					copy := original
					submissions.submission = &copy
					submissions.updates = nil
					*results = priorResults
					*attempts = priorAttempts
				}
				return err
			})
			publication := judgedPublisherFunc(func(txCtx context.Context, id int64, attempt string) error {
				calls++
				if txCtx.Value(judgedTxMarker{}) != true || id != original.ID || attempt != original.CurrentAttemptID || submissions.submission.Status != entity.StatusAccepted || results.calls != 1 || attempts.calls != 1 || attempts.status != entity.StatusAccepted {
					t.Fatal("publication did not follow all writes in owning transaction")
				}
				if cancelPublication {
					cancel()
					return nil
				}
				return outbox.ErrStorage
			})
			uc := NewApplyJudgeResultUseCaseWithJudgedPublisher(submissions, results, tx, hub, nil, nil, publication, attempts)
			err := uc.Execute(ctx, judge.ResultMessage{SubmissionID: original.ID, AttemptID: original.CurrentAttemptID, Status: string(entity.StatusAccepted), TestCases: []judge.TestCaseResultItem{{Index: 1, Status: "ACCEPTED"}}})
			want := error(outbox.ErrStorage)
			if cancelPublication {
				want = context.Canceled
			}
			if !errors.Is(err, want) || calls != 1 || submissions.submission.Status != original.Status || results.calls != 0 || attempts.calls != 0 || len(hub.events) != 0 {
				t.Fatalf("publication failure left effects or SSE: %v", err)
			}
		})
	}
}

func TestApplyJudgeResultPublicationSkipsDuplicateStaleAndPublishesRejudge(t *testing.T) {
	submissions := &fakeSubmissionRepo{submission: matchingSubmission()}
	results := &fakeSubmissionResultRepo{}
	attempts := &fakeAttemptRepo{}
	hub := &fakeSubmissionEventHub{}
	calls := []string{}
	publisher := judgedPublisherFunc(func(_ context.Context, _ int64, attempt string) error { calls = append(calls, attempt); return nil })
	uc := NewApplyJudgeResultUseCaseWithJudgedPublisher(submissions, results, &fakeTxManager{}, hub, nil, nil, publisher, attempts)
	msg := judge.ResultMessage{SubmissionID: submissions.submission.ID, AttemptID: submissions.submission.CurrentAttemptID, Status: "WRONG_ANSWER"}
	if err := uc.Execute(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if err := uc.Execute(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	msg.Status = "ACCEPTED" // Conflicting terminal duplicate also stays inert.
	if err := uc.Execute(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	next := uuid.NewString()
	submissions.submission.CurrentAttemptID = next
	submissions.submission.ResetForRejudge()
	if err := uc.Execute(context.Background(), msg); err != nil {
		t.Fatal(err)
	} // Old attempt.
	if len(calls) != 1 || len(hub.events) != 1 || submissions.submission.Status != entity.StatusPending {
		t.Fatal("duplicate/stale result produced effects")
	}
	msg.AttemptID = next
	if err := uc.Execute(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[1] != next || len(hub.events) != 2 || attempts.calls != 2 {
		t.Fatal("new current attempt did not publish")
	}
}

func TestApplyJudgeResultExplicitNilPublisherFailsBeforeWrites(t *testing.T) {
	submissions := &fakeSubmissionRepo{submission: matchingSubmission()}
	results, attempts, hub, tx := &fakeSubmissionResultRepo{}, &fakeAttemptRepo{}, &fakeSubmissionEventHub{}, &fakeTxManager{}
	original := *submissions.submission
	uc := NewApplyJudgeResultUseCaseWithJudgedPublisher(submissions, results, tx, hub, nil, nil, nil, attempts)
	err := uc.Execute(context.Background(), judge.ResultMessage{SubmissionID: original.ID, AttemptID: original.CurrentAttemptID, Status: "ACCEPTED"})
	if err != domain.ErrInternalServer || tx.called || len(submissions.updates) != 0 || submissions.submission.Status != original.Status || results.calls != 0 || attempts.calls != 0 || len(hub.events) != 0 {
		t.Fatalf("nil explicitly required publisher silently accepted verdict: %v", err)
	}
	// Legacy construction still intentionally permits no domain publication.
	legacy := NewApplyJudgeResultUseCase(submissions, results, tx, hub, nil, attempts)
	if err := legacy.Execute(context.Background(), judge.ResultMessage{SubmissionID: original.ID, AttemptID: original.CurrentAttemptID, Status: "ACCEPTED"}); err != nil || !tx.called || len(hub.events) != 1 {
		t.Fatalf("legacy constructor changed behavior: %v", err)
	}
}
