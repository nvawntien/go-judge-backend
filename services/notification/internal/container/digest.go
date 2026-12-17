package container

import (
	"context"
	"crypto/tls"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	notificationgrpc "go-judge-system/services/notification/internal/adapter/outbound/grpc"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
)

// EnableDigest binds the existing scheduler after the owning runtime has verified
// the numbered schema and the approved private authority profiles.
func (a *App) EnableDigest(ctx context.Context, pool *pgxpool.Pool,
	problemTarget string, problemTLS *tls.Config, authTarget string, authTLS *tls.Config,
	report func(error),
) error {
	if a == nil || a.digestDone != nil || pool == nil || problemTLS == nil || authTLS == nil ||
		problemTLS.RootCAs == nil || authTLS.RootCAs == nil {
		return domain.ErrUnapproved
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	clock := wallClock{}
	store := postgres.NewDigestBatchStore(pool)
	scheduler, err := digest.NewScheduler(clock, store)
	if err != nil {
		return err
	}
	counts, countsConn, err := notificationgrpc.DialReviewCounts(problemTarget, problemTLS, clock)
	if err != nil {
		return err
	}
	directory, directoryConn, err := notificationgrpc.DialDigestDirectory(authTarget, authTLS, clock)
	if err != nil {
		_ = countsConn.Close()
		return err
	}
	closeClients := func() {
		if errors.Join(directoryConn.Close(), countsConn.Close()) != nil && report != nil {
			report(domain.ErrUnavailable)
		}
	}
	if err = ctx.Err(); err != nil {
		closeClients()
		return err
	}
	fanout := digest.NewFanout(scheduler, counts, directory, store)
	a.startDigest(ctx, func(ctx context.Context) {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		if err := fanout.Run(ctx, ticker.C, report); err != nil && ctx.Err() == nil && report != nil {
			report(err)
		}
	}, closeClients)
	a.Config.Digest = true
	return nil
}

func (a *App) startDigest(ctx context.Context, run func(context.Context), closeClients func()) {
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	failures := make(chan error, 1)
	a.digestStop, a.digestDone = stop, done
	a.DigestErrors = failures
	go func() {
		defer close(done)
		defer closeClients()
		if a.serving != nil && !waitForServing(ctx, a.serving) {
			return
		}
		run(ctx)
		if ctx.Err() == nil {
			failures <- errors.New("Notification Digest worker exited unexpectedly")
		}
	}()
}
