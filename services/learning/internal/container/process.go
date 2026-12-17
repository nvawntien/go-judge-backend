package container

import (
	authpb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/pkg/rankings/directory"

	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/IBM/sarama"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	rpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/kafka"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	pb "go-judge-system/pkg/pb/learning/v1"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/learning/internal/adapter/outbound/catalog"
	"go-judge-system/services/learning/internal/adapter/outbound/persistence/postgres"
)

// ProcessConfig has no schema default. Codex1 allocation must precede deployment.
type ProcessConfig struct {
	RankingAuth, PracticeTLS, Submission, Quiz string
	Kafka                                      config.KafkaConfig
	Server                                     Config
	DatabaseURL, RedisURL, HealthAddr          string
	CertificateFile, KeyFile, ClientCAFile     string
}

func LoadProcessConfig(getenv func(string) string) (ProcessConfig, error) {
	var c ProcessConfig
	c.RankingAuth = getenv("LEARNING_RANKING_AUTH_ADDRESS")
	fields := map[string]*string{
		"LEARNING_DATABASE_URL": &c.DatabaseURL, "LEARNING_REDIS_URL": &c.RedisURL,
		"LEARNING_LISTEN_ADDR": &c.Server.Addr, "LEARNING_HEALTH_ADDR": &c.HealthAddr,
		"LEARNING_GATEWAY_URI": &c.Server.GatewayURI, "LEARNING_TLS_CERT_FILE": &c.CertificateFile,
		"LEARNING_TLS_KEY_FILE": &c.KeyFile, "LEARNING_CLIENT_CA_FILE": &c.ClientCAFile,
	}
	for name, dst := range fields {
		*dst = getenv(name)
		if *dst == "" {
			return ProcessConfig{}, fmt.Errorf("%s is required", name)
		}
	}
	raw := getenv("LEARNING_SCHEMA_VERSION")
	version, err := strconv.Atoi(raw)
	if err != nil || (version != 1 && version != 2 && version != 3 && version != 4) || strconv.Itoa(version) != raw {
		return ProcessConfig{}, errors.New("allocated LEARNING_SCHEMA_VERSION is required")
	}
	c.Server.ExpectedSchemaVersion = version
	if version >= 2 {
		c.PracticeTLS = getenv("LEARNING_PRACTICE_TLS_DIR")
		c.Submission = getenv("LEARNING_SUBMISSION_HISTORY")
		c.Quiz = getenv("LEARNING_QUIZ_HISTORY")
		c.Kafka = config.KafkaConfig{Brokers: getenv("KAFKA_BROKERS"), ConsumerGroup: "learning-practice-v1", TLS: config.KafkaTLSConfig{
			CAFile: getenv("KAFKA_TLS_CA_FILE"), CertFile: getenv("KAFKA_TLS_CERT_FILE"),
			KeyFile: getenv("KAFKA_TLS_KEY_FILE"), ServerName: getenv("KAFKA_TLS_SERVER_NAME"),
		}}
		switch getenv("KAFKA_TLS_ENABLED") {
		case "true":
			c.Kafka.TLS.Enabled = true
		case "", "false":
			if c.Server.GatewayURI != "spiffe://astracode.local/gateway" {
				return ProcessConfig{}, errors.New("managed Learning requires Kafka mTLS")
			}
		default:
			return ProcessConfig{}, errors.New("invalid Kafka TLS selection")
		}
		if err := kafka.ConfigureTransport(sarama.NewConfig(), c.Kafka); err != nil {
			return ProcessConfig{}, err
		}
		if c.PracticeTLS == "" || c.Submission == "" || c.Quiz == "" || c.Kafka.Brokers == "" {
			return ProcessConfig{}, errors.New("missing practice dependencies")
		}
	}
	if _, err = HealthURL(c.HealthAddr); err != nil {
		return ProcessConfig{}, err
	}
	if _, port, err := net.SplitHostPort(c.Server.Addr); err != nil || !validPort(port) {
		return ProcessConfig{}, errors.New("invalid LEARNING_LISTEN_ADDR")
	}
	return c, nil
}

