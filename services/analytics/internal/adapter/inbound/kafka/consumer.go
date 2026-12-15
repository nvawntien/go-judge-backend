package kafka

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/IBM/sarama"
	wire "go-judge-system/pkg/activityevent"
	"go-judge-system/services/analytics/internal/application/port/inbound"
	"go-judge-system/services/analytics/internal/domain"
)

const Group = "analytics-kpi-v1"

var topics = []string{"astracode.auth.events", "astracode.submission.events", "astracode.problem.events", "astracode.contest.events", "astracode.learning.events"}

type Consumer struct {
	Service inbound.Analytics
	ready   atomic.Bool
}

func New(s inbound.Analytics) *Consumer { return &Consumer{Service: s} }
func (c *Consumer) Ready() bool         { return c.ready.Load() }
func (c *Consumer) Setup(s sarama.ConsumerGroupSession) error {
	for _, topic := range topics {
		if len(s.Claims()[topic]) == 0 {
			return wire.ErrInvalid
		}
	}
	c.ready.Store(true)
	return nil
}
func (c *Consumer) Cleanup(sarama.ConsumerGroupSession) error { c.ready.Store(false); return nil }
func (c *Consumer) ConsumeClaim(s sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	ctx := s.Context()
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-claim.Messages():
			if !ok {
				return nil
			}
			if err := c.apply(ctx, msg); err != nil {
				return err
			}
			if ctx.Err() != nil {
				return nil
			}
			s.MarkMessage(msg, "")
		}
	}
}
func (c *Consumer) apply(ctx context.Context, m *sarama.ConsumerMessage) error {
	f, err := wire.DecodeActivity(m.Topic, m.Key, m.Value)
	if errors.Is(err, wire.ErrUnsupported) && wire.Unselected(m.Topic, m.Key, m.Value) {
		return nil
	}
	if err != nil {
		return err
	}
	a := domain.Activity{Source: f.Source, EventID: f.EventID, Account: f.UserID, At: f.Time.UTC(), Key: f.Subject, Track: string(f.Track)}
	switch f.EventType {
	case wire.JudgedType:
		a.ReceiptDay(f.SubmittedAt, f.Contest != nil)
	case wire.AnsweredType:
		a.Kind = "quiz"
	case wire.RegisteredContest:
		a.Kind = "registration"
		a.Key += "/" + f.UserID
	case wire.CompletedNode:
		a.Kind = "node"
		a.Key += "/" + f.UserID
	case wire.Entitlement:
		if f.EntitlementChange != "granted" {
			return nil
		}
		a.Kind = "grant"
		a.Key = f.EventID
	case wire.CreatedAccount:
		a.Kind = "signup"
	case wire.VerifiedAccount:
		a.Kind = "verified"
	default:
		return wire.ErrInvalid
	}
	return c.Service.Observe(ctx, a)
}
func (c *Consumer) Run(ctx context.Context, group sarama.ConsumerGroup) error {
	run, stop := context.WithCancel(ctx)
	defer stop()
	finished := make(chan error, 1)
	go func() {
		for run.Err() == nil {
			if err := group.Consume(run, topics, c); err != nil {
				finished <- err
				return
			}
		}
		finished <- nil
	}()
	select {
	case err := <-finished:
		return err
	case <-group.Errors():
		stop()
		return errors.New("activity consumer unavailable")
	case <-ctx.Done():
		return <-finished
	}
}
