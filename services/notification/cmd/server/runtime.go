package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	workload "go-judge-system/pkg/grpc"
	pb "go-judge-system/pkg/pb/auth/v1"
	private "go-judge-system/services/notification/internal/adapter/outbound/grpc"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	shared "go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	notificationKafka "go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/adapter/outbound/revocation"
	"go-judge-system/services/notification/internal/container"
	"go-judge-system/services/notification/internal/domain/auth"
)

// minimumRuntime loads fail-closed dependencies. Secret values and connection
// errors are never emitted to logs. The Foundation default stays disabled.
func minimumRuntime(ctx context.Context, pool *pgxpool.Pool, version int) (*container.App, func(), error) {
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
	var premium outbound.PremiumAuthority
	var audience outbound.Audience
	if os.Getenv("NOTIFICATION_ENABLE_DISCUSSION") == "true" {
		conn, err := workload.DialWorkload(os.Getenv("NOTIFICATION_AUDIENCE_ADDRESS"), os.Getenv("NOTIFICATION_AUDIENCE_TLS_DIR"))
		if err != nil {
			cleanup()
			return nil, nil, fail
		}
		cleanup = func() { _ = client.Close(); _ = conn.Close() }
		if postgres.SupportsPremium(version) {
			premium = private.Premium{Client: pb.NewPremiumAuthorityClient(conn)}
		}
		audience = private.Audience{Client: pb.NewFollowerDirectoryClient(conn)}
	}
	startup, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if client.Ping(startup).Err() != nil {
		cleanup()
		return nil, nil, fail
	}
	cutoffs := revocation.Redis{Store: shared.NewRedisLogoutAllIATStore(client, config.JWTConfig{})}
	app, err := container.NewRuntime(ctx, os.Getenv("NOTIFICATION_LISTEN_ADDRESS"), os.Getenv("NOTIFICATION_GATEWAY_URI"),
		os.Getenv("NOTIFICATION_ALLOWED_ORIGIN"), pool, version, cutoffs, tickets, &tls.Config{
			MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}, ClientCAs: roots, ClientAuth: tls.RequireAndVerifyClientCert,
		}, logger.NewLogger(config.LoggerConfig{Service: "notification-service"}, "release"), metrics.New("notification-service"))
	if err != nil {
		cleanup()
		return nil, nil, fail
	}
	if version == postgres.SyntheticMailVersion {
		if enableSyntheticMail(ctx, app, pool, premium, os.Getenv) != nil {
			if app.Close(context.Background()) == nil {
				cleanup()
			}
			return nil, nil, fail
		}
	}
	assets := os.Getenv("NOTIFICATION_EVENT_CONTRACTS_DIR")
	if assets == "" {
		assets = "/app/contracts/events"
	}
	if os.Getenv("NOTIFICATION_ENABLE_MODERATION") == "true" {
		brokerStartup, stopBrokerStartup := context.WithTimeout(ctx, 5*time.Second)
		defer stopBrokerStartup()
		group, openErr := notificationKafka.OpenModerationGroup(brokerStartup, notificationBrokerProfile(os.Getenv))
		if openErr != nil {
			if app.Close(context.Background()) != nil {
				// Main must terminate; do not release shared dependencies under a live worker.
				return nil, nil, fail
			}
			cleanup()
			return nil, nil, fail
		}
		if app.EnableCommunityEvents(ctx, brokerStartup, pool, os.DirFS(assets), group, (version == postgres.SocialSchemaVersion || postgres.SupportsCommunity(version)), postgres.SupportsCommunity(version), audience, premium) != nil {
			if app.Close(context.Background()) != nil {
				// Main must terminate; do not release shared dependencies under a live worker.
				return nil, nil, fail
			}
			cleanup()
			return nil, nil, fail
		}
	}
	if os.Getenv("NOTIFICATION_ENABLE_DIGEST") == "true" {
		if enableDigest(ctx, app, pool, os.Getenv) != nil {
			if app.Close(context.Background()) != nil {
				return nil, nil, fail
			}
			cleanup()
			return nil, nil, fail
		}
	}
	if os.Getenv("NOTIFICATION_ENABLE_REMINDER_INTAKE") == "true" {
		if app.EnableReminderIntake(ctx, pool, os.DirFS(assets), notificationBrokerProfile(os.Getenv)) != nil {
			if app.Close(context.Background()) == nil {
				cleanup()
			}
			return nil, nil, fail
		}
	}
	if os.Getenv("NOTIFICATION_ENABLE_EMAIL") == "true" {
		if enableEmail(ctx, app, pool, os.Getenv) != nil {
			if app.Close(context.Background()) == nil {
				cleanup()
			}
			return nil, nil, fail
		}
	}
	if os.Getenv("NOTIFICATION_ENABLE_INAPP_REPORTS") == "true" {
		if enableInAppReports(ctx, app, pool, os.Getenv) != nil {
			if app.Close(context.Background()) == nil {
				cleanup()
			}
			return nil, nil, fail
		}
	}
	return app, cleanup, nil
}

func validateModerationSelection(getenv func(string) string) error {
	switch getenv("NOTIFICATION_ENABLE_MODERATION") {
	case "", "false":
		return nil
	case "true":
		if getenv("NOTIFICATION_ENABLE_FEATURES") == "inbox,realtime" && getenv("KAFKA_TLS_ENABLED") == "true" {
			return nil
		}
	}
	return errors.New("Notification moderation requires Inbox/Realtime and authenticated Kafka")
}

func notificationBrokerProfile(getenv func(string) string) config.KafkaConfig {
	return config.KafkaConfig{
		Brokers: getenv("KAFKA_BROKERS"),
		TLS: config.KafkaTLSConfig{
			Enabled:    getenv("KAFKA_TLS_ENABLED") == "true",
			CAFile:     getenv("KAFKA_TLS_CA_FILE"),
			CertFile:   getenv("KAFKA_TLS_CERT_FILE"),
			KeyFile:    getenv("KAFKA_TLS_KEY_FILE"),
			ServerName: getenv("KAFKA_TLS_SERVER_NAME"),
		},
	}
}