func validPort(raw string) bool {
	p, err := strconv.Atoi(raw)
	return err == nil && p > 0 && p <= 65535
}

// HealthURL never directs the administrative probe off-host.
func HealthURL(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	ip := net.ParseIP(host)
	p, e := strconv.Atoi(port)
	if err != nil || e != nil || p < 1 || p > 65535 || ip == nil || !ip.IsLoopback() {
		return "", errors.New("LEARNING_HEALTH_ADDR must be a loopback host and port")
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(p)) + "/readyz", nil
}
func loadServerTLS(c ProcessConfig) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(c.CertificateFile, c.KeyFile)
	if err != nil {
		return nil, errors.New("Learning server TLS certificate/key unavailable")
	}
	pem, err := os.ReadFile(c.ClientCAFile)
	if err != nil {
		return nil, errors.New("Learning client CA unavailable")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("Learning client CA is invalid")
	}
	return &tls.Config{Certificates: []tls.Certificate{cert}, ClientCAs: roots, ClientAuth: tls.RequireAndVerifyClientCert, MinVersion: tls.VersionTLS12}, nil
}

// Match existing private-service database transport conventions: local fixtures
// may use loopback; remote runtime connections require verified TLS, no fallback.
func databaseConfig(dsn string) (*pgx.ConnConfig, error) {
	c, err := pgx.ParseConfig(dsn)
	if err != nil || c.Database != "learning_db" {
		return nil, errors.New("Learning requires its owning database configuration")
	}
	safeTarget := func(host string, tlsConfig *tls.Config) bool {
		local := host == "localhost"
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			local = true
		}
		return local || (tlsConfig != nil && !tlsConfig.InsecureSkipVerify && tlsConfig.ServerName != "")
	}
	if !safeTarget(c.Host, c.TLSConfig) {
		return nil, errors.New("Learning remote database requires verified TLS")
	}
	for _, fallback := range c.Fallbacks {
		if !safeTarget(fallback.Host, fallback.TLSConfig) {
			return nil, errors.New("Learning remote database fallback must verify TLS")
		}
	}
	c.ConnectTimeout = 2 * time.Second
	return c, nil
}

