//go:build wireinject

package container

import (
	"database/sql"
	"github.com/gin-gonic/gin"
	"github.com/google/wire"
	in "go-judge-system/services/analytics/internal/adapter/inbound/http"
	"go-judge-system/services/analytics/internal/adapter/inbound/kafka"
	"go-judge-system/services/analytics/internal/adapter/outbound/postgres"
	"go-judge-system/services/analytics/internal/application"
)

func initialize(db *sql.DB, gate gin.HandlerFunc) stack {
	wire.Build(postgres.New, application.New, wire.Struct(new(in.Handler), "*"), in.NewRouter, kafka.New, wire.Struct(new(stack), "*"))
	return stack{}
}
