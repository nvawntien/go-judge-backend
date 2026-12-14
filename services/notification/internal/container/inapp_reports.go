package container

import (
	"context"
	"crypto/tls"
	"github.com/google/uuid"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	private "go-judge-system/services/notification/internal/adapter/outbound/grpc"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
)

func (a *App) EnableInAppReports(ctx context.Context, pool *pgxpool.Pool, target string, config *tls.Config, admission *postgres.AdmissionWriter, failed func()) error {
	if a == nil || !a.Config.Inbox || !a.Config.Realtime || a.reportDone != nil || pool == nil || failed == nil || ctx.Err() != nil {
		return domain.ErrUnavailable
	}
	authority, err := private.NewContestReminderAuthority(target, config)
	if err != nil {
		return err
	}
	run, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	a.reportStop, a.reportDone = cancel, done
	go func() {
		defer close(done)
		defer authority.Close()
		if admission != nil {
			defer admission.Writer.Close()
		}
		if !waitForServing(run, a.serving) {
			return
		}
		attempts := reminder.NewAttemptRecovery(authority)
		store := postgres.InAppAdmission{Pool: pool}
		if admission != nil {
			joined := make(chan struct{})
			go func() { defer close(joined); runAdmissions(run, attempts, store, *admission, failed) }()
			defer func() { cancel(); <-joined }()
		}
		attempts.RunReports(run, store, failed)
	}()
	return nil
}

func runAdmissions(ctx context.Context, attempts *reminder.AttemptRecovery, store postgres.InAppAdmission, writer postgres.AdmissionWriter, failed func()) {
	var cursor uuid.UUID
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		call, cancel := context.WithTimeout(ctx, 10*time.Second)
		fact, ok, err := store.DueInApp(call, cursor)
		if ok && err == nil {
			cursor, err = reminder.InAppDeliveryID(fact)
			if err == nil {
				err = writer.Ready(call)
			}
			if err == nil {
				err = attempts.DeliverInApp(call, store, writer, fact, uuid.New())
			}
		} else {
			cursor = uuid.Nil
		}
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			failed()
		}
		if err != nil || !ok {
			timer.Reset(time.Second)
		} else {
			timer.Reset(0)
		}
	}
}
