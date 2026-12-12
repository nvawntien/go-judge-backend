package container

import (
	"context"
	"errors"
	"fmt"
	nethttp "net/http"
	"os"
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
	startupCtx, startupCancel := context.WithCancel(context.Background())
	defer startupCancel()
	metrics.Start(startupCtx, a.Metrics, a.Logger)
	defer a.Metrics.Close()
	pkglogger.ServiceStarted(startupCtx, a.Logger, a.Router.Ready(), a.GRPC.Ready())
	a.Router.SetupRoutes()

	// Stop and join the existing bounded relay on every HTTP/gRPC exit path.
	// No producer is started by the default, unregistered application.
	producerCtx, stopProducer := context.WithCancel(startupCtx)
	producerErrCh := make(chan error, 1)
	producerDone := make(chan struct{})
	if a.communityProducer != nil {
		go func() {
			defer close(producerDone)
			producerErrCh <- a.communityProducer.runWhenReady(producerCtx, a.Router.Ready())
		}()
		defer func() { stopProducer(); <-producerDone }()
	} else {
		defer stopProducer()
	}

	httpPort := fmt.Sprintf("%d", a.Config.Server.Port)
	grpcPort := fmt.Sprintf("%d", a.Config.Server.GRPCPort)
	httpErrCh := make(chan error, 1)
	grpcErrCh := make(chan error, 1)

	go func() {
		a.Logger.Info("Starting Problem Service HTTP server", zap.String("port", httpPort))
		httpErrCh <- a.Router.Start(a.Config.Server.ListenAddress(a.Config.Server.Port))
	}()

	go func() {
		a.Logger.Info("Starting Problem Service gRPC server", zap.String("port", grpcPort))
		grpcErrCh <- a.GRPC.Start()
	}()

	signalCh := make(chan os.Signal, 1)
	signal.Notify(signalCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signalCh)

	select {
	case err := <-producerErrCh:
		if err == nil {
			err = errors.New("moderation relay stopped")
		}
		// A stopped/unhealthy relay is a service failure, never a silent loss of
		// publication progress while moderation continues accepting new commands.
		return errors.Join(fmt.Errorf("moderation relay stopped: %w", err), a.shutdownHTTP(httpErrCh, grpcErrCh))
	case err := <-httpErrCh:
		a.GRPC.Stop()
		grpcErr := <-grpcErrCh
		if err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
			return errors.Join(fmt.Errorf("start HTTP server: %w", err), grpcErr)
		}
		return grpcErr
	case err := <-grpcErrCh:
		if err == nil {
			err = errors.New("gRPC server stopped")
		}
		return errors.Join(fmt.Errorf("start gRPC server: %w", err), a.shutdownHTTP(httpErrCh, nil))
	case sig := <-signalCh:
		a.Logger.Info("shutdown signal received", zap.String("signal", sig.String()))
		return a.shutdownHTTP(httpErrCh, grpcErrCh)
	}
}

func (a *App) shutdownHTTP(serverErrCh <-chan error, grpcErrCh <-chan error) error {
	a.GRPC.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	shutdownErr := a.Router.Shutdown(ctx)
	serverErr := <-serverErrCh
	if serverErr != nil && !errors.Is(serverErr, nethttp.ErrServerClosed) {
		serverErr = fmt.Errorf("stop HTTP server: %w", serverErr)
	} else {
		serverErr = nil
	}

	var grpcErr error
	if grpcErrCh != nil {
		grpcErr = <-grpcErrCh
	}
	return errors.Join(shutdownErr, serverErr, grpcErr)
}
