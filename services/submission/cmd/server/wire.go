//go:build wireinject
// +build wireinject

package main

import (
	"go-judge-system/pkg/config"
	"go-judge-system/services/submission/internal/container"

	"github.com/google/wire"
)

func provideServerMode(cfg config.ServerConfig) string {
	return cfg.Mode
}

func InitializeApp(cfg *config.Config) (*container.Runtime, error) {
	wire.Build(
		wire.FieldsOf(new(*config.Config), "Server", "Database", "Redis", "Logger", "JWT", "Kafka", "Submission"),

		provideServerMode,

		container.InfrastructureProviderSet,
		container.OutboundProviderSet,
		container.MiddlewareProviderSet,
		container.UseCaseProviderSet,
		container.InboundProviderSet,

		container.NewApp, container.WithParticipationPorts,
	)
	return &container.Runtime{}, nil
}
