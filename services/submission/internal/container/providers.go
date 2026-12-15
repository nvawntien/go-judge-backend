package container

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	auth "go-judge-system/pkg/auth"
	"go-judge-system/pkg/cache"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/database"
	sharedgrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/kafka"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/middleware"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	judgev1 "go-judge-system/pkg/pb/judge/v1"
	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/submission/internal/adapter/inbound/http"
	"go-judge-system/services/submission/internal/adapter/inbound/http/handler"
	adminhandler "go-judge-system/services/submission/internal/adapter/inbound/http/handler/admin"
	userhandler "go-judge-system/services/submission/internal/adapter/inbound/http/handler/user"
	resultconsumer "go-judge-system/services/submission/internal/adapter/inbound/kafka"
	authreader "go-judge-system/services/submission/internal/adapter/outbound/auth"
	submissioncooldown "go-judge-system/services/submission/internal/adapter/outbound/cooldown"
	attemptid "go-judge-system/services/submission/internal/adapter/outbound/id"
	judgepublisher "go-judge-system/services/submission/internal/adapter/outbound/judge"
	"go-judge-system/services/submission/internal/adapter/outbound/outbox"
	"go-judge-system/services/submission/internal/adapter/outbound/persistence/postgres"
	problemreader "go-judge-system/services/submission/internal/adapter/outbound/problem"
	streamadapter "go-judge-system/services/submission/internal/adapter/outbound/stream"
	"go-judge-system/services/submission/internal/application/dto"
	admininbound "go-judge-system/services/submission/internal/application/port/inbound/admin"
	resultinbound "go-judge-system/services/submission/internal/application/port/inbound/result"
	userinbound "go-judge-system/services/submission/internal/application/port/inbound/user"
	"go-judge-system/services/submission/internal/application/port/outbound"
	adminusecase "go-judge-system/services/submission/internal/application/usecase/admin"
	resultusecase "go-judge-system/services/submission/internal/application/usecase/result"
	userusecase "go-judge-system/services/submission/internal/application/usecase/user"

	"github.com/google/wire"
	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
	"gorm.io/gorm"
)

func ProvideProblemGRPCConfig(cfg *config.Config) (config.ProblemGRPCConfig, error) {
	problemCfg := cfg.ProblemGRPC
	problemCfg.Address = strings.TrimSpace(problemCfg.Address)
	if problemCfg.Address == "" {
		problemCfg.Address = "problem-service:9092"
	}
	if problemCfg.Timeout == 0 {
		problemCfg.Timeout = time.Second
	}
	if problemCfg.Timeout < 0 {
		return config.ProblemGRPCConfig{}, fmt.Errorf("problem gRPC timeout must be greater than zero")
	}

	return problemCfg, nil
}

type AuthClientConn struct {
	*googlegrpc.ClientConn
}

func ProvideAuthGRPCConfig(cfg *config.Config) (config.AuthGRPCConfig, error) {
	authCfg := cfg.AuthGRPC
	authCfg.Address = strings.TrimSpace(authCfg.Address)
	if authCfg.Address == "" {
		authCfg.Address = "auth-service:9091"
	}
	if authCfg.Timeout == 0 {
		authCfg.Timeout = time.Second
	}
	if authCfg.Timeout < 0 {
		return config.AuthGRPCConfig{}, fmt.Errorf("auth gRPC timeout must be greater than zero")
	}
	return authCfg, nil
}

func ProvideAuthClientConn(cfg config.AuthGRPCConfig, log *zap.Logger, registry *metrics.Registry) (AuthClientConn, error) {
	conn, err := sharedgrpc.NewClientConn(cfg.Address,
		sharedgrpc.WithInsecureTransport(),
		sharedgrpc.WithUnaryClientInterceptor(sharedgrpc.UnaryClientObservability(log, "auth-service", registry)),
		sharedgrpc.WithStreamClientInterceptor(sharedgrpc.StreamClientObservability(log, "auth-service", registry)),
	)
	if err != nil {
		return AuthClientConn{}, fmt.Errorf("create Auth Service gRPC connection: %w", err)
	}
	return AuthClientConn{ClientConn: conn}, nil
}

func ProvidePublicUserServiceClient(conn AuthClientConn) authv1.PublicUserServiceClient {
	return authv1.NewPublicUserServiceClient(conn.ClientConn)
}

func ProvideAuthGRPCTimeout(cfg config.AuthGRPCConfig) time.Duration {
	return cfg.Timeout
}

