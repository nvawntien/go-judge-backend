package container

import (
	"context"
	"crypto/tls"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	private "go-judge-system/services/notification/internal/adapter/outbound/grpc"
	"go-judge-system/services/notification/internal/adapter/outbound/mail"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/application/usecase/email"
	"go-judge-system/services/notification/internal/domain"
)

func (a *App) EnableSyntheticPremium(ctx context.Context, pool *pgxpool.Pool, authority outbound.PremiumAuthority, cfg mail.Config, target string, secure *tls.Config) error {
	if a == nil || !a.Config.Inbox || !a.Config.Realtime || pool == nil || a.emailDone != nil || authority == nil || cfg.Host != "127.0.0.1" || cfg.Security != "none" || cfg.Username != "" || cfg.Password != "" {
		return domain.ErrUnapproved
	}
	smtp, err := mail.NewSMTP(cfg)
	if err != nil {
		return err
	}
	recipients, err := private.NewAuthEmailRecipient(target, secure)
	if err != nil {
		return err
	}
	worker := email.SyntheticPremium{Store: postgres.PremiumMailStore{Pool: pool}, Authority: authority, Recipients: recipients, Transport: smtp, Clock: wallClock{}, Owner: uuid.New()}
	run, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	a.syntheticMail = true
	a.emailStop, a.emailDone = stop, done
	go func() {
		defer close(done)
		defer recipients.Close()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-run.Done():
				return
			case <-ticker.C:
				_, _ = worker.Once(run)
			}
		}
	}()
	return nil
}
