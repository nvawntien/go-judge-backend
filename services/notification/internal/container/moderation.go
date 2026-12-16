package container

import (
	"context"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"io/fs"
	"time"

	"github.com/IBM/sarama"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/domain"
)

// EnableModeration transfers group ownership to the existing application lifecycle.
// No Email, Directory, Digest or Reminder dependency is constructed here.
func (a *App) EnableModeration(ctx, startupContext context.Context, pool *pgxpool.Pool, assets fs.FS, group sarama.ConsumerGroup) error {
	return a.EnableInboxEvents(ctx, startupContext, pool, assets, group, false)
}
func (a *App) EnableInboxEvents(ctx, startupContext context.Context, pool *pgxpool.Pool, assets fs.FS, group sarama.ConsumerGroup, follow bool) error {
	return a.EnableCommunityEvents(ctx, startupContext, pool, assets, group, follow, false, nil, nil)
}
func (a *App) EnableCommunityEvents(ctx, startupContext context.Context, pool *pgxpool.Pool, assets fs.FS, group sarama.ConsumerGroup, follow, community bool, audience outbound.Audience, premium outbound.PremiumAuthority) error {
	if a == nil || !a.Config.Inbox || !a.Config.Realtime || a.workerDone != nil || pool == nil || assets == nil || group == nil {
		if group != nil {
			go func() { _ = group.Close() }()
		}
		return domain.ErrUnavailable
	}
	startup, stop := context.WithTimeout(startupContext, 5*time.Second)
	defer stop()
	if startup.Err() != nil || ctx.Err() != nil {
		go func() { _ = group.Close() }()
		return domain.ErrUnavailable
	}
	decode := base.NewDecoder
	store := postgres.NewModerationStore(pool)
	if community {
		store = postgres.NewCommunityStore(pool)
		if a.syntheticMail {
			store = postgres.NewPremiumMailCommunityStore(pool)
		}
	}
	if audience != nil {
		if !community || !follow {
			go func() { _ = group.Close() }()
			return domain.ErrUnavailable
		}
		decode = base.NewCommunityDecoder
	}
	if a.design {
		decode = base.NewDesignDecoder
	}
	decoder, err := decode(assets)
	if err != nil {
		go func() { _ = group.Close() }()
		return domain.ErrUnavailable
	}
	// Decoder preparation consumes the same startup budget. Do not transfer
	// ownership or launch a worker after either context has expired meanwhile.
	if startup.Err() != nil || ctx.Err() != nil {
		go func() { _ = group.Close() }()
		return domain.ErrUnavailable
	}
	consumer := kafka.NewModerationConsumer(decoder, store, wallClock{})
	if a.design {
		consumer.IncludeDesign()
	}
	if audience != nil {
		consumer.IncludeDiscussion(audience)
		if premium != nil {
			consumer.IncludePremium(premium)
		}
	}
	if follow {
		consumer.IncludeFollow()
	}
	run, cancel := context.WithCancel(ctx)
	previousStop := a.stop
	a.stop = func() {
		cancel()
		if previousStop != nil {
			previousStop()
		}
	}
	ready, done, failures := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	a.workerDone = done
	a.WorkerErrors = failures
	go func() {
		defer close(done)
		err := kafka.RunModerationGroup(run, startupGroup{group, a.serving}, consumer, ready)
		if err != nil && run.Err() == nil {
			failures <- err
		}
	}()
	select {
	case <-ready:
		// Setup and cancellation/termination may become observable together;
		// select does not give failed startup priority over the ready signal.
		select {
		case <-done:
			cancel()
			return domain.ErrUnavailable
		default:
		}
		if startup.Err() != nil || run.Err() != nil {
			cancel()
			return domain.ErrUnavailable
		}
		a.Config.Moderation = true
		return nil
	case <-done:
		cancel()
		return domain.ErrUnavailable
	case <-startup.Done():
		cancel()
		return domain.ErrUnavailable
	}
}