func ProvideProblemClientConn(cfg config.ProblemGRPCConfig, log *zap.Logger, registry *metrics.Registry) (*googlegrpc.ClientConn, error) {
	conn, err := sharedgrpc.NewClientConn(cfg.Address,
		sharedgrpc.WithInsecureTransport(),
		sharedgrpc.WithUnaryClientInterceptor(sharedgrpc.UnaryClientObservability(log, "problem-service", registry)),
		sharedgrpc.WithStreamClientInterceptor(sharedgrpc.StreamClientObservability(log, "problem-service", registry)),
	)
	if err != nil {
		return nil, fmt.Errorf("create Problem Service gRPC connection: %w", err)
	}
	return conn, nil
}

func ProvideProblemServiceClient(conn *googlegrpc.ClientConn) problemv1.ProblemServiceClient {
	return problemv1.NewProblemServiceClient(conn)
}

func ProvideProblemGRPCTimeout(cfg config.ProblemGRPCConfig) time.Duration {
	return cfg.Timeout
}

type JudgeClientConn struct {
	*googlegrpc.ClientConn
}

func ProvideJudgeGRPCConfig(cfg *config.Config) (config.JudgeGRPCConfig, error) {
	judgeCfg := cfg.JudgeGRPC
	judgeCfg.Address = strings.TrimSpace(judgeCfg.Address)
	if judgeCfg.Address == "" {
		judgeCfg.Address = "judge-worker:9093"
	}
	if judgeCfg.Timeout == 0 {
		judgeCfg.Timeout = 30 * time.Second
	}
	if judgeCfg.Timeout < 0 {
		return config.JudgeGRPCConfig{}, fmt.Errorf("judge gRPC timeout must be greater than zero")
	}
	return judgeCfg, nil
}

func ProvideJudgeClientConn(cfg config.JudgeGRPCConfig, log *zap.Logger, registry *metrics.Registry) (JudgeClientConn, error) {
	conn, err := sharedgrpc.NewClientConn(cfg.Address,
		sharedgrpc.WithInsecureTransport(),
		sharedgrpc.WithUnaryClientInterceptor(sharedgrpc.UnaryClientObservability(log, "judge-worker", registry)),
		sharedgrpc.WithStreamClientInterceptor(sharedgrpc.StreamClientObservability(log, "judge-worker", registry)),
	)
	if err != nil {
		return JudgeClientConn{}, fmt.Errorf("create Judge Worker gRPC connection: %w", err)
	}
	return JudgeClientConn{ClientConn: conn}, nil
}

func ProvideJudgeServiceClient(conn JudgeClientConn) judgev1.JudgeServiceClient {
	return judgev1.NewJudgeServiceClient(conn.ClientConn)
}

func ProvideRunCodeLimits(cfg *config.Config) dto.RunCodeLimits {
	runCfg := cfg.RunCode
	return dto.RunCodeLimits{
		MaxTestCases:           runCfg.MaxTestCases,
		MaxSourceCodeBytes:     runCfg.MaxSourceCodeBytes,
		MaxStdinBytes:          runCfg.MaxStdinBytes,
		MaxExpectedOutputBytes: runCfg.MaxExpectedOutputBytes,
		MaxCapturedOutputBytes: runCfg.MaxCapturedOutputBytes,
		RequestTimeout:         runCfg.RequestTimeout,
		DefaultTimeLimit:       runCfg.DefaultTimeLimit,
		DefaultMemoryLimitKB:   runCfg.DefaultMemoryLimitKB,
		DefaultOutputLimit:     runCfg.DefaultOutputLimitBytes,
	}
}

func ProvideSSEConfig(cfg *config.Config) (config.SSEConfig, error) {
	sseCfg := cfg.SSE
	sseCfg.TicketSecret = strings.TrimSpace(sseCfg.TicketSecret)
	sseCfg.AllowedOrigin = strings.TrimSpace(sseCfg.AllowedOrigin)
	if sseCfg.TicketSecret == "" {
		return config.SSEConfig{}, fmt.Errorf("sse ticket secret is required")
	}
	if sseCfg.TicketTTL <= 0 {
		return config.SSEConfig{}, fmt.Errorf("sse ticket ttl must be greater than zero")
	}
	if sseCfg.HeartbeatInterval <= 0 {
		return config.SSEConfig{}, fmt.Errorf("sse heartbeat interval must be greater than zero")
	}
	if sseCfg.HeartbeatInterval >= 75*time.Second {
		return config.SSEConfig{}, fmt.Errorf("sse heartbeat interval must be less than edge proxy read timeout")
	}
	if sseCfg.AllowedOrigin == "" {
		sseCfg.AllowedOrigin = "http://localhost:3000"
	}
	return sseCfg, nil
}

