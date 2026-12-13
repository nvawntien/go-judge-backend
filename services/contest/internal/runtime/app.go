package runtime

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/IBM/sarama"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/middleware"
	"go-judge-system/pkg/outbox"
	outboxpg "go-judge-system/pkg/outbox/postgres"
	inbound "go-judge-system/services/contest/internal/adapter/inbound/http"
	judged "go-judge-system/services/contest/internal/adapter/inbound/kafka"
	"go-judge-system/services/contest/internal/adapter/outbound/postgres"
	"go-judge-system/services/contest/internal/application"
)

type Config struct {
	DatabaseURL, HTTPAddr, RedisURL string
	TrustedGateways                 []netip.Prefix
	KafkaBrokers                    []string
	reminder                        *reminderConfig
}
type Dependencies struct {
	Problem     application.ProblemReservations
	Submissions application.SubmissionReconciler
}

func ConfigFromEnv() (Config, error) {
	c := Config{DatabaseURL: os.Getenv("CONTEST_DATABASE_URL"), HTTPAddr: os.Getenv("CONTEST_HTTP_ADDR"), RedisURL: os.Getenv("REDIS_URL")}
	if c.HTTPAddr == "" {
		c.HTTPAddr = "127.0.0.1:8085"
	}
	if c.DatabaseURL == "" {
		return c, errors.New("CONTEST_DATABASE_URL is required")
	}
	for _, raw := range strings.Split(os.Getenv("CONTEST_TRUSTED_GATEWAY_CIDRS"), ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return c, errors.New("invalid trusted gateway prefix")
		}
		c.TrustedGateways = append(c.TrustedGateways, prefix)
	}
	for _, raw := range strings.Split(os.Getenv("CONTEST_KAFKA_BROKERS"), ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(raw); err != nil {
			return c, errors.New("invalid Contest Kafka address")
		}
		c.KafkaBrokers = append(c.KafkaBrokers, raw)
	}
	if os.Getenv("CONTEST_ENABLE_REMINDERS") != "" {
		return c, errors.New("Contest Reminder integration is unavailable")
	}
	var err error
	c.reminder, err = loadReminderConfig(c.HTTPAddr, os.Getenv)
	return c, err
}

