package runtime

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	shared "go-judge-system/pkg/grpc"
	authpb "go-judge-system/pkg/pb/auth/v1"
	pb "go-judge-system/pkg/pb/contest/v1"
	privategrpc "go-judge-system/services/contest/internal/adapter/inbound/grpc"
	accounts "go-judge-system/services/contest/internal/adapter/outbound/auth"
	"go-judge-system/services/contest/internal/adapter/outbound/submission"
	"google.golang.org/grpc"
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
	"go-judge-system/pkg/contestwindow"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/middleware"
	"go-judge-system/pkg/outbox"
	outboxpg "go-judge-system/pkg/outbox/postgres"
	inbound "go-judge-system/services/contest/internal/adapter/inbound/http"
	judged "go-judge-system/services/contest/internal/adapter/inbound/kafka"
	"go-judge-system/services/contest/internal/adapter/outbound/postgres"
	"go-judge-system/services/contest/internal/application"
	"log"
)

type Config struct {
	DatabaseURL, HTTPAddr, RedisURL string
	TrustedGateways                 []netip.Prefix
	KafkaBrokers                    []string
	reminder                        *reminderConfig
}
type Dependencies struct {
	Problem           application.ProblemReservations
	Submissions       application.SubmissionReconciler
	RatingEligibility application.RatingEligibilitySource
	RatingVisibility  application.RatingProfileVisibility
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
	if !contestwindow.LocalDemo && (os.Getenv("CONTEST_LOCAL_UNSUPPORTED_F22_AND_DQ") != "" || os.Getenv("CONTEST_LOCAL_REMINDER_FACTS") != "") {
		return errors.New("local Contest options require the contestdemo build")
	}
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
		return errors.New("contest_db requires Goose schema2 before startup")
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
	if addr := os.Getenv("CONTEST_STATEMENT_LISTEN"); addr != "" {
		stop, err := shared.ServeWorkload(addr, os.Getenv("CONTEST_PROBLEM_TLS_DIR"), map[string]string{pb.AdmissionAuthority_Admit_FullMethodName: os.Getenv("CONTEST_SUBMISSION_URI"), pb.AdmissionAuthority_Verify_FullMethodName: os.Getenv("STATEMENT_PROBLEM_URI"), pb.StatementAuthority_Authorize_FullMethodName: os.Getenv("STATEMENT_PROBLEM_URI")}, func(reg grpc.ServiceRegistrar) {
			pb.RegisterAdmissionAuthorityServer(reg, &privategrpc.Admissions{Authority: application.NewAdmissions(store)})
			pb.RegisterStatementAuthorityServer(reg, &privategrpc.Statements{Authority: application.NewStatements(store)})
		})
		if err != nil {
			return err
		}
		defer stop()
	}
	if addr := os.Getenv("CONTEST_SUBMISSION_ADDRESS"); addr != "" {
		conn, err := shared.DialWorkload(addr, os.Getenv("CONTEST_PROBLEM_TLS_DIR"))
		if err != nil {
			return err
		}
		defer conn.Close()
		deps.Submissions = submission.Client{RPC: pb.NewSubmissionAuthorityClient(conn)}
	}
	if addr := os.Getenv("CONTEST_RATING_AUTH_ADDRESS"); addr != "" {
		conn, err := shared.DialWorkload(addr, os.Getenv("CONTEST_PROBLEM_TLS_DIR"))
		if err != nil {
			return err
		}
		defer conn.Close()
		reader := accounts.Accounts{Client: authpb.NewRatingAccountsClient(conn)}
		deps.RatingVisibility = reader
		if os.Getenv("CONTEST_LOCAL_UNSUPPORTED_F22_AND_DQ") == "true" {
			start, e := time.Parse(time.RFC3339, os.Getenv("CONTEST_POLICY_START"))
			if e != nil {
				return errors.New("missing release boundary")
			}
			end, e := time.Parse(time.RFC3339, os.Getenv("CONTEST_POLICY_END"))
			if e != nil || !end.After(start) {
				return errors.New("invalid release interval")
			}
			release := application.UnsupportedRelease{Start: start, End: end}
			deps.RatingEligibility = application.NewEligibilityProvider(reader, application.NewDisqualifications(store, release), release, application.UnsupportedFlags{Release: release})
		}
	}
	var ratings *application.Ratings
	if deps.RatingEligibility != nil {
		if _, err := store.DueRatings(startup, application.RatingCursor{}, 1); err != nil {
			return errors.New("rating schema requires coordinated owning migration before activation")
		}
		ratings = application.NewRatings(store, newID, deps.RatingEligibility)
	}
	services := initializeServices(store, newID, deps)
	results := services.Results
	services.Queries.WithSubmissionAvailability(deps.Submissions != nil && deps.Problem != nil &&
		len(c.KafkaBrokers) > 0 && os.Getenv("CONTEST_STATEMENT_LISTEN") != "" && os.Getenv("CONTEST_SUBMISSION_URI") != "")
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
	httpLog := logger.NewLogger(config.LoggerConfig{Service: "contest-service", Level: "info"}, gin.Mode())
	defer func() { _ = httpLog.Sync() }()
	registry := metrics.New("contest-service")
	router := inbound.NewRouterWithMetrics(services, authenticate, func(ctx context.Context) error { return postgres.VerifySchema(ctx, db) }, httpLog, registry)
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
	go func() { defer wg.Done(); finalizeLoop(workCtx, store, results, ratings) }()
	if contestwindow.LocalDemo && os.Getenv("CONTEST_LOCAL_REMINDER_FACTS") == "true" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			scheduler := application.NewScheduler(store, newID)
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			var cursor application.ReminderCandidate
			for {
				select {
				case <-workCtx.Done():
					return
				case <-ticker.C:
					batch, cancel := context.WithTimeout(workCtx, 2*time.Second)
					next, err := scheduler.Sweep(batch, store, cursor)
					cancel()
					cursor = next
					if err != nil && workCtx.Err() == nil {
						log.Print("Contest reminder publication sweep incomplete")
					}
				}
			}
		}()
	}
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

func finalizeLoop(ctx context.Context, store *postgres.Store, results *application.Results, ratings *application.Ratings) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var cursor application.RatingCursor
	log := logger.NewLogger(config.LoggerConfig{Service: "contest-service", Version: "dev", Level: "info"}, "release")
	defer func() { _ = log.Sync() }()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			query, cancel := context.WithTimeout(ctx, 2*time.Second)
			ids, err := store.DueFinalizations(query, 20)
			cancel()
			if err == nil {
				for _, id := range ids {
					if ctx.Err() != nil {
						return
					}
					_, _ = results.Finalize(ctx, id)
				}
			}
			if ratings != nil {
				ratingTick(ctx, &cursor, store.DueRatings, ratings.Apply, log)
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
