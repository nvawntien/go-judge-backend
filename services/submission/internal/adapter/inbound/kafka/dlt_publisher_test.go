package kafka

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"

	"github.com/IBM/sarama"
	"go.uber.org/zap"
)

type resultDLTProducer struct {
	sarama.SyncProducer
	send func(*sarama.ProducerMessage) error
}

func (p resultDLTProducer) SendMessage(m *sarama.ProducerMessage) (int32, int64, error) {
	return 0, 0, p.send(m)
}

func TestResultDLTRetention(t *testing.T) {
	for _, tc := range []struct {
		name    string
		raw     []byte
		encoded bool
	}{
		{"non_json", []byte("invalid-result"), true},
		{"invalid_utf8", []byte{'"', 0xff, '"'}, true},
		{"empty", nil, true},
		{"json", []byte(`{"submission_id":1}`), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := &sarama.ConsumerMessage{Topic: "judge.submission.results", Partition: 5, Offset: 7, Key: []byte("key"), Value: tc.raw}
			p := DLTPublisher{topic: "judge.submission.jobs.dlt", logger: zap.NewNop()}
			sent := 0
			p.producer = resultDLTProducer{send: func(msg *sarama.ProducerMessage) error {
				sent++
				key, err := msg.Key.Encode()
				if err != nil || !bytes.Equal(key, src.Key) || msg.Topic != p.topic {
					t.Fatal("wrong destination or key")
				}
				b, err := msg.Value.Encode()
				if err != nil {
					t.Fatal(err)
				}
				var record DLTMessage
				if err = json.Unmarshal(b, &record); err != nil {
					t.Fatal(err)
				}
				if record.OriginalTopic != src.Topic || record.OriginalPartition != 5 || record.OriginalOffset != 7 || record.OriginalKey != "key" || record.ErrorMessage != "failed" || record.RetryCount != 2 {
					t.Fatal("lost origin or failure details")
				}
				if tc.encoded {
					var encoded string
					if json.Unmarshal(record.OriginalValue, &encoded) != nil || encoded != base64.StdEncoding.EncodeToString(tc.raw) || !bytes.Contains(b, []byte(`"original_value_encoding":"base64"`)) {
						t.Fatal("payload not preserved")
					}
				} else if !bytes.Equal(record.OriginalValue, src.Value) || bytes.Contains(b, []byte("original_value_encoding")) {
					t.Fatal("JSON representation changed")
				}
				return nil
			}}
			if err := p.Publish(context.Background(), src, "failed", 2); err != nil || sent != 1 {
				t.Fatalf("sent %d: %v", sent, err)
			}
		})
	}
}

func TestMalformedResultRedeliveryAfterDLTFailure(t *testing.T) {
	session := &fakeConsumerGroupSession{ctx: context.Background()}
	msg := &sarama.ConsumerMessage{Topic: "judge.submission.results", Value: []byte("invalid-result")}
	failure := errors.New("broker rejected")
	calls := 0
	producer := resultDLTProducer{send: func(*sarama.ProducerMessage) error {
		if session.marked != nil {
			t.Fatal("acknowledged before send")
		}
		calls++
		if calls == 1 {
			return failure
		}
		return nil
	}}
	p := &DLTPublisher{producer: producer, topic: "judge.submission.jobs.dlt", logger: zap.NewNop()}
	h := judgeResultHandler{logger: zap.NewNop(), dltPublisher: p}
	if err := h.handleMessage(session, msg); !errors.Is(err, failure) || session.marked != nil {
		t.Fatal("failed write must hold offset", err)
	}
	if err := h.handleMessage(session, msg); err != nil || session.marked != msg || session.metadata != "invalid_payload_dlt" || calls != 2 {
		t.Fatal("redelivery failed", err)
	}
}
