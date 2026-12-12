package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/services/submission/internal/domain"

	"github.com/IBM/sarama"
	"go.uber.org/zap"
)

type fakeApplyJudgeResultUseCase struct {
	err    error
	calls  int
	got    pkgjudge.ResultMessage
	called chan struct{}
}

func (u *fakeApplyJudgeResultUseCase) Execute(_ context.Context, result pkgjudge.ResultMessage) error {
	u.calls++
	u.got = result
	if u.called != nil {
		u.called <- struct{}{}
	}
	return u.err
}

type fakeConsumerGroupSession struct {
	ctx      context.Context
	marked   *sarama.ConsumerMessage
	metadata string
}

func (s *fakeConsumerGroupSession) Claims() map[string][]int32               { return nil }
func (s *fakeConsumerGroupSession) MemberID() string                         { return "member" }
func (s *fakeConsumerGroupSession) GenerationID() int32                      { return 1 }
func (s *fakeConsumerGroupSession) MarkOffset(string, int32, int64, string)  {}
func (s *fakeConsumerGroupSession) Commit()                                  {}
func (s *fakeConsumerGroupSession) ResetOffset(string, int32, int64, string) {}
func (s *fakeConsumerGroupSession) MarkMessage(msg *sarama.ConsumerMessage, metadata string) {
	s.marked = msg
	s.metadata = metadata
}
func (s *fakeConsumerGroupSession) Context() context.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func resultMessage(t *testing.T, payload pkgjudge.ResultMessage) *sarama.ConsumerMessage {
	t.Helper()
	value, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	return &sarama.ConsumerMessage{Topic: "judge.submission.results", Partition: 0, Offset: 10, Value: value}
}

func TestJudgeResultHandlerValidMessageInvokesUseCaseAndMarksProcessed(t *testing.T) {
	uc := &fakeApplyJudgeResultUseCase{}
	session := &fakeConsumerGroupSession{}
	handler := &judgeResultHandler{useCase: uc, maxRetries: 3, logger: zap.NewNop()}

	handler.handleMessage(session, resultMessage(t, pkgjudge.ResultMessage{
		SubmissionID: 77,
		AttemptID:    "attempt-77",
		Status:       "ACCEPTED",
	}))

	if uc.calls != 1 || uc.got.SubmissionID != 77 || uc.got.AttemptID != "attempt-77" {
		t.Fatalf("usecase calls=%d payload=%+v", uc.calls, uc.got)
	}
	if session.marked == nil || session.metadata != "processed" {
		t.Fatalf("mark metadata = %q, want processed", session.metadata)
	}
}

func TestJudgeResultHandlerMalformedMessageIsMarkedDLT(t *testing.T) {
	uc := &fakeApplyJudgeResultUseCase{}
	session := &fakeConsumerGroupSession{}
	handler := &judgeResultHandler{useCase: uc, dltPublisher: judgeResultDLTStub{}, maxRetries: 3, logger: zap.NewNop()}

	handler.handleMessage(session, &sarama.ConsumerMessage{Topic: "judge.submission.results", Offset: 11, Value: []byte("{")})

	if uc.calls != 0 {
		t.Fatalf("usecase calls = %d, want 0", uc.calls)
	}
	if session.marked == nil || session.metadata != "invalid_payload_dlt" {
		t.Fatalf("mark metadata = %q, want invalid_payload_dlt", session.metadata)
	}
}

func TestJudgeResultHandlerNonRetryableErrorIsMarkedDLTWithoutRetry(t *testing.T) {
	uc := &fakeApplyJudgeResultUseCase{err: domain.ErrInvalidJudgeResult}
	session := &fakeConsumerGroupSession{}
	handler := &judgeResultHandler{useCase: uc, dltPublisher: judgeResultDLTStub{}, maxRetries: 3, logger: zap.NewNop()}

	handler.handleMessage(session, resultMessage(t, pkgjudge.ResultMessage{SubmissionID: 77, AttemptID: "attempt-77", Status: "BOGUS"}))

	if uc.calls != 1 {
		t.Fatalf("usecase calls = %d, want 1", uc.calls)
	}
	if session.marked == nil || session.metadata != "non_retryable_dlt" {
		t.Fatalf("mark metadata = %q, want non_retryable_dlt", session.metadata)
	}
}

func TestJudgeResultHandlerRetryableFailureExhaustsRetriesThenMarksDLT(t *testing.T) {
	uc := &fakeApplyJudgeResultUseCase{err: errors.New("database unavailable")}
	session := &fakeConsumerGroupSession{}
	handler := &judgeResultHandler{useCase: uc, dltPublisher: judgeResultDLTStub{}, maxRetries: 1, logger: zap.NewNop()}

	handler.handleMessage(session, resultMessage(t, pkgjudge.ResultMessage{SubmissionID: 77, AttemptID: "attempt-77", Status: "ACCEPTED"}))

	if uc.calls != 1 {
		t.Fatalf("usecase calls = %d, want 1", uc.calls)
	}
	if session.marked == nil || session.metadata != "dlt_forwarded" {
		t.Fatalf("mark metadata = %q, want dlt_forwarded", session.metadata)
	}
}

type judgeResultDLTStub struct{ err error }

func (s judgeResultDLTStub) Publish(context.Context, *sarama.ConsumerMessage, string, int) error {
	return s.err
}

type resultClaim struct{ messages chan *sarama.ConsumerMessage }

func (*resultClaim) Topic() string                              { return "judge.submission.results" }
func (*resultClaim) Partition() int32                           { return 0 }
func (*resultClaim) InitialOffset() int64                       { return 10 }
func (*resultClaim) HighWaterMarkOffset() int64                 { return 12 }
func (c *resultClaim) Messages() <-chan *sarama.ConsumerMessage { return c.messages }

func TestJudgeResultFailedDLTStopsPartitionWithoutAdvancingOffset(t *testing.T) {
	failure := errors.New("DLT unavailable")
	for _, tc := range []struct {
		name             string
		malformed        bool
		useCaseErr       error
		missingPublisher bool
	}{
		{"malformed", true, nil, false},
		{"non-retryable", false, domain.ErrInvalidJudgeResult, false},
		{"retry exhausted", false, errors.New("temporary storage failure"), false},
		{"missing publisher", false, domain.ErrInvalidJudgeResult, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := resultMessage(t, pkgjudge.ResultMessage{SubmissionID: 1, AttemptID: "attempt-one"})
			if tc.malformed {
				first.Value = []byte("{")
			}
			later := resultMessage(t, pkgjudge.ResultMessage{SubmissionID: 2, AttemptID: "attempt-two"})
			later.Offset = first.Offset + 1
			claim := &resultClaim{messages: make(chan *sarama.ConsumerMessage, 2)}
			claim.messages <- first
			claim.messages <- later
			close(claim.messages)
			session := &fakeConsumerGroupSession{}
			uc := &fakeApplyJudgeResultUseCase{err: tc.useCaseErr}
			handler := &judgeResultHandler{useCase: uc, maxRetries: 1, logger: zap.NewNop()}
			if !tc.missingPublisher {
				handler.dltPublisher = judgeResultDLTStub{err: failure}
			}
			err := handler.ConsumeClaim(session, claim)
			if err == nil || (!tc.missingPublisher && !errors.Is(err, failure)) {
				t.Fatalf("ConsumeClaim error = %v", err)
			}
			if session.marked != nil || len(claim.messages) != 1 {
				t.Fatal("failed DLT allowed this or a later offset to advance")
			}
		})
	}
}
