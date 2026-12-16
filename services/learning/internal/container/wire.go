//go:build wireinject

package container

import (
	"database/sql"
	"github.com/gin-gonic/gin"
	"github.com/google/wire"
	"go-judge-system/pkg/metrics"
	userhandler "go-judge-system/services/learning/internal/adapter/inbound/http/handler/user"
	"go-judge-system/services/learning/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/application/usecase/learning"
	"go.uber.org/zap"
)

// initializeHTTP injects the checked owning database and private identity gate
// into the same graph used by the executable and NewServer callers.
func initializeHTTP(db *sql.DB, private gin.HandlerFunc, log *zap.Logger, registry *metrics.Registry) *gin.Engine {
	wire.Build(OutboundProviderSet, UseCaseProviderSet, InboundProviderSet)
	return nil
}

func initializeCreditHTTP(db *sql.DB, catalog outbound.PracticeCatalog, private gin.HandlerFunc, log *zap.Logger, registry *metrics.Registry) (*gin.Engine, error) {
	wire.Build(postgres.NewCreditStore, learning.NewInteractiveService, InboundProviderSet)
	return nil, nil
}

func initializeActivityHTTP(db *sql.DB, catalog outbound.PracticeCatalog, tags outbound.ProfileTags, private gin.HandlerFunc, log *zap.Logger, registry *metrics.Registry) (*gin.Engine, error) {
	wire.Build(postgres.NewCreditStore, learning.NewInteractiveService, ActivityProviderSet)
	return nil, nil
}

func initializeStudio(db *sql.DB) (*userhandler.Studio, error) {
	wire.Build(postgres.NewCreditStore, ProvideClock, learning.NewStudio, userhandler.NewStudio)
	return nil, nil
}

func initializeDesignHTTP(db *sql.DB, catalog outbound.PracticeCatalog, tags outbound.ProfileTags, private gin.HandlerFunc, log *zap.Logger, registry *metrics.Registry) (*gin.Engine, error) {
	wire.Build(postgres.NewCreditStore, learning.NewDesignService, ActivityProviderSet)
	return nil, nil
}
