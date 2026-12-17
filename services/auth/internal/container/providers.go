package container

import (
	"github.com/gin-gonic/gin"
	auth "go-judge-system/pkg/auth"
	"go-judge-system/pkg/cache"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/database"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/middleware"
	minioclient "go-judge-system/pkg/minio"
	"go-judge-system/pkg/schema"
	authgrpc "go-judge-system/services/auth/internal/adapter/inbound/grpc"
	grpchandler "go-judge-system/services/auth/internal/adapter/inbound/grpc/handler"
	"go-judge-system/services/auth/internal/adapter/inbound/http"
	"go-judge-system/services/auth/internal/adapter/inbound/http/handler"
	adminhandler "go-judge-system/services/auth/internal/adapter/inbound/http/handler/admin"
	authhandler "go-judge-system/services/auth/internal/adapter/inbound/http/handler/auth"
	membershiphandler "go-judge-system/services/auth/internal/adapter/inbound/http/handler/membership"
	userhandler "go-judge-system/services/auth/internal/adapter/inbound/http/handler/user"
	"go-judge-system/services/auth/internal/adapter/outbound/cache/redis"
	"go-judge-system/services/auth/internal/adapter/outbound/crypto"
	"go-judge-system/services/auth/internal/adapter/outbound/jwt"
	"go-judge-system/services/auth/internal/adapter/outbound/mail"
	"go-judge-system/services/auth/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/auth/internal/adapter/outbound/security"
	miniostorage "go-judge-system/services/auth/internal/adapter/outbound/storage/minio"
	"go-judge-system/services/auth/internal/application/port/outbound"
	adminusecase "go-judge-system/services/auth/internal/application/usecase/admin"
	"go-judge-system/services/auth/internal/application/usecase/analytics"
	authusecase "go-judge-system/services/auth/internal/application/usecase/auth"
	membershipusecase "go-judge-system/services/auth/internal/application/usecase/membership"
	userusecase "go-judge-system/services/auth/internal/application/usecase/user"
	"go.uber.org/zap"

	"github.com/google/wire"
	"gorm.io/gorm"
)

func ProvideDatabase(cfg config.DatabaseConfig) (*gorm.DB, error) {
	return database.ConnectServiceDatabase(cfg, "auth", schema.AuthRuntimeVersion())
}

var InfrastructureProviderSet = wire.NewSet(
	ProvideDatabase,
	cache.ConnectRedis,
	logger.NewLogger,
	metrics.Provide,
	metrics.NewServer,
	minioclient.NewMinioClient,
)

var OutboundProviderSet = wire.NewSet(
	postgres.NewUserRepository,
	postgres.NewRegistrationRepository,
	postgres.NewVerificationRepository,
	postgres.ProvideMembershipRepository,
	postgres.NewKPISourceReader,
	wire.Bind(new(outbound.KPISourceReader), new(*postgres.KPISourceReader)),
	ProvideSourceReport,
	analytics.NewDashboard,
	adminhandler.NewDashboardHandler,
	postgres.NewFollowStore,
	redis.NewTokenRepository,
	redis.NewAuthAbuseLimiter,
	redis.NewAbuseAdmission,
	auth.NewRedisLogoutAllIATStore,
	jwt.NewJWTProvider,
	crypto.NewTokenGenerator,
	security.NewBcryptHasher,
	mail.NewRuntimeProvider,
	miniostorage.NewAvatarStorage,
)

var MiddlewareProviderSet = wire.NewSet(
	middleware.NewAuthMiddleware,
)

var UseCaseProviderSet = wire.NewSet(
	authusecase.NewRegisterUseCaseWithAbuse,
	authusecase.NewVerifyEmailUseCaseWithAbuse,
	authusecase.NewResendVerificationUseCaseWithAbuse,
	authusecase.NewLoginUseCaseWithAbuse,
	authusecase.NewForgotPasswordUseCaseWithAbuse,
	authusecase.NewResetPasswordUseCaseWithAbuse,
	authusecase.NewChangePasswordUseCase,
	authusecase.NewLogoutAllUseCase,
	authusecase.NewRefreshTokenUseCaseWithAbuse,
	membershipusecase.NewService,

	userusecase.NewGetMeUseCase,
	userusecase.NewGetProfileUseCase,
	userusecase.NewFollow,
	userusecase.NewResolvePublicUserUseCase,
	userusecase.NewSearchPublicUsersUseCase,
	userusecase.NewUpdateProfileUseCase,
	userusecase.NewUploadAvatarUseCase,

	adminusecase.NewAssignRoleUseCase,
	adminusecase.NewAdminUsersUseCase,
)

var InboundProviderSet = wire.NewSet(
	grpchandler.NewResolvePublicUserHandler,
	authgrpc.NewPublicUserServer,
	authgrpc.NewServerWithMetrics,
	authhandler.NewRegisterHandler,
	authhandler.NewVerifyEmailHandler,
	authhandler.NewResendVerificationHandler,
	authhandler.NewLoginHandler,
	authhandler.NewLogoutHandler,
	authhandler.NewLogoutAllHandler,
	authhandler.NewForgotPasswordHandler,
	authhandler.NewResetPasswordHandler,
	authhandler.NewChangePasswordHandler,
	authhandler.NewRefreshTokenHandler,
	membershiphandler.NewHandler,

	userhandler.NewGetMeHandler,
	userhandler.NewGetProfileHandler,
	userhandler.NewFollowHandler,
	userhandler.NewSearchPublicUsersHandler,
	userhandler.NewUpdateProfileHandler,
	userhandler.NewUploadAvatarHandler,

	adminhandler.NewAssignRoleHandler,
	adminhandler.NewAdminUsersHandler,

	handler.NewAuthHandler,
	handler.NewUserHandler,
	handler.NewAdminHandler,
	ProvideRouter,
)

func ProvideRouter(a *handler.AuthHandler, u *handler.UserHandler, admin *handler.AdminHandler, m gin.HandlerFunc, log *zap.Logger, metrics *metrics.Registry, membership *membershiphandler.Handler, follow *userhandler.FollowHandler) *http.Router {
	r := http.NewRouterWithMembership(a, u, admin, m, log, metrics, membership)
	if schema.AuthRuntimeVersion() >= 5 {
		r.RegisterFollow(follow)
	}
	return r
}

func ProvideSourceReport(source outbound.KPISourceReader) *analytics.SourceReport {
	return analytics.NewSourceReport(source, nil)
}