func ProvideGetAdminSubmissionDetailUseCase(
	submissionRepo outbound.SubmissionRepository,
	resultRepo outbound.SubmissionResultRepository,
	attemptRepo outbound.SubmissionAttemptRepository,
) admininbound.GetAdminSubmissionDetailUseCase {
	return adminusecase.NewGetAdminSubmissionDetailUseCase(submissionRepo, resultRepo, attemptRepo)
}

func ProvideApplyJudgeResultUseCase(
	submissionRepo outbound.SubmissionRepository,
	resultRepo outbound.SubmissionResultRepository,
	txManager outbound.TransactionManager,
	eventHub outbound.SubmissionEventHub,
	logger *zap.Logger,
	registry *metrics.Registry,
	attemptRepo outbound.SubmissionAttemptRepository,
) resultinbound.ApplyJudgeResultUseCase {
	return resultusecase.NewApplyJudgeResultUseCaseWithMetrics(submissionRepo, resultRepo, txManager, eventHub, logger, registry, attemptRepo)
}

func ProvideCreateSubmissionUseCase(
	submissionRepo outbound.SubmissionRepository,
	txManager outbound.TransactionManager,
	judgePublisher outbound.JudgePublisher,
	attemptIDs outbound.AttemptIDGenerator,
	problemReader outbound.ProblemReader,
	cooldown outbound.SubmissionCooldown,
	log *zap.Logger,
	attemptRepo outbound.SubmissionAttemptRepository,
) userinbound.CreateSubmissionUseCase {
	return userusecase.NewCreateSubmissionUseCase(submissionRepo, txManager, judgePublisher, attemptIDs, problemReader, cooldown, log, attemptRepo)
}

func ProvideAdminHandler(
	metrics *adminhandler.DashboardHandler,
	listSubmissions *adminhandler.ListSubmissionsHandler,
	getSubmissionDetail *adminhandler.GetSubmissionDetailHandler,
	rejudgeSubmission *adminhandler.RejudgeSubmissionHandler,
) *handler.AdminHandler {
	h := handler.NewAdminHandler(listSubmissions, getSubmissionDetail, rejudgeSubmission)
	h.Dashboard = metrics
	return h
}

func ProvideDatabase(cfg config.DatabaseConfig) (*gorm.DB, error) {
	version := schema.SubmissionRuntimeVersion()
	db, err := database.ConnectServiceDatabase(cfg, "submission", version)
	if err != nil || version == schema.SubmissionVersion {
		return db, err
	}
	primary, err := db.DB()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := postgres.VerifyPracticeMappings(ctx, primary); err != nil {
		primary.Close()
		return nil, fmt.Errorf("verify practice outbox mappings: %w", err)
	}
	return db, nil
}

var InfrastructureProviderSet = wire.NewSet(
	ProvideDatabase,
	cache.ConnectRedis,
	logger.NewLogger,
	metrics.Provide,
	postgres.NewOutboxObserver,
	ProvideMetricsServer,
	kafka.NewSyncProducer,
	kafka.NewConsumerGroup,
	ProvideProblemGRPCConfig,
	ProvideProblemClientConn,
	ProvideProblemServiceClient,
	ProvideAuthGRPCConfig,
	ProvideAuthClientConn,
	ProvidePublicUserServiceClient,
	ProvideJudgeGRPCConfig,
	ProvideJudgeClientConn,
	ProvideJudgeServiceClient,
	ProvideRunCodeLimits,
	ProvideSSEConfig,
)

var MiddlewareProviderSet = wire.NewSet(
	middleware.NewAuthMiddleware,
)

var OutboundProviderSet = wire.NewSet(
	ProvideSubmissionRepository,
	postgres.NewCurrentSubmissionDetailRepository,
	postgres.NewProfileStatsRepository,
	ProvideSubmissionStreamSnapshotRepository,
	postgres.NewSubmissionResultRepository,
	postgres.NewSubmissionAttemptRepository,
	postgres.NewTransactionManager,
	postgres.NewOutboxRepository,
	attemptid.NewUUIDAttemptIDGenerator,
	judgepublisher.NewOutboxJudgePublisher,
	auth.NewRedisLogoutAllIATStore,
	outbox.NewOutboxRelayWithMetrics,
	resultconsumer.NewDLTPublisher,
	ProvideGRPCProblemReader,
	submissioncooldown.NewRedisSubmissionCooldown,
	ProvideGRPCPublicUserResolver,
	ProvidePublicHandles,
	postgres.NewLeaderboardReader,
	userusecase.NewLeaderboard,
	userhandler.NewLeaderboardHandler,
	judgepublisher.NewGRPCRunner,
	streamadapter.NewHMACSubmissionStreamTicketService,
	streamadapter.NewSubmissionEventHub,
)

