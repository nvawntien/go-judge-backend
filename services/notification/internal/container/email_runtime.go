package container

import (
	"context"
	"crypto/tls"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	notificationgrpc "go-judge-system/services/notification/internal/adapter/outbound/grpc"
	notificationmail "go-judge-system/services/notification/internal/adapter/outbound/mail"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
)

func (a *App) EnableEmail(ctx context.Context, pool *pgxpool.Pool, smtp notificationmail.Config,
	authTarget string, authTLS *tls.Config, contestTarget string, contestTLS *tls.Config,
	report func(error),
) error {
	if a == nil || !a.Config.Inbox || !a.Config.Realtime || a.emailDone != nil || pool == nil {
		return domain.ErrUnapproved
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	recipients, err := notificationgrpc.NewAuthEmailRecipient(authTarget, authTLS)
	if err != nil {
		return err
	}
	authority, err := notificationgrpc.NewContestReminderAuthority(contestTarget, contestTLS)
	if err != nil {
		_ = recipients.Close()
		return err
	}
	closeClients := func() {
		if errors.Join(authority.Close(), recipients.Close()) != nil && report != nil {
			report(domain.ErrUnavailable)
		}
	}
	worker, err := NewEmailWorker(smtp, pool, uuid.New(), recipients, reminder.NewAttemptRecovery(authority), wallClock{})
	if err != nil {
		closeClients()
		return err
	}
	if err = ctx.Err(); err != nil {
		closeClients()
		return err
	}
	a.startEmail(ctx, func(run context.Context) {
		if err := worker.Run(run, report); err != nil && run.Err() == nil && report != nil {
			report(err)
		}
	}, closeClients)
	a.Config.Email = true
	return nil
}

func (a *App) startEmail(ctx context.Context, run func(context.Context), closeClients func()) {
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	failures := make(chan error, 1)
	a.emailStop, a.emailDone, a.EmailErrors = stop, done, failures
	go func() {
		defer close(done)
		defer closeClients()
		if a.serving != nil && !waitForServing(ctx, a.serving) {
			return
		}
		run(ctx)
		if ctx.Err() == nil {
			failures <- errors.New("Notification Email worker exited unexpectedly")
		}
	}()
}
