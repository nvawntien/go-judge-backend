package kafka

import (
	"context"
	"errors"
	"go-judge-system/services/notification/internal/application/usecase/social"
	"time"

	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/application/usecase/moderation"
	"go-judge-system/services/notification/internal/domain/entity"
)

// ModerationConsumer handles one ordered stream of broker records per claim.
type ModerationConsumer struct {
	premium  outbound.PremiumAuthority
	audience outbound.Audience
	follow   bool
	design   bool
	decoder  *base.Decoder
	effects  outbound.EffectUnitOfWork
	clock    outbound.Clock
}

func NewModerationConsumer(decoder *base.Decoder, effects outbound.EffectUnitOfWork, clock outbound.Clock) *ModerationConsumer {
	return &ModerationConsumer{decoder: decoder, effects: effects, clock: clock}
}

func (c *ModerationConsumer) IncludePremium(a outbound.PremiumAuthority) { c.premium = a }
func (c *ModerationConsumer) IncludeDesign()                             { c.design = true }
func (c *ModerationConsumer) IncludeFollow()                             { c.follow = true }
func (c *ModerationConsumer) IncludeDiscussion(a outbound.Audience)      { c.audience = a }

// moderationSession is the part of a Sarama session used by the claim.
type moderationSession interface {
	Context() context.Context
	GenerationID() int32
	MarkOffset(topic string, partition int32, nextOffset int64, metadata string)
}

// ConsumeClaim processes consecutive observed records serially. A failed record
// ends the claim so it can be redelivered without advancing past it.
func (c *ModerationConsumer) ConsumeClaim(session moderationSession, topic string, partition int32, records <-chan base.Record) error {
	return consumeClaim(session, topic, partition, records, c.persist)
}

func consumeClaim(session moderationSession, topic string, partition int32, records <-chan base.Record,
	persist func(context.Context, base.Record) error,
) error {
	ctx := session.Context()
	generation := int64(session.GenerationID())
	frontier := base.NewFrontier(generation, 1)
	defer frontier.Revoke(generation)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case record, ok := <-records:
			if !ok {
				return ctx.Err()
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if record.Topic != topic || record.Partition != partition {
				return errors.New("Notification record does not belong to claim")
			}
			if err := frontier.Observe(generation, record.Offset); err != nil {
				return err
			}
			operation, cancel := context.WithTimeout(ctx, 2*time.Second)
			err := persist(operation, record)
			cancel()
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := frontier.Durable(generation, record.Offset); err != nil {
				return err
			}
			if err := frontier.Acknowledge(generation, func(nextOffset int64) {
				if ctx.Err() == nil {
					session.MarkOffset(topic, partition, nextOffset, "")
				}
			}); err != nil {
				return err
			}
		}
	}
}

func (c *ModerationConsumer) persist(ctx context.Context, record base.Record) error {
	decoded := c.decoder.Decode(record)
	disposition := entity.Disposition{
		Position: record.Position,
		Digest:   decoded.Digest,
		Category: decoded.Category,
		SeenAt:   c.clock.Now().UTC(),
	}
	if decoded.Fact != nil {
		if c.audience != nil && record.Topic == DiscussionTopic && decoded.Fact.Source == social.DiscussionSource {
			plan, err := social.PlanDiscussion(ctx, c.audience, *decoded.Fact, decoded.Data)
			if err != nil {
				return err
			}
			disposition.Category = "completed"
			_, err = c.effects.ApplyFactOnce(ctx, *decoded.Fact, plan, disposition)
			return err
		}
		if c.premium != nil && record.Topic == FollowTopic && (decoded.Fact.Type == social.PremiumType || decoded.Fact.Type == social.EntitlementType) {
			plan, valid, err := social.PlanPremium(ctx, c.premium, *decoded.Fact, decoded.Data)
			if err != nil {
				return err
			}
			if !valid {
				disposition.Category = "routing_mismatch"
				return c.effects.RecordDisposition(ctx, disposition)
			}
			disposition.Category = "completed"
			_, err = c.effects.ApplyFactOnce(ctx, *decoded.Fact, plan, disposition)
			return err
		}
		isGrade := c.design && record.Topic == "astracode.learning.events" && decoded.Fact.Type == social.GradeType
		if isGrade || c.follow && record.Topic == FollowTopic && decoded.Fact.Type == social.FollowType {
			plan := social.Follow
			if isGrade {
				plan = social.DesignGrade
			}
			effect, valid := plan(*decoded.Fact, decoded.Data)
			if !valid {
				disposition.Category = "routing_mismatch"
				return c.effects.RecordDisposition(ctx, disposition)
			}
			disposition.Category = "completed"
			_, err := c.effects.ApplyFactOnce(ctx, *decoded.Fact, []entity.Effect{effect}, disposition)
			return err
		}
		effects, selected := moderation.PlanAuthorOutcome(*decoded.Fact, decoded.Data)
		if selected {
			disposition.Category = "completed"
			_, err := c.effects.ApplyFactOnce(ctx, *decoded.Fact, effects, disposition)
			return err
		}
		disposition.Category = "unselected"
	}
	return c.effects.RecordDisposition(ctx, disposition)
}
