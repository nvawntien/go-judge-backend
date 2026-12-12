package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	shared "go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/services/notification/internal/adapter/outbound/revocation"
	"go-judge-system/services/notification/internal/container"
	"go-judge-system/services/notification/internal/domain/auth"
)

// minimumRuntime loads fail-closed dependencies. Secret values and connection
// errors are never emitted to logs. The Foundation default stays disabled.
func minimumRuntime(ctx context.Context, pool *pgxpool.Pool) (*container.App, func(), error) {
	fail := errors.New("minimum Notification runtime configuration is incomplete")
	pair, err := tls.LoadX509KeyPair(os.Getenv("NOTIFICATION_TLS_CERT_FILE"), os.Getenv("NOTIFICATION_TLS_KEY_FILE"))
	if err != nil {
		return nil, nil, fail
	}
	pem, err := os.ReadFile(os.Getenv("NOTIFICATION_GATEWAY_CA_FILE"))
	if err != nil {
		return nil, nil, fail
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, nil, fail
	}
	key, err := os.ReadFile(os.Getenv("NOTIFICATION_TICKET_KEY_FILE"))
	if err != nil {
		return nil, nil, fail
	}
	tickets, err := auth.NewTickets(key, "astracode/notification-service", os.Getenv("NOTIFICATION_TICKET_KEY_ID"))
	if err != nil {
		return nil, nil, fail
	}
	options, err := redis.ParseURL(os.Getenv("NOTIFICATION_REDIS_URL"))
	if err != nil {
		return nil, nil, fail
	}
	options.DialTimeout = 2 * time.Second
	options.ReadTimeout = 2 * time.Second
	options.WriteTimeout = 2 * time.Second
	options.MaxRetries = -1
	client := redis.NewClient(options)
	cleanup := func() { _ = client.Close() }
	startup, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if client.Ping(startup).Err() != nil {
		cleanup()
		return nil, nil, fail
	}
	cutoffs := revocation.Redis{Store: shared.NewRedisLogoutAllIATStore(client, config.JWTConfig{})}
	app, err := container.NewRuntime(ctx, os.Getenv("NOTIFICATION_LISTEN_ADDRESS"), os.Getenv("NOTIFICATION_GATEWAY_URI"),
		os.Getenv("NOTIFICATION_ALLOWED_ORIGIN"), pool, cutoffs, tickets, &tls.Config{
			MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}, ClientCAs: roots, ClientAuth: tls.RequireAndVerifyClientCert,
		}, logger.NewLogger(config.LoggerConfig{Service: "notification-service"}, "release"), metrics.New("notification-service"))
	if err != nil {
		cleanup()
		return nil, nil, fail
	}
	return app, cleanup, nil
}