var UseCaseProviderSet = wire.NewSet(
	adminusecase.NewListAdminSubmissionsUseCase,
	ProvideGetAdminSubmissionDetailUseCase,
	adminusecase.NewRejudgeAdminSubmissionUseCase,
	ProvideApplyJudgeResultUseCase,
	ProvideCreateSubmissionUseCase,
	userusecase.NewRunCodeUseCase,
	userusecase.NewGetSubmissionUseCase,
	userusecase.NewListMySubmissionsUseCase,
	userusecase.NewGetMyProfileStatsUseCase,
	userusecase.NewGetPublicProfileStatsUseCase,
	userusecase.NewIssueSubmissionStreamTicketUseCase,
)

var InboundProviderSet = wire.NewSet(
	adminhandler.NewListSubmissionsHandler,
	postgres.NewDashboardReader, adminusecase.NewDashboard, adminhandler.NewDashboardHandler,
	adminhandler.NewGetSubmissionDetailHandler,
	adminhandler.NewRejudgeSubmissionHandler,
	userhandler.NewCreateSubmissionHandler,
	userhandler.NewRunCodeHandler,
	userhandler.NewGetSubmissionHandler,
	userhandler.NewListMySubmissionsHandler,
	userhandler.NewGetMyProfileStatsHandler,
	userhandler.NewGetPublicProfileStatsHandler,
	userhandler.NewIssueSubmissionStreamTicketHandler,
	userhandler.NewSubmissionEventsHandler,
	ProvideAdminHandler,
	handler.NewUserHandler,
	http.NewRouterWithMetrics,
	resultconsumer.NewJudgeResultConsumer,
)

// Keep each timeout attached to its owning config: Wire cannot bind two
// time.Duration providers in the same graph.
func ProvideGRPCProblemReader(client problemv1.ProblemServiceClient, cfg config.ProblemGRPCConfig) outbound.ProblemReader {
	return problemreader.NewGRPCProblemReader(client, cfg.Timeout)
}
func ProvideGRPCPublicUserResolver(client authv1.PublicUserServiceClient, cfg config.AuthGRPCConfig) outbound.PublicUserResolver {
	return authreader.NewGRPCPublicUserResolver(client, cfg.Timeout)
}

func ProvideMetricsServer(cfg *config.Config, registry *metrics.Registry, observer outbound.OutboxObserver) *metrics.Server {
	server := metrics.NewServer(cfg, registry)
	server.AddSource(metrics.Source{Name: "outbox", Read: func(ctx context.Context) (metrics.Sample, error) {
		value, err := observer.Observe(ctx)
		sample := metrics.Sample{Pending: float64(value.Pending), Exhausted: float64(value.Exhausted)}
		if value.Pending > 0 {
			if value.Oldest == nil {
				return sample, fmt.Errorf("missing oldest outbox observation")
			}
			sample.OldestAge = time.Since(*value.Oldest).Seconds()
		}
		return sample, err
	}})
	server.AddSource(metrics.Source{Name: "kafka_lag", Read: func(ctx context.Context) (metrics.Sample, error) {
		return kafka.ReadOwnLag(ctx, cfg.Kafka, "judge.submission.results")
	}})
	return server
}

func ProvideSubmissionRepository(db *gorm.DB) outbound.SubmissionRepository {
	if os.Getenv("LEARNING_PRACTICE_TLS_DIR") != "" {
		return postgres.NewSubmissionRepositoryWithPracticeTrack(db)
	}
	return postgres.NewSubmissionRepository(db)
}

// Both admission and SSE observe the same schema boundary as the submission writer.
func ProvideSubmissionStreamSnapshotRepository(db *gorm.DB) outbound.SubmissionStreamSnapshotRepository {
	if os.Getenv("LEARNING_PRACTICE_TLS_DIR") != "" {
		return postgres.NewPracticeStreamSnapshotRepository(db)
	}
	return postgres.NewSubmissionStreamSnapshotRepository(db)
}

func ProvidePublicHandles(client authv1.PublicUserServiceClient, cfg config.AuthGRPCConfig) outbound.PublicHandles {
	return authreader.NewPublicHandles(client, cfg.Timeout)
}
