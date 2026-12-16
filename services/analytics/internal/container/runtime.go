package container

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	rpc "go-judge-system/pkg/grpc"
	broker "go-judge-system/pkg/kafka"
	"go-judge-system/pkg/middleware"
	"go.uber.org/zap"

	"go-judge-system/pkg/schema"
	"go-judge-system/services/analytics/internal/adapter/inbound/kafka"
)

const schemaVersion = 1

var errConfig = errors.New("analytics configuration unavailable")

func validGateway(gateway string) bool {
	switch gateway {
	case "spiffe://astracode.local/analytics-gateway",
		"spiffe://astracode/s2/analytics-gateway",
		"spiffe://astracode/s1/analytics-gateway":
		return true
	}
	return false
}

func Run(ctx context.Context, get func(string) string) error {
	gin.SetMode(gin.ReleaseMode)
	gateway := get("ANALYTICS_GATEWAY_URI")
	if !validGateway(gateway) {
		return errConfig
	}
	conf, err := pgx.ParseConfig(get("ANALYTICS_DATABASE_URL"))
	if err != nil || conf.Database != "analytics_db" || len(conf.Fallbacks) > 0 || conf.TLSConfig == nil || conf.TLSConfig.InsecureSkipVerify || conf.TLSConfig.ServerName == "" {
		return errConfig
	}
	conf.ConnectTimeout = 2 * time.Second
	db := stdlib.OpenDB(*conf)
	defer db.Close()
	db.SetMaxOpenConns(8)
	startup, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if schema.VerifyVersion(startup, db, "analytics_db", schemaVersion) != nil {
		return errConfig
	}
	options, err := redis.ParseURL(get("ANALYTICS_REDIS_URL"))
	if err != nil {
		return errConfig
	}
	options.ContextTimeoutEnabled = true
	options.DialTimeout = 2 * time.Second
	options.ReadTimeout = 2 * time.Second
	cache := redis.NewClient(options)
	defer cache.Close()
	if cache.Ping(startup).Err() != nil {
		return errConfig
	}
	tlsConfig, err := rpc.WorkloadTLS(get("ANALYTICS_SERVER_TLS_DIR"), true)
	if err != nil {
		return errConfig
	}
	tlsConfig.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 || len(state.PeerCertificates[0].URIs) != 1 || state.PeerCertificates[0].URIs[0].String() != gateway {
			return errConfig
		}
		return nil
	}
	gate := middleware.VerifiedGatewayClaims(gateway, auth.NewRedisLogoutAllIATStore(cache, config.JWTConfig{}), time.Now)
	app := initialize(db, gate)
	server := http.Server{Handler: app.Router, TLSConfig: tlsConfig, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0)}
	listener, err := net.Listen("tcp", ":8088")
	if err != nil {
		return errConfig
	}
	defer listener.Close()
	cfg := config.KafkaConfig{Brokers: get("KAFKA_BROKERS"), TLS: config.KafkaTLSConfig{Enabled: get("KAFKA_TLS_ENABLED") == "true", CAFile: get("KAFKA_TLS_CA_FILE"), CertFile: get("KAFKA_TLS_CERT_FILE"), KeyFile: get("KAFKA_TLS_KEY_FILE"), ServerName: get("KAFKA_TLS_SERVER_NAME")}}
	if !cfg.TLS.Enabled && (gateway != "spiffe://astracode.local/analytics-gateway" || get("KAFKA_TLS_ENABLED") != "false") {
		return errConfig
	}
	cfg.ConsumerGroup = kafka.Group
	group, err := broker.NewConsumerGroup(cfg, zap.NewNop())
	if err != nil {
		return errConfig
	}
	defer group.Close()
	run, stop := context.WithCancel(ctx)
	defer stop()
	health, err := net.Listen("tcp", "127.0.0.1:18088")
	if err != nil {
		return errConfig
	}
	defer health.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /live", func(w http.ResponseWriter, _ *http.Request) {
		if run.Err() != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		probe, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if run.Err() != nil || !app.Consumer.Ready() || db.PingContext(probe) != nil || cache.Ping(probe).Err() != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	checks := http.Server{Handler: mux, ReadHeaderTimeout: time.Second, WriteTimeout: 2 * time.Second}
	defer checks.Close()
	done := make(chan error, 3)
	go func() { done <- checks.Serve(health) }()
	go func() { done <- app.Consumer.Run(run, group) }()
	go func() { done <- server.ServeTLS(listener, "", "") }()
	var result error
	left := 3
	select {
	case <-ctx.Done():
	case <-done:
		left--
		if ctx.Err() == nil {
			result = errConfig
		}
	}
	stop()
	drain, end := context.WithTimeout(context.Background(), 10*time.Second)
	defer end()
	probeErr := checks.Shutdown(drain)
	if server.Shutdown(drain) != nil || probeErr != nil {
		return errConfig
	}
	for ; left > 0; left-- {
		select {
		case <-done:
		case <-drain.Done():
			return errConfig
		}
	}
	return result
}

type stack struct {
	Router   *gin.Engine
	Consumer *kafka.Consumer
}
