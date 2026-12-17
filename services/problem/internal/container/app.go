package container

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/sync/errgroup"
	nethttp "net/http"
	"os/signal"
	"syscall"
	"time"

	"go-judge-system/pkg/config"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/services/problem/internal/adapter/inbound/grpc"
	"go-judge-system/services/problem/internal/adapter/inbound/http"

	"go.uber.org/zap"
)

type App struct {
	quizRelay         func(context.Context) error
	Metrics           *metrics.Server
	Config            *config.Config
	Router            *http.Router
	GRPC              *grpc.Server
	Logger            *zap.Logger
	communityProducer *CommunityProducer
}

func NewApp(
	cfg *config.Config,
	router *http.Router,
	grpcServer *grpc.Server,
	logger *zap.Logger, metricsServer *metrics.Server,
) *App {
	return &App{
		Metrics: metricsServer, Config: cfg, Router: router, GRPC: grpcServer, Logger: logger}
}

func (a *App) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return a.RunContext(ctx)
}

// RunContext lets the executable carry signal cancellation across startup and
// transport/relay shutdown.
func (a *App) RunContext(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	metrics.Start(ctx, a.Metrics, a.Logger)
	defer a.Metrics.Close()
	pkglogger.ServiceStarted(ctx, a.Logger, a.Router.Ready(), a.GRPC.Ready())
	a.Router.SetupRoutes()

	runProducer := a.quizRelay
	if a.communityProducer != nil {
		if a.quizRelay == nil {
			runProducer = a.communityProducer.Run
		} else {
			runProducer = func(ctx context.Context) error {
				group, ctx := errgroup.WithContext(ctx)
				group.Go(func() error { return a.communityProducer.Run(ctx) })
				group.Go(func() error { return a.quizRelay(ctx) })
				return group.Wait()
			}
		}
	}
	return a.runServers(ctx, 10*time.Second, runProducer)
}

func (a *App) runServers(ctx context.Context, shutdownBudget time.Duration, runProducer func(context.Context) error) error {
	workerCtx, stopWorker := context.WithCancel(ctx)
	defer stopWorker()
	var producerErr <-chan error
	if runProducer != nil {
		result := make(chan error, 1)
		done := make(chan struct{})
		producerErr = result
		go func() {
			defer close(done)
			// A bind failure must not start the relay or leave it waiting for readiness.
			for _, ready := range []<-chan struct{}{a.Router.Ready(), a.GRPC.Ready()} {
				select {
				case <-ready:
				case <-workerCtx.Done():
					return
				}
			}
			if workerCtx.Err() == nil {
				result <- runProducer(workerCtx)
			}
		}()
		defer func() { stopWorker(); <-done }()
	}

	httpDone := make(chan error, 1)
	grpcDone := make(chan error, 1)
	go func() {
		a.Logger.Info("Starting Problem Service HTTP server", zap.Int("port", a.Config.Server.Port))
		httpDone <- a.Router.Start(a.Config.Server.ListenAddress(a.Config.Server.Port))
	}()
	go func() {
		a.Logger.Info("Starting Problem Service gRPC server", zap.Int("port", a.Config.Server.GRPCPort))
		grpcDone <- a.GRPC.Start()
	}()

	var cause error
	select {
	case err := <-producerErr:
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			break
		}
		if err == nil {
			err = errors.New("unexpected relay exit")
		}
		cause = fmt.Errorf("moderation relay stopped: %w", err)
	case err := <-httpDone:
		httpDone = nil
		cause = httpServerError(err)
	case err := <-grpcDone:
		grpcDone = nil
		if err == nil {
			err = errors.New("unexpected gRPC exit")
		}
		cause = fmt.Errorf("gRPC server stopped: %w", err)
	case <-ctx.Done():
		a.Logger.Info("Problem Service shutdown requested")
	}
	stopWorker()
	return errors.Join(cause, a.shutdownServers(shutdownBudget, httpDone, grpcDone))
}

func (a *App) shutdownServers(budget time.Duration, httpDone, grpcDone <-chan error) error {
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	grpcShutdown := make(chan error, 1)
	go func() { grpcShutdown <- a.GRPC.Shutdown(ctx) }()
	// Shutdown closes the listener and idle connections before draining
	// admitted HTTP requests. An unrelated RPC cannot hold HTTP admission open.
	shutdownErr := errors.Join(a.Router.Shutdown(ctx), <-grpcShutdown)
	if httpDone != nil {
		select {
		case err := <-httpDone:
			shutdownErr = errors.Join(shutdownErr, httpServerError(err))
		case <-ctx.Done():
			shutdownErr = errors.Join(shutdownErr, ctx.Err())
		}
	}
	if grpcDone != nil {
		select {
		case err := <-grpcDone:
			shutdownErr = errors.Join(shutdownErr, err)
		case <-ctx.Done():
			shutdownErr = errors.Join(shutdownErr, ctx.Err())
		}
	}
	return shutdownErr
}

func httpServerError(err error) error {
	if err == nil || errors.Is(err, nethttp.ErrServerClosed) {
		return nil
	}
	return fmt.Errorf("HTTP server stopped: %w", err)
}
