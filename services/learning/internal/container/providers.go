package container

import (
	"time"

	"github.com/google/wire"
	learninghttp "go-judge-system/services/learning/internal/adapter/inbound/http"
	adminhandler "go-judge-system/services/learning/internal/adapter/inbound/http/handler/admin"
	userhandler "go-judge-system/services/learning/internal/adapter/inbound/http/handler/user"
	"go-judge-system/services/learning/internal/adapter/outbound/persistence/postgres"
	learningusecase "go-judge-system/services/learning/internal/application/usecase/learning"
)

// The owning connection and verified private middleware are supplied only after
// NewServer's schema and TLS checks. Providers construct no listeners or DDL.
var OutboundProviderSet = wire.NewSet(
	postgres.NewLearningRepository,
)
var UseCaseProviderSet = wire.NewSet(
	learningusecase.NewService,
)
var InboundProviderSet = wire.NewSet(
	ProvideClock,
	userhandler.NewHandler,
	adminhandler.NewHandler,
	learninghttp.NewRouterWithHandlers,
)

// ProvideClock returns the function, preserving authorization-time sampling
// inside the locked application transaction instead of sampling at injection.
func ProvideClock() func() time.Time { return time.Now }

var ActivityProviderSet = wire.NewSet(
	ProvideClock,
	userhandler.NewHandler,
	adminhandler.NewHandler,
	postgres.NewActivityLedger,
	learningusecase.NewAchievementReader,
	userhandler.NewAchievements,
	postgres.NewProfileSnapshot, learningusecase.NewProfileReader, userhandler.NewProfileActivity,
	learninghttp.NewActivityRouter,
)
