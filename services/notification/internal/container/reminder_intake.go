package container

import (
	"context"
	"io/fs"
	"time"

	"github.com/IBM/sarama"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/pkg/config"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// EnableReminderIntake records obligations; it never executes either channel.
func (a *App) EnableReminderIntake(ctx context.Context, pool *pgxpool.Pool, assets fs.FS, profile config.KafkaConfig) error {
	return a.enableReminderIntake(ctx, pool, assets, func(startup context.Context) (sarama.ConsumerGroup, error) {
		return kafka.OpenReminderGroup(startup, profile)
	})
}

func (a *App) enableReminderIntake(ctx context.Context, pool *pgxpool.Pool, assets fs.FS, open func(context.Context) (sarama.ConsumerGroup, error)) error {
	if a == nil || !a.Config.Inbox || !a.Config.Realtime || a.reminderDone != nil || pool == nil || assets == nil || open == nil || ctx.Err() != nil {
		return domain.ErrUnavailable
	}
	// Contract preparation and broker acquisition share one startup budget.
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	decoder, err := base.NewDecoder(assets)
	if err != nil || startup.Err() != nil {
		return domain.ErrUnavailable
	}
	group, openErr := open(startup)
	if group == nil {
		return domain.ErrUnavailable
	}
	// A cancellation racing a successful broker open still transfers ownership.
	// Close joins even a rejected group before shared resources are released.
	done := make(chan struct{})
	a.reminderDone = done
	if openErr != nil || startup.Err() != nil {
		go func() { defer close(done); _ = group.Close() }()
		return domain.ErrUnavailable
	}
	store := &postgres.Store{Pool: pool}
	consumer := kafka.NewReminderConsumer(decoder, wallClock{}, store.RecordDisposition,
		func(ctx context.Context, fact reminder.LogicalReminder, disposition entity.Disposition) error {
			intakeStore := postgres.NewReminderIntakeStore(pool, fact, reminder.InitialAttemptBudget)
			_, err := reminder.CommitLogicalReminder(ctx, intakeStore, fact, disposition.SeenAt, disposition)
			return err
		})
	run, stop := context.WithCancel(ctx)
	ready, failures := make(chan struct{}), make(chan error, 1)
	a.reminderStop, a.ReminderErrors = stop, failures
	go func() {
		defer close(done)
		err := kafka.RunReminderGroup(run, startupGroup{group, a.serving}, consumer, ready)
		if err != nil && run.Err() == nil {
			failures <- err
		}
	}()
	select {
	case <-ready:
		select {
		case <-done:
			stop()
			return domain.ErrUnavailable
		default:
		}
		if startup.Err() == nil && run.Err() == nil {
			return nil
		}
	case <-done:
	case <-startup.Done():
	}
	stop()
	return domain.ErrUnavailable
}
