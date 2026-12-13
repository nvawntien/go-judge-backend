package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/IBM/sarama"
	"go-judge-system/services/contest/internal/domain"
)

type memoryPersistence struct {
	rejected int
	failure  error
}

func (m *memoryPersistence) FindAdmission(context.Context, string, int64) (*domain.Admission, error) {
	return nil, errors.New("unexpected practice lookup")
}
func (m *memoryPersistence) RejectEvent(context.Context, string, int32, int64, string, string) error {
	m.rejected++
	return m.failure
}
func practiceEvent() map[string]any {
	return map[string]any{"specversion": "1.0", "id": "a0000000-0000-4000-8000-000000000001", "source": "astracode/submission-service", "type": "astracode.submission.judged.v1", "subject": "1", "time": "2026-12-11T00:00:00Z", "datacontenttype": "application/json", "data": map[string]any{"submission_id": 1, "problem_id": 1, "user_id": "b0000000-0000-4000-8000-000000000001", "attempt_id": "c0000000-0000-4000-8000-000000000001", "attempt_revision": "1", "submitted_at": "2026-12-11T00:00:00Z", "completed_at": "2026-12-11T00:00:00Z", "verdict": "accepted", "track": "dsa"}}
}
func TestJudgedContractAndPracticeIsolation(t *testing.T) {
	mutations := map[string]func(map[string]any){
		"valid practice":   func(e map[string]any) { e["future_extension"] = true },
		"unknown source":   func(e map[string]any) { e["source"] = "astracode/other-service" },
		"null correlation": func(e map[string]any) { e["correlationid"] = nil },
		"null contest":     func(e map[string]any) { e["data"].(map[string]any)["contest_id"] = nil },
		"null admission":   func(e map[string]any) { e["data"].(map[string]any)["admitted_at"] = nil },
		"partial admission": func(e map[string]any) {
			e["data"].(map[string]any)["contest_id"] = "a0000000-0000-4000-8000-000000000002"
		},
		"overflow revision": func(e map[string]any) { e["data"].(map[string]any)["attempt_revision"] = "9223372036854775808" },
		"unknown verdict":   func(e map[string]any) { e["data"].(map[string]any)["verdict"] = "pending" },
		"missing time":      func(e map[string]any) { delete(e, "time") },
		"forbidden base64":  func(e map[string]any) { e["data_base64"] = nil },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			e := practiceEvent()
			mutate(e)
			raw, _ := json.Marshal(e)
			store := &memoryPersistence{}
			consumer := NewConsumer(store, nil)
			err := consumer.Handle(context.Background(), &sarama.ConsumerMessage{Topic: JudgedTopic, Partition: 0, Offset: 1, Key: []byte("1"), Value: raw})
			if err != nil {
				t.Fatal(err)
			}
			want := 1
			if name == "valid practice" {
				want = 0
			}
			if store.rejected != want {
				t.Fatalf("quarantine count %d want%d", store.rejected, want)
			}
		})
	}
}

type session struct{ marked int }

func (s *session) Claims() map[string][]int32                  { return nil }
func (s *session) MemberID() string                            { return "fixture" }
func (s *session) GenerationID() int32                         { return 1 }
func (s *session) MarkOffset(string, int32, int64, string)     {}
func (s *session) Commit()                                     {}
func (s *session) ResetOffset(string, int32, int64, string)    {}
func (s *session) MarkMessage(*sarama.ConsumerMessage, string) { s.marked++ }
func (s *session) Context() context.Context                    { return context.Background() }

type claim struct {
	messages <-chan *sarama.ConsumerMessage
}

func (c claim) Topic() string                            { return JudgedTopic }
func (c claim) Partition() int32                         { return 0 }
func (c claim) InitialOffset() int64                     { return 0 }
func (c claim) HighWaterMarkOffset() int64               { return 1 }
func (c claim) Messages() <-chan *sarama.ConsumerMessage { return c.messages }
func TestJudgedOffsetsWaitForDurableDisposition(t *testing.T) {
	for _, fail := range []bool{true, false} {
		store := &memoryPersistence{}
		if fail {
			store.failure = errors.New("storage unavailable")
		}
		consumer := NewConsumer(store, nil)
		messages := make(chan *sarama.ConsumerMessage, 1)
		messages <- &sarama.ConsumerMessage{Topic: JudgedTopic, Value: []byte("invalid"), Partition: 0, Offset: 1}
		close(messages)
		s := &session{}
		err := consumer.ConsumeClaim(s, claim{messages})
		if fail {
			if err == nil || s.marked != 0 {
				t.Fatalf("acknowledged before commit: %d %v", s.marked, err)
			}
		} else if err != nil || s.marked != 1 {
			t.Fatalf("committed disposition not acknowledged: %d %v", s.marked, err)
		}
	}
}
