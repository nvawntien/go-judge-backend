//go:build wireinject
// +build wireinject

package main

import (
	"go-judge-system/pkg/config"
	"go-judge-system/services/problem/internal/container"

	"github.com/google/wire"
)

func provideServerMode(cfg config.ServerConfig) string {
	return cfg.Mode
}

func InitializeApp(cfg *config.Config, moderation *moderationBinding) (*problemServer, error) {
	wire.Build(
		wire.FieldsOf(new(*config.Config), "Server", "Database", "Redis", "Logger", "JWT", "MinIO"),

		provideServerMode,
		provideProblemSchemaVersion,

		container.InfrastructureProviderSet,
		container.OutboundProviderSet,
		container.MiddlewareProviderSet,
		container.UseCaseProviderSet,
		container.InboundProviderSet,

		container.NewApp,
		newProblemServer,
	)
	return nil, nil
}