// Run owns the listeners and the schema-2 practice group and completion relay.
func Run(ctx context.Context, c ProcessConfig) error {
	if c.Server.ExpectedSchemaVersion <= 0 {
		return errors.New("allocated Learning schema version is required")
	}
	tlsConfig, err := loadServerTLS(c)
	if err != nil {
		return err
	}
	c.Server.TLS = tlsConfig
	if _, err = HealthURL(c.HealthAddr); err != nil {
		return err
	}
	database, err := databaseConfig(c.DatabaseURL)
	if err != nil {
		return err
	}
	db := stdlib.OpenDB(*database)
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)
	options, err := redis.ParseURL(c.RedisURL)
	if err != nil {
		return errors.New("invalid LEARNING_REDIS_URL")
	}
	options.DialTimeout = 2 * time.Second
	options.ReadTimeout = 2 * time.Second
	options.WriteTimeout = 2 * time.Second
	options.ContextTimeoutEnabled = true
	options.MaxRetries = 1
	options.PoolSize = 10
	cache := redis.NewClient(options)
	defer cache.Close()
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err = cache.Ping(startup).Err(); err != nil {
		return errors.New("Learning revocation store unavailable")
	}
	// Only reads Auth-owned records; write TTL and signing remain Auth-owned.
	revocations := auth.NewRedisLogoutAllIATStore(cache, config.JWTConfig{})
	if c.Server.Metrics == nil {
		c.Server.Metrics = metrics.New("learning-service")
	}
	if c.Server.ExpectedSchemaVersion >= 2 {
		owner, err := rpc.DialWorkload(c.Quiz, c.PracticeTLS)
		if err != nil {
			return err
		}
		defer owner.Close()
		c.Server.Catalog = catalog.Client{Owner: pb.NewPracticeCatalogClient(owner)}
	}
	if c.RankingAuth != "" {
		if c.Server.ExpectedSchemaVersion < 3 {
			return errors.New("rankings require activity")
		}
		conn, err := rpc.DialWorkload(c.RankingAuth, c.PracticeTLS)
		if err != nil {
			return err
		}
		defer conn.Close()
		c.Server.Directory = directory.Lookup(authpb.NewRankingDirectoryClient(conn).LearningHandles)
	}
	server, err := NewServer(startup, c.Server, db, revocations)
	if err != nil {
		return err
	}
	verifyRole := func(ctx context.Context) error {
		if err := postgres.VerifyRuntimeRole(ctx, db); err != nil {
			return err
		}
		if c.Server.ExpectedSchemaVersion == 4 {
			if err := postgres.VerifyDesignRole(ctx, db); err != nil {
				return err
			}
		}
		if c.Server.ExpectedSchemaVersion >= 3 {
			return postgres.VerifyActivityRole(ctx, db)
		}
		return nil
	}
	if err = verifyRole(startup); err != nil {
		return err
	}
	warm := make(chan struct{})
	ready := func(check context.Context) error {
		if c.Server.ExpectedSchemaVersion >= 2 {
			select {
			case <-warm:
			default:
				return errors.New("practice recovery pending")
			}
		}
		if err := schema.VerifyVersion(check, db, "learning_db", c.Server.ExpectedSchemaVersion); err != nil {
			return err
		}
		if err := verifyRole(check); err != nil {
			return err
		}
		return cache.Ping(check).Err()
	}
	health := &http.Server{Addr: c.HealthAddr, Handler: healthHandlerWithMetrics(ready, c.Server.Metrics), ReadHeaderTimeout: time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8 << 10}
	listen := net.ListenConfig{}
	business, err := listen.Listen(startup, "tcp", server.Addr)
	if err != nil {
		return errors.New("Learning TLS listener unavailable")
	}
	defer business.Close()
	probe, err := listen.Listen(startup, "tcp", health.Addr)
	if err != nil {
		return errors.New("Learning loopback listener unavailable")
	}
	defer probe.Close()
	if err = startup.Err(); err != nil {
		return err
	}
	cancel()
	done := make(chan error, 3)
	count := 2
	workers, shutdown := context.WithCancel(ctx)
	defer shutdown()
	if c.Server.ExpectedSchemaVersion >= 2 {
		count++
		go func() { done <- runPractice(workers, c, db, warm) }()
	}
	go func() { done <- server.ServeTLS(business, "", "") }()
	go func() { done <- health.Serve(probe) }()
	// Both owned listeners are bound and startup dependencies have passed.
	if c.Server.Logger != nil {
		pkglogger.ServiceStarted(ctx, c.Server.Logger)
	}
	var serveErr error
	received := 0
	select {
	case <-ctx.Done():
	case serveErr = <-done:
		received = 1
	}
	shutdown()
	stop, finish := context.WithTimeout(context.Background(), 5*time.Second)
	defer finish()
	if server.Shutdown(stop) != nil {
		server.Close()
	}
	if health.Shutdown(stop) != nil {
		health.Close()
	}
	for received < count {
		<-done
		received++
	}
	if ctx.Err() == nil && serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.New("Learning listener stopped unexpectedly")
	}
	return nil
}
func healthHandler(ready func(context.Context) error) http.Handler {
	return healthHandlerWithMetrics(ready, nil)
}
func healthHandlerWithMetrics(ready func(context.Context) error, registry *metrics.Registry) http.Handler {
	mux := http.NewServeMux()
	if registry != nil {
		mux.Handle("GET /metrics", registry.Handler())
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		check, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if ready(check) != nil || check.Err() != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	return mux
}
