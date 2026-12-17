//go:build wireinject

package container

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/wire"
	in "go-judge-system/services/discussion/internal/adapter/inbound/http"
	"go-judge-system/services/discussion/internal/adapter/inbound/http/handler"
	"go-judge-system/services/discussion/internal/adapter/outbound/postgres"
	"go-judge-system/services/discussion/internal/application"
	"go-judge-system/services/discussion/internal/application/port"
)

func initialize(store *postgres.Store, lookup port.PublicHandles, verified gin.HandlerFunc, now func() time.Time) *gin.Engine {
	wire.Build(wire.Bind(new(port.Reader), new(*postgres.Store)), wire.Bind(new(port.Store), new(*postgres.Store)), wire.Struct(new(application.Reads), "*"), wire.Struct(new(application.Commands), "*"), wire.Struct(new(handler.Handler), "*"), in.NewRouter)
	return nil
}
