package container

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	rpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/middleware"
	"go-judge-system/pkg/outbox/kafkasender"
	pb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/pkg/rankings/directory"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/discussion/internal/adapter/outbound/postgres"
)

const schemaVersion = 1

var errConfig = errors.New("discussion configuration unavailable")

func Run(ctx context.Context, get func(string) string) error {
	gin.SetMode(gin.ReleaseMode)
	gateway := get("DISCUSSION_GATEWAY_URI")
	uri, err := url.Parse(gateway)
	if err != nil || uri.Scheme != "spiffe" || uri.Host == "" || uri.Path == "" || get("DISCUSSION_AUTH_ADDRESS") == "" {
		return errConfig
	}
	conf, err := pgx.ParseConfig(get("DISCUSSION_DATABASE_URL"))
	if err != nil || conf.Database != "discussion_db" || len(conf.Fallbacks) > 0 || conf.TLSConfig == nil || conf.TLSConfig.InsecureSkipVerify || conf.TLSConfig.ServerName == "" {
		return errConfig
	}
	conf.ConnectTimeout = 2 * time.Second
	db := stdlib.OpenDB(*conf)
	defer db.Close()
	db.SetMaxOpenConns(8)
	startup, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if schema.VerifyVersion(startup, db, "discussion_db", schemaVersion) != nil {
		return errConfig
	}
	store, err := postgres.New(db)
	if err != nil {
		return errConfig
	}
	options, err := redis.ParseURL(get("DISCUSSION_REDIS_URL"))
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
	tlsConfig, err := rpc.WorkloadTLS(get("DISCUSSION_SERVER_TLS_DIR"), true)
	if err != nil {
		return errConfig
	}
	tlsConfig.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 || len(state.PeerCertificates[0].URIs) != 1 || state.PeerCertificates[0].URIs[0].String() != gateway {
			return errConfig
		}
		return nil
	}
	conn, err := rpc.DialWorkload(get("DISCUSSION_AUTH_ADDRESS"), get("DISCUSSION_CLIENT_TLS_DIR"))
	if err != nil {
		return errConfig
	}
	defer conn.Close()
	lookup := directory.Lookup(pb.NewRankingDirectoryClient(conn).DiscussionHandles)
	gate := middleware.VerifiedGatewayClaims(gateway, auth.NewRedisLogoutAllIATStore(cache, config.JWTConfig{}), time.Now)
	router := initialize(store, lookup, gate, time.Now)
	server := http.Server{Handler: router, TLSConfig: tlsConfig, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0)}
	listener, err := net.Listen("tcp", ":8087")
	if err != nil {
		return errConfig
	}
	defer listener.Close()
	cfg := config.KafkaConfig{Brokers: get("KAFKA_BROKERS"), TLS: config.KafkaTLSConfig{Enabled: get("KAFKA_TLS_ENABLED") == "true", CAFile: get("KAFKA_TLS_CA_FILE"), CertFile: get("KAFKA_TLS_CERT_FILE"), KeyFile: get("KAFKA_TLS_KEY_FILE"), ServerName: get("KAFKA_TLS_SERVER_NAME")}}
	if !cfg.TLS.Enabled && (gateway != "spiffe://astracode.local/discussion-gateway" || get("KAFKA_TLS_ENABLED") != "false") {
		return errConfig
	}
	runner, closeSender, err := kafkasender.ProcessRunner(store.Publications(), cfg, "--discussion-sender")
	if err != nil {
		return errConfig
	}
	defer closeSender()
	run, stop := context.WithCancel(ctx)
	defer stop()
	health, err := net.Listen("tcp", "127.0.0.1:18087")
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
		if run.Err() != nil || db.PingContext(probe) != nil || cache.Ping(probe).Err() != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	checks := http.Server{Handler: mux, ReadHeaderTimeout: time.Second, WriteTimeout: 2 * time.Second}
	defer checks.Close()
	done := make(chan error, 3)
	go func() { done <- checks.Serve(health) }()
	go func() { done <- runner.Run(run) }()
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
