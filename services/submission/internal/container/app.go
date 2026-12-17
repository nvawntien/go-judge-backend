package container

import (
	"context"
	"errors"
	"fmt"

	"go-judge-system/pkg/config"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/services/submission/internal/adapter/inbound/http"
	resultconsumer "go-judge-system/services/submission/internal/adapter/inbound/kafka"
	"go-judge-system/services/submission/internal/adapter/outbound/outbox"

	nethttp "net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/IBM/sarama"
	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
	"gorm.io/gorm"
)

type App struct {
	judgedRelay       func(context.Context) error
	registry          *metrics.Registry
	reviewSolves      *reviewSolveRuntime
	bootMu            sync.Mutex
	started           bool
	contestConfigured bool
	Metrics           *metrics.Server
	Config            *config.Config
	Database          *gorm.DB
	Router            *http.Router
	OutboxRelay       *outbox.OutboxRelay
	ResultConsumer    *resultconsumer.JudgeResultConsumer
	Logger            *zap.Logger
	KafkaProducer     sarama.SyncProducer
	KafkaConsumer     sarama.ConsumerGroup
	ProblemConn       *googlegrpc.ClientConn
	AuthConn          AuthClientConn
	JudgeConn         JudgeClientConn
}

func NewApp(
	cfg *config.Config,
	database *gorm.DB,
	router *http.Router,
	outboxRelay *outbox.OutboxRelay,
	resultConsumer *resultconsumer.JudgeResultConsumer,
	logger *zap.Logger,
	producer sarama.SyncProducer,
	consumer sarama.ConsumerGroup,
	problemConn *googlegrpc.ClientConn,
	authConn AuthClientConn,
	judgeConn JudgeClientConn, metricsServer *metrics.Server, registry *metrics.Registry,
) *App {
	return &App{
		registry:       registry,
		Metrics:        metricsServer,
		Config:         cfg,
		Database:       database,
		Router:         router,
		OutboxRelay:    outboxRelay,
		ResultConsumer: resultConsumer,
		Logger:         logger,
		KafkaProducer:  producer,
		KafkaConsumer:  consumer,
		ProblemConn:    problemConn,
		AuthConn:       authConn,
		JudgeConn:      judgeConn,
	}
}

func (a *App) Run() (runErr error) {
	if a == nil {
		return fmt.Errorf("submission app is nil")
	}
	a.bootMu.Lock()
	if a.started {
		a.bootMu.Unlock()
		return fmt.Errorf("submission app already started")
	}
	a.started = true
	a.bootMu.Unlock()
	var privateErrCh <-chan error
	if private := a.reviewSolves; private != nil {
		exit := make(chan error, 1)
		privateErrCh = exit
		go func() { exit <- private.server.Serve(private.socket) }()
		defer func() {
			if private.close() != nil {
				runErr = errors.Join(runErr, errReviewSolveRuntime)
			}
		}()
	}
	startupCtx, startupCancel := context.WithCancel(context.Background())
	defer startupCancel()
	metrics.Start(startupCtx, a.Metrics, a.Logger)
	defer a.Metrics.Close()
	pkglogger.ServiceStarted(startupCtx, a.Logger, a.Router.Ready(), a.OutboxRelay.Ready(), a.ResultConsumer.Ready())
	a.Router.SetupRoutes()
	port := fmt.Sprintf("%d", a.Config.Server.Port)
	a.Logger.Info("Starting Submission Service", zap.String("port", port))

	serverErrCh := make(chan error, 1)
	go func() {
		serverErrCh <- a.Router.Start(a.Config.Server.ListenAddress(a.Config.Server.Port))
	}()

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()

	outboxErrCh := make(chan error, 1)
	go func() {
		outboxErrCh <- a.OutboxRelay.Start(workerCtx, 2*time.Second)
	}()

	resultErrCh := make(chan error, 1)
	go func() {
		resultErrCh <- a.ResultConsumer.Start(workerCtx)
	}()

	var judgedErr <-chan error
	if a.judgedRelay != nil {
		done := make(chan error, 1)
		judgedErr = done
		go func() { done <- a.judgedRelay(workerCtx); close(done) }()
		defer func() { workerCancel(); <-done }()
	}
	signalCh := make(chan os.Signal, 1)
	signal.Notify(signalCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signalCh)

	select {
	case err := <-serverErrCh:
		workerCancel()
		<-outboxErrCh
		<-resultErrCh
		if err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
			return err
		}
		return nil
	case err := <-outboxErrCh:
		if err == nil {
			err = errors.New("outbox relay stopped unexpectedly")
		}
		return a.shutdownGracefully(err, serverErrCh, workerCancel, resultErrCh)
	case err := <-resultErrCh:
		if err == nil {
			err = errors.New("judge result consumer stopped unexpectedly")
		}
		return a.shutdownGracefully(err, serverErrCh, workerCancel, outboxErrCh)
	case <-judgedErr:
		err := a.shutdownGracefully(errors.New("judged publication relay stopped"), serverErrCh, workerCancel, outboxErrCh)
		<-resultErrCh
		return err
	case <-privateErrCh:
		err := a.shutdownGracefully(errReviewSolveRuntime, serverErrCh, workerCancel, outboxErrCh)
		<-resultErrCh
		return err
	case sig := <-signalCh:
		a.Logger.Info("shutdown signal received", zap.String("signal", sig.String()))
	}

	workerCancel()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := a.Router.Shutdown(ctx); err != nil {
		return err
	}

	err := <-serverErrCh
	if err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
		return err
	}

	<-outboxErrCh
	<-resultErrCh

	return nil
}

func (a *App) shutdownGracefully(cause error, serverErrCh <-chan error, workerCancel context.CancelFunc, workerErrCh <-chan error) error {
	workerCancel()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if shutdownErr := a.Router.Shutdown(ctx); shutdownErr != nil {
		return errors.Join(cause, shutdownErr)
	}

	serverErr := <-serverErrCh
	if serverErr != nil && !errors.Is(serverErr, nethttp.ErrServerClosed) {
		return errors.Join(cause, serverErr)
	}

	<-workerErrCh
	return cause
}

func (a *App) Close() error {
	var closeErr error

	if a.reviewSolves != nil {
		if a.reviewSolves.close() != nil {
			closeErr = errReviewSolveRuntime
		}
	}

	if a.ProblemConn != nil {
		if err := a.ProblemConn.Close(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("close Problem Service gRPC connection: %w", err))
		}
	}

	if a.AuthConn.ClientConn != nil {
		if err := a.AuthConn.Close(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("close Auth Service gRPC connection: %w", err))
		}
	}

	if a.JudgeConn.ClientConn != nil {
		if err := a.JudgeConn.Close(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("close Judge Worker gRPC connection: %w", err))
		}
	}

	if a.KafkaProducer != nil {
		if err := a.KafkaProducer.Close(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("close kafka producer: %w", err))
		}
	}

	if a.KafkaConsumer != nil {
		if err := a.KafkaConsumer.Close(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("close kafka consumer group: %w", err))
		}
	}

	if a.Database != nil {
		sqlDB, err := a.Database.DB()
		if err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("obtain SQL database handle: %w", err))
		} else if err = sqlDB.Close(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("close database: %w", err))
		}
	}

	if a.Logger != nil {
		if err := a.Logger.Sync(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("sync logger: %w", err))
		}
	}

	return closeErr
}
