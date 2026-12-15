package practice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"time"

	"github.com/IBM/sarama"
	"github.com/google/uuid"

	"go-judge-system/pkg/practicehistory"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/inbound"
)

const submissionTopic = "astracode.submission.events"

// HistoryRow mirrors the private owner response. Transport stays owner-bound.
type HistoryRow = practicehistory.Row
type ReadPage = practicehistory.ReadPage

// Handler must only be bound to an authenticated group with exclusive owner
// write ACLs. Topic/source matching does not authenticate a broker.
type Handler struct {
	Activity          inbound.PracticeActivity
	Projection        inbound.PracticeUseCase
	SubmissionHistory ReadPage
}

var _ sarama.ConsumerGroupHandler = (*Handler)(nil)

// Setup runs after group assignment. Replay from zero on restart. Cancellation
// or a failed page leaves all offsets untouched. No mutable verdict lookups.
func (h *Handler) Setup(s sarama.ConsumerGroupSession) error {
	if h.SubmissionHistory == nil || h.Projection == nil {
		return ErrInvalid
	}
	// Only the session assigned partition zero needs to scan owner history.
	for _, partition := range s.Claims()[submissionTopic] {
		if partition == 0 {
			_, err := h.recover(s.Context(), 0)
			return err
		}
	}
	return nil
}
func (h *Handler) Cleanup(sarama.ConsumerGroupSession) error { return nil }
func (h *Handler) ConsumeClaim(s sarama.ConsumerGroupSession, c sarama.ConsumerGroupClaim) error {
	for {
		select {
		case <-s.Context().Done():
			return s.Context().Err()
		case msg, ok := <-c.Messages():
			if !ok {
				return nil
			}
			if msg.Topic != c.Topic() || msg.Partition != c.Partition() {
				return ErrInvalid
			}
			if err := h.apply(s.Context(), msg.Topic, msg.Key, msg.Value, nil); err != nil {
				return err
			}
			if err := s.Context().Err(); err != nil {
				return err
			}
			s.MarkMessage(msg, "")
		}
	}
}
func (h *Handler) recover(ctx context.Context, after int64) (int64, error) {
	return h.scan(ctx, submissionTopic, h.SubmissionHistory, after)
}
func (h *Handler) scan(ctx context.Context, topic string, read ReadPage, after int64) (int64, error) {
	for {
		if err := ctx.Err(); err != nil {
			return after, err
		}
		pageCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		page, err := read(pageCtx, after, 100)
		cancel()
		if err != nil {
			return after, err
		}
		if len(page) > 100 {
			return after, ErrInvalid
		}
		if len(page) == 0 {
			return after, nil
		}
		for _, row := range page {
			if row.Position <= 0 || row.Position != after+1 {
				return after, ErrInvalid
			}
			if err = h.apply(ctx, topic, []byte(row.Key), row.Value, &row); err != nil {
				return after, err
			}
			after = row.Position
		}
	}
}
func (h *Handler) apply(ctx context.Context, topic string, key, value []byte, row *HistoryRow) error {
	f, err := Decode(topic, key, value)
	if err != nil {
		return err
	}
	for _, id := range []string{f.EventID, f.UserID, f.AttemptID} {
		if id == uuid.Nil.String() {
			return ErrInvalid
		}
	}
	digest := sha256.Sum256(value)
	qualified := f.Success && f.Contest == nil && f.Track.Valid()

	if row != nil && (!qualified || f.EventID != row.EventID || f.AttemptID != row.AttemptID || !bytes.Equal(row.Digest, digest[:])) {
		return ErrInvalid
	}
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ev := evidence(f, value)
	if err := h.Projection.Consume(bounded, ev); err != nil {
		return err
	}
	// Only verified owner history can award. The cursor advances after both
	// idempotent writes, including when practice already has a receipt on retry.
	if row != nil && h.Activity != nil {
		at := f.Time
		if topic == SubmissionTopic {
			at = f.CompletedAt
		}
		return h.Activity.RecordSuccess(bounded, ev, f.Track, at)
	}
	return nil
}
func evidence(f Fact, value []byte) dto.Evidence {
	return dto.Evidence{Source: f.Source, EventID: f.EventID, AttemptID: f.AttemptID, UserID: f.UserID, Item: f.Item, Digest: sha256.Sum256(value), Qualified: f.Success && f.Contest == nil && f.Track.Valid()}
}