func Run(ctx context.Context, c Config, deps Dependencies) error {
	db, err := sql.Open("pgx", c.DatabaseURL)
	if err != nil {
		return errors.New("contest database configuration invalid")
	}
	defer db.Close()
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(30 * time.Minute)
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := postgres.VerifySchema(startup, db); err != nil {
		return errors.New("contest_db requires Goose schema1 before startup")
	}
	if c.reminder != nil {
		if err := postgres.VerifyWritablePrimary(startup, db); err != nil {
			return err
		}
	}
	newID := func() (string, error) { return uuid.NewString(), nil }
	publisher, err := postgres.NewPublisher(db, newID)
	if err != nil {
		return errors.New("contest publication configuration invalid")
	}
	store := postgres.NewLifecycleStore(db, publisher)
	core := application.NewCore(store, newID)
	results := application.NewResults(store, newID, deps.Submissions)
	services := inbound.Services{Queries: application.NewQueries(store, store), Management: application.NewManagement(store, core, deps.Problem), Core: core, Results: results}
	var authenticate gin.HandlerFunc
	if c.RedisURL != "" && len(c.TrustedGateways) > 0 {
		options, err := redis.ParseURL(c.RedisURL)
		if err != nil {
			return errors.New("contest session configuration invalid")
		}
		options.DialTimeout = 2 * time.Second
		options.ReadTimeout = 2 * time.Second
		options.WriteTimeout = 2 * time.Second
		client := redis.NewClient(options)
		defer client.Close()
		if client.Ping(startup).Err() != nil {
			return errors.New("contest session store unavailable")
		}
		check := middleware.NewAuthMiddleware(auth.NewRedisLogoutAllIATStore(client, config.JWTConfig{}))
		gate := inbound.TrustedGateway(c.TrustedGateways)
		authenticate = func(c *gin.Context) {
			gate(c)
			if !c.IsAborted() {
				check(c)
			}
		}
		services.ProtectedReady = true
	}
	router := inbound.NewRouter(services, authenticate, func(ctx context.Context) error { return postgres.VerifySchema(ctx, db) })
	server := &http.Server{Addr: c.HTTPAddr, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	private, err := c.reminder.bind(store, newID)
	if err != nil {
		return err
	}
	if private != nil {
		defer private.Stop()
	}
	listener, err := net.Listen("tcp", c.HTTPAddr)
	if err != nil {
		return errors.New("contest HTTP listener unavailable")
	}
	workCtx, stop := context.WithCancel(ctx)
	defer stop()
	var wg sync.WaitGroup
	serverErr := make(chan error, 1)
	wg.Add(1)
	go func() { defer wg.Done(); serverErr <- server.Serve(listener) }()
	wg.Add(1)
	go func() { defer wg.Done(); finalizeLoop(workCtx, store, results) }()
	var sender *outbox.ProcessSender
	runnerErr := make(chan error, 2)
	if len(c.KafkaBrokers) > 0 {
		executable, err := os.Executable()
		if err != nil {
			stop()
			server.Close()
			wg.Wait()
			return errors.New("contest outbox executable unavailable")
		}
		raw, _ := json.Marshal(c.KafkaBrokers)
		policy := outbox.DefaultPolicy()
		sender, err = outbox.NewProcessSender(outbox.ProcessConfig{Path: executable, Args: []string{"--outbox-send"}, Capacity: policy.Capacity, MaxFrame: 1 << 20, Deadline: policy.SendTimeout, Cleanup: policy.CleanupTimeout, Configuration: raw})
		if err != nil {
			stop()
			server.Close()
			wg.Wait()
			return errors.New("contest outbox supervisor unavailable")
		}
		registry, err := postgres.PublicationRegistry()
		if err != nil {
			stop()
			server.Close()
			wg.Wait()
			return err
		}
		queue, err := outboxpg.New(db, registry)
		if err != nil {
			stop()
			server.Close()
			wg.Wait()
			return err
		}
		runner, err := outbox.NewRunner(queue, sender, outbox.WallClock{}, policy, uuid.NewString())
		if err != nil {
			stop()
			server.Close()
			wg.Wait()
			return errors.New("contest outbox runner unavailable")
		}
		wg.Add(1)
		go func() { defer wg.Done(); runnerErr <- runner.Run(workCtx) }()
		consumerConfig := sarama.NewConfig()
		consumerConfig.Consumer.Offsets.Initial = sarama.OffsetOldest
		group, err := sarama.NewConsumerGroup(c.KafkaBrokers, "contest-standings-v1", consumerConfig)
		if err != nil {
			stop()
			server.Close()
			wg.Wait()
			return errors.New("contest judged consumer unavailable")
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer group.Close()
			handler := judged.NewConsumer(store, results)
			for workCtx.Err() == nil {
				if err := group.Consume(workCtx, []string{judged.JudgedTopic}, handler); err != nil {
					runnerErr <- err
					return
				}
			}
		}()

	}
	var privateErr chan error
	if private != nil {
		privateErr = make(chan error, 1)
		wg.Add(1)
		go func() { defer wg.Done(); privateErr <- private.Start() }()
	}
	var result error
	select {
	case <-privateErr:
		result = errPrivateReminder
	case <-ctx.Done():
	case <-serverErr:
		result = errors.New("contest HTTP server stopped")
	case <-runnerErr:
		result = errors.New("contest outbox runner stopped")
	}
	stop()
	if private != nil {
		private.Stop()
	}
	shutdown, done := context.WithTimeout(context.Background(), 8*time.Second)
	defer done()
	if server.Shutdown(shutdown) != nil {
		server.Close()
	}
	if sender != nil {
		sender.Close(shutdown)
	}
	wg.Wait()
	return result
}

func finalizeLoop(ctx context.Context, store *postgres.Store, results *application.Results) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			query, cancel := context.WithTimeout(ctx, 2*time.Second)
			ids, err := store.DueFinalizations(query, 20)
			cancel()
			if err != nil {
				continue
			}
			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}
				_, _ = results.Finalize(ctx, id)
			}
		}
	}
}

func ServeOutboxSender() error {
	return outbox.ServeSender(os.Stdin, os.Stdout, 1<<20, func(raw json.RawMessage) (outbox.Transport, error) {
		var brokers []string
		if json.Unmarshal(raw, &brokers) != nil || len(brokers) == 0 {
			return nil, outbox.ErrInvalid
		}
		c := sarama.NewConfig()
		c.Net.DialTimeout = 5 * time.Second
		c.Net.ReadTimeout = 10 * time.Second
		c.Net.WriteTimeout = 10 * time.Second
		c.Producer.Timeout = 10 * time.Second
		return outbox.NewSaramaTransport(brokers, c)
	})
}
