package practice

import (
	"context"
	"errors"
	"time"

	"github.com/IBM/sarama"

	"go-judge-system/services/learning/internal/application/port/inbound"
)

const QuizTopic = "astracode.problem.events"
const SubmissionTopic = submissionTopic

// Verified consumes broker notifications, but applies only original facts
// returned by the corresponding authenticated owner. A claim-local cursor is
// disposable: replay after reassignment is safe through the receipt ledger.
type Verified struct {
	Contest    ReadPage
	Activity   inbound.PracticeActivity
	Projection inbound.PracticeUseCase
	Owners     map[string]ReadPage
	Ready      func()
}

func (v Verified) Setup(s sarama.ConsumerGroupSession) error {
	for topic, partitions := range s.Claims() {
		if len(partitions) == 0 {
			continue
		}
		if v.Owners[topic] == nil || v.Projection == nil {
			return ErrInvalid
		}
		h := Handler{Projection: v.Projection, Activity: v.Activity}
		if _, err := h.scan(s.Context(), topic, v.Owners[topic], 0); err != nil {
			return err
		}
	}
	if v.Contest != nil && len(s.Claims()[SubmissionTopic]) > 0 {
		if err := v.contestActivity(s.Context(), nil, nil); err != nil {
			return err
		}
	}
	if v.Ready != nil {
		v.Ready()
	}
	return nil
}
func (v Verified) Cleanup(sarama.ConsumerGroupSession) error { return nil }
func (v Verified) ConsumeClaim(s sarama.ConsumerGroupSession, c sarama.ConsumerGroupClaim) error {
	topic := c.Topic()
	read := v.Owners[topic]
	if read == nil {
		return ErrInvalid
	}
	var after int64
	h := Handler{Projection: v.Projection, Activity: v.Activity}
	for {
		select {
		case <-s.Context().Done():
			return nil
		case msg, ok := <-c.Messages():
			if !ok {
				return nil
			}
			if msg == nil || msg.Topic != topic || msg.Partition != c.Partition() {
				return ErrInvalid
			}
			f, err := Decode(topic, msg.Key, msg.Value)
			// Problem publishes unrelated review lifecycle events to the same topic.
			if errors.Is(err, ErrUnsupported) && topic == QuizTopic && unrelatedProblem(msg.Key, msg.Value) {
				s.MarkMessage(msg, "")
				continue
			}
			if err != nil {
				return err
			}
			if f.Contest != nil && v.Contest != nil {
				if err := v.contestActivity(s.Context(), &f, msg.Value); err != nil {
					return err
				}
			}
			if f.Success && f.Contest == nil && f.Track.Valid() {
				after, err = h.scan(s.Context(), topic, read, after)
				if err != nil {
					return err
				}
				ctx, cancel := context.WithTimeout(s.Context(), 5*time.Second)
				err = v.Projection.Confirm(ctx, evidence(f, msg.Value))
				cancel()
				if err != nil {
					return err
				}
			}
			if err = s.Context().Err(); err != nil {
				return err
			}
			s.MarkMessage(msg, "")
		}
	}
}
func unrelatedProblem(key, value []byte) bool {
	env, err := object(value, "source", "subject", "type")
	if err != nil {
		return false
	}
	source, _ := text(env, "source")
	subject, _ := text(env, "subject")
	typ, _ := text(env, "type")
	if source != "astracode/problem-service" || subject != string(key) {
		return false
	}
	switch typ {
	case "astracode.problem.content-submitted.v1", "astracode.problem.moderation-decided.v1", "astracode.problem.pre-check-completed.v1", "astracode.problem.review-pending.v1":
		return true
	}
	return false
}
