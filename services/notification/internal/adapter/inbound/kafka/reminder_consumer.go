package kafka

import (
	"context"

	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

const (
	ReminderTopic   = "astracode.contest.events"
	ReminderGroupID = "notification-reminder-v1"
)

type ReminderConsumer struct {
	decoder     *base.Decoder
	clock       outbound.Clock
	disposition func(context.Context, entity.Disposition) error
	commit      func(context.Context, reminder.LogicalReminder, entity.Disposition) error
}

func NewReminderConsumer(decoder *base.Decoder, clock outbound.Clock, disposition func(context.Context, entity.Disposition) error,
	commit func(context.Context, reminder.LogicalReminder, entity.Disposition) error,
) *ReminderConsumer {
	return &ReminderConsumer{decoder: decoder, clock: clock, disposition: disposition, commit: commit}
}

func (c *ReminderConsumer) ConsumeClaim(session moderationSession, topic string, partition int32, records <-chan base.Record) error {
	if topic != ReminderTopic {
		return domain.ErrConflict
	}
	return consumeClaim(session, topic, partition, records, c.persist)
}

func (c *ReminderConsumer) persist(ctx context.Context, record base.Record) error {
	decoded := c.decoder.Decode(record)
	disposition := entity.Disposition{
		Position: record.Position,
		Digest:   decoded.Digest,
		Category: decoded.Category,
		SeenAt:   c.clock.Now().UTC(),
	}
	if decoded.Fact == nil {
		return c.disposition(ctx, disposition)
	}
	if decoded.Fact.Type != "astracode.contest.starting-soon.v1" {
		disposition.Category = "unselected"
		return c.disposition(ctx, disposition)
	}
	projected, err := ProjectContestReminder(decoded)
	if err != nil {
		return err
	}
	disposition.Category = "completed"
	return c.commit(ctx, projected, disposition)
}
