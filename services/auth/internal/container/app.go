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
	authgrpc "go-judge-system/services/auth/internal/adapter/inbound/grpc"
	"go-judge-system/services/auth/internal/adapter/inbound/http"

	"go.uber.org/zap"
)

type App struct {
	Metrics     *metrics.Server
	Registry    *metrics.Registry
	Config      *config.Config
	Router      *http.Router
	GRPC        *authgrpc.Server
	PrivateGRPC *authgrpc.PrivateServer
	Logger      *zap.Logger
}

func NewApp(cfg *config.Config, router *http.Router, grpcServer *authgrpc.Server, logger *zap.Logger, metricsServer *metrics.Server, registry *metrics.Registry,
) *App {
	return &App{
		Metrics:  metricsServer,
		Registry: registry,
		Config:   cfg,
		Router:   router,
		GRPC:     grpcServer,
		Logger:   logger,
	}
}

func (a *App) Run() error {
	startupCtx, startupCancel := context.WithCancel(context.Background())
	defer startupCancel()
	metrics.Start(startupCtx, a.Metrics, a.Logger)
	defer a.Metrics.Close()
	readiness := []<-chan struct{}{a.Router.Ready(), a.GRPC.Ready()}
	if a.PrivateGRPC != nil {
		readiness = append(readiness, a.PrivateGRPC.Ready())
	}
	pkglogger.ServiceStarted(startupCtx, a.Logger, readiness...)
	a.Router.SetupRoutes()
	httpPort := fmt.Sprintf("%d", a.Config.Server.Port)
	grpcPort := fmt.Sprintf("%d", a.Config.Server.GRPCPort)

	httpErrCh := make(chan error, 1)
	grpcErrCh := make(chan error, 1)
	go func() {
		a.Logger.Info("Starting Auth Service HTTP server", zap.String("port", httpPort))
		httpErrCh <- a.Router.Start(a.Config.Server.ListenAddress(a.Config.Server.Port))
	}()
	go func() {
		a.Logger.Info("Starting Auth Service gRPC server", zap.String("port", grpcPort))
		grpcErrCh <- a.GRPC.Start()
	}()

	var privateErrCh chan error
	if a.PrivateGRPC != nil {
		privateErrCh = make(chan error, 1)
		go func() { privateErrCh <- a.PrivateGRPC.Start() }()
		defer func() {
			a.PrivateGRPC.Stop()
			if privateErrCh != nil {
				<-privateErrCh
			}
		}()
	}

	signalCh := make(chan os.Signal, 1)
	signal.Notify(signalCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signalCh)

	select {
	case err := <-privateErrCh:
		privateErrCh = nil
		if err == nil {
			err = errors.New("private gRPC server stopped")
		}
		return errors.Join(fmt.Errorf("private gRPC listener failed: %w", err), a.shutdownHTTP(httpErrCh), a.waitForGRPC(grpcErrCh))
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
		return errors.Join(fmt.Errorf("start gRPC server: %w", err), a.shutdownHTTP(httpErrCh))
	case sig := <-signalCh:
		a.Logger.Info("shutdown signal received", zap.String("signal", sig.String()))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	a.GRPC.Stop()
	return errors.Join(a.Router.Shutdown(ctx), a.waitForHTTP(httpErrCh), a.waitForGRPC(grpcErrCh))
}

func (a *App) shutdownHTTP(httpErrCh <-chan error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	a.GRPC.Stop()
	return errors.Join(a.Router.Shutdown(ctx), a.waitForHTTP(httpErrCh))
}

func (a *App) waitForHTTP(httpErrCh <-chan error) error {
	err := <-httpErrCh
	if err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
		return fmt.Errorf("stop HTTP server: %w", err)
	}
	return nil
}

func (a *App) waitForGRPC(grpcErrCh <-chan error) error {
	err := <-grpcErrCh
	if err != nil {
		return fmt.Errorf("stop gRPC server: %w", err)
	}
	return nil
}
