package judge

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"go-judge-system/pkg/config"
	pkgjudge "go-judge-system/pkg/judge"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
)

type priorityClassifierFunc func(context.Context, pkgjudge.JobMessage) (bool, error)

func (f priorityClassifierFunc) IsContestJob(ctx context.Context, j pkgjudge.JobMessage) (bool, error) {
	return f(ctx, j)
}

func TestPriorityPublisherRoutesOnceWithExistingEncoding(t *testing.T) {
	job := pkgjudge.JobMessage{SubmissionID: 77, ProblemID: 42, UserID: "user", AttemptID: "original-attempt", Language: "GO", SourceCode: "package main", EnqueuedAt: time.Now().UTC()}
	var baseline []byte
	old := NewOutboxJudgePublisher(&mockOutboxRepository{createFn: func(_ context.Context, m *entity.OutboxMessage) error {
		baseline = append([]byte(nil), m.Payload...)
		return nil
	}}, config.KafkaConfig{})
	if err := old.Publish(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	for _, contest := range []bool{false, true} {
		calls := 0
		classifier := priorityClassifierFunc(func(ctx context.Context, got pkgjudge.JobMessage) (bool, error) {
			if got != job {
				t.Fatal("classification changed job")
			}
			return contest, nil
		})
		publisher, err := NewPriorityOutboxJudgePublisher(&mockOutboxRepository{createFn: func(_ context.Context, m *entity.OutboxMessage) error {
			calls++
			want := "judge.submission.jobs"
			if contest {
				want += ".contest"
			}
			if m.Topic != want || m.AggregateID != job.SubmissionID || !bytes.Equal(m.Payload, baseline) {
				t.Fatal("routing changed existing encoding or identity")
			}
			return nil
		}}, classifier, "", "judge.submission.jobs.contest")
		if err != nil {
			t.Fatal(err)
		}
		if err = publisher.Publish(context.Background(), job); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatal("must publish exactly once")
		}
	}
}

func TestPriorityPublisherUnavailableNeverFallsBack(t *testing.T) {
	failure := errors.New("classification unavailable")
	for _, mode := range []string{"disabled", "classifier_failure", "cancelled", "write_failure"} {
		t.Run(mode, func(t *testing.T) {
			writes, classifications := 0, 0
			classifier := priorityClassifierFunc(func(context.Context, pkgjudge.JobMessage) (bool, error) {
				classifications++
				if mode == "classifier_failure" {
					return false, failure
				}
				return true, nil
			})
			topic := "judge.submission.jobs.contest"
			if mode == "disabled" {
				topic = ""
			}
			publisher, err := NewPriorityOutboxJudgePublisher(&mockOutboxRepository{createFn: func(context.Context, *entity.OutboxMessage) error { writes++; return failure }}, classifier, "", topic)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "cancelled" {
				cancel()
			}
			err = publisher.Publish(ctx, pkgjudge.JobMessage{AttemptID: "original"})
			want := failure
			if mode == "disabled" {
				want = op.ErrUnavailable
			}
			if mode == "cancelled" {
				want = context.Canceled
			}
			if !errors.Is(err, want) {
				t.Fatalf("got %v want %v", err, want)
			}
			wantWrites := 0
			if mode == "write_failure" {
				wantWrites = 1
			}
			if writes != wantWrites {
				t.Fatal("unexpected fallback or double publication")
			}
			if mode == "cancelled" && classifications != 0 {
				t.Fatal("cancelled classification reached IO")
			}
		})
	}
}

func TestPriorityPublisherRejectsInvalidConfiguration(t *testing.T) {
	classifier := priorityClassifierFunc(func(context.Context, pkgjudge.JobMessage) (bool, error) { return false, nil })
	for _, topics := range [][2]string{{"same", "same"}, {" normal", "contest"}, {"normal", "bad/topic"}, {"normal", ".."}} {
		if _, err := NewPriorityOutboxJudgePublisher(&mockOutboxRepository{}, classifier, topics[0], topics[1]); err == nil {
			t.Fatal("invalid topics accepted")
		}
	}
	if _, err := NewPriorityOutboxJudgePublisher(nil, classifier, "", ""); err == nil {
		t.Fatal("missing repo accepted")
	}
	if _, err := NewPriorityOutboxJudgePublisher(&mockOutboxRepository{}, nil, "", ""); err == nil {
		t.Fatal("missing classifier accepted")
	}
}
