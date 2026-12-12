package container

import (
	"context"
	"io/fs"

	"github.com/IBM/sarama"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// EnableReminderIntake records obligations; it never executes either channel.
func (a *App) EnableReminderIntake(ctx, startup context.Context, pool *pgxpool.Pool, assets fs.FS, group sarama.ConsumerGroup) error {
	if group == nil {
		return domain.ErrUnavailable
	}
	reject := func() error {
		go func() { _ = group.Close() }()
		return domain.ErrUnavailable
	}
	if a == nil || !a.Config.Inbox || !a.Config.Realtime || a.reminderDone != nil || pool == nil || assets == nil || startup.Err() != nil || ctx.Err() != nil {
		return reject()
	}
	decoder, err := base.NewDecoder(assets)
	if err != nil || startup.Err() != nil || ctx.Err() != nil {
		return reject()
	}
	store := &postgres.Store{Pool: pool}
	consumer := kafka.NewReminderConsumer(decoder, wallClock{}, store.RecordDisposition,
		func(ctx context.Context, fact reminder.LogicalReminder, disposition entity.Disposition) error {
			intakeStore := postgres.NewReminderIntakeStore(pool, fact, reminder.InitialAttemptBudget)
			_, err := reminder.CommitLogicalReminder(ctx, intakeStore, fact, disposition.SeenAt, disposition)
			return err
		})
	run, stop := context.WithCancel(ctx)
	ready, done, failures := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	a.reminderStop, a.reminderDone, a.ReminderErrors = stop, done, failures
	go func() {
		defer close(done)
		err := kafka.RunReminderGroup(run, group, consumer, ready)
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
