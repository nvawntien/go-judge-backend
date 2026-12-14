//go:build wireinject

package container

import (
	"database/sql"
	"github.com/gin-gonic/gin"
	"github.com/google/wire"
	"go-judge-system/pkg/metrics"
	"go.uber.org/zap"
)

// initializeHTTP injects the checked owning database and private identity gate
// into the same graph used by the executable and NewServer callers.
func initializeHTTP(db *sql.DB, private gin.HandlerFunc, log *zap.Logger, registry *metrics.Registry) *gin.Engine {
	wire.Build(OutboundProviderSet, UseCaseProviderSet, InboundProviderSet)
	return nil
}
