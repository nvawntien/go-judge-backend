package container

import (
	"context"
	"crypto/tls"

	"github.com/jackc/pgx/v5/pgxpool"
	private "go-judge-system/services/notification/internal/adapter/outbound/grpc"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
)

func (a *App) EnableInAppReports(ctx context.Context, pool *pgxpool.Pool, target string, config *tls.Config, failed func()) error {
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
		if !waitForServing(run, a.serving) {
			return
		}
		reminder.NewAttemptRecovery(authority).RunReports(run, postgres.InAppAdmission{Pool: pool}, failed)
	}()
	return nil
}
