package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"go-judge-system/pkg/outbox/kafkasender"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"go-judge-system/pkg/config"
	"go-judge-system/pkg/kafka"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/outbox"
	"go-judge-system/pkg/schema"
	privategrpc "go-judge-system/services/problem/internal/adapter/outbound/grpc"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/container"

	"github.com/IBM/sarama"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	version   = "dev"
	buildTime = "unknown"
	commitSHA = "unknown"
)

const (
	moderationSenderArg  = "--moderation-outbox-sender"
	moderationFrameLimit = 1 << 20
)

// moderationBinding is supplied by trusted startup composition only after the
// owning schema and authenticated Kafka profile are enrolled.
type moderationBinding struct {
	verifyGrants  func(context.Context, *sql.DB) error
	brokerProfile config.KafkaConfig
	owner         string
	authorities   communityAuthorities
}

type problemServer struct {
	storage  outbound.TestCaseStorage
	app      *container.App
	primary  *gorm.DB
	registry *metrics.Registry
}

func newProblemServer(app *container.App, primary *gorm.DB, registry *metrics.Registry, storage outbound.TestCaseStorage) *problemServer {
	return &problemServer{storage: storage, app: app, primary: primary, registry: registry}
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--quiz-sender" {
		if kafkasender.Serve() != nil {
			os.Exit(1)
		}
		return
	}
	if err := executeProblem(os.Args[1:], os.Stdin, os.Stdout, loadCommunityModeration, kafka.ConfigureTransport); err != nil {
		// The supervised child's stdout carries frames only.
		if len(os.Args) == 1 {
			pkglogger.NewLogger(config.LoggerConfig{Service: "problem-service", Version: version}, "release").
				Error("Problem Service stopped with failure", zap.String("error_type", "runtime"))
		}
		os.Exit(1)
	}
}

func executeProblem(args []string, in io.Reader, out io.Writer, loadModeration func(*config.Config) (*moderationBinding, error), configure func(*sarama.Config, config.KafkaConfig) error) error {
	if loadModeration != nil && configure == nil {
		return errors.New("authenticated moderation sender is not enrolled")
	}
	var factory func(json.RawMessage) (outbox.Transport, error)
	if configure != nil {
		factory = func(raw json.RawMessage) (outbox.Transport, error) {
			profile, err := decodeModerationBrokerProfile(raw)
			if err != nil {
				return nil, err
			}
			brokers, client, err := configureModerationBroker(profile, configure)
			if err != nil {
				return nil, err
			}
			return outbox.NewSaramaTransport(brokers, client)
		}
	}
	return runCommand(args, in, out, factory, func() error { return runServer(loadModeration, configure) })
}

func decodeModerationBrokerProfile(raw json.RawMessage) (config.KafkaConfig, error) {
	var profile *config.KafkaConfig
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&profile); err != nil || profile == nil {
		return config.KafkaConfig{}, errors.New("invalid moderation broker profile")
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return config.KafkaConfig{}, errors.New("invalid moderation broker profile")
	}
	// The matching parent always sends this struct's canonical JSON. Comparing
	// the encoded form also rejects duplicate and case-folded keys, which Go's
	// decoder accepts even with DisallowUnknownFields enabled.
	canonical, err := json.Marshal(profile)
	if err != nil || !bytes.Equal(bytes.TrimSpace(raw), canonical) {
		return config.KafkaConfig{}, errors.New("invalid moderation broker profile")
	}
	return *profile, nil
}

// Use Codex2's shared Kafka configuration to construct verified client TLS.
// Check the resulting transport so legacy plaintext defaults cannot enable
// moderation in either the parent or the re-executed sender.
func configureModerationBroker(profile config.KafkaConfig, configure func(*sarama.Config, config.KafkaConfig) error) ([]string, *sarama.Config, error) {
	brokers := strings.Split(profile.Brokers, ",")
	for i, broker := range brokers {
		brokers[i] = strings.TrimSpace(broker)
		host, port, err := net.SplitHostPort(brokers[i])
		if err != nil || host == "" || port == "" {
			return nil, nil, errors.New("invalid moderation broker endpoints")
		}
	}
	client := sarama.NewConfig()
	client.Version = sarama.V3_7_0_0
	client.Net.DialTimeout = 5 * time.Second
	client.Net.ReadTimeout = 10 * time.Second
	client.Net.WriteTimeout = 10 * time.Second
	client.Producer.Timeout = 10 * time.Second
	if configure == nil || configure(client, profile) != nil {
		return nil, nil, errors.New("moderation broker profile validation failed")
	}
	transport := client.Net.TLS.Config
	if !client.Net.TLS.Enable || transport == nil || transport.InsecureSkipVerify ||
		transport.MinVersion < tls.VersionTLS12 || transport.RootCAs == nil || transport.ServerName == "" ||
		(len(transport.Certificates) == 0 && transport.GetClientCertificate == nil) {
		return nil, nil, errors.New("moderation requires verified Kafka workload TLS")
	}
	return brokers, client, nil
}

func runCommand(args []string, in io.Reader, out io.Writer, factory func(json.RawMessage) (outbox.Transport, error), start func() error) error {
	if len(args) == 0 {
		return start()
	}
	if len(args) != 1 || args[0] != moderationSenderArg || factory == nil {
		return errors.New("unsupported Problem Service command")
	}
	return outbox.ServeSender(in, out, moderationFrameLimit, factory)
}

func runServer(loadModeration func(*config.Config) (*moderationBinding, error), configure func(*sarama.Config, config.KafkaConfig) error) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	cfg, err := config.LoadServerConfig()
	if err != nil {
		return err
	}
	pkglogger.ConfigureIdentity(cfg, "problem-service", version)
	var moderation *moderationBinding
	if loadModeration != nil {
		moderation, err = loadModeration(cfg)
		if err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	server, err := InitializeApp(cfg)
	if err != nil {
		return err
	}

	closePractice, err := server.app.ConfigureLearning(server.primary, server.storage)
	if err != nil {
		return err
	}
	defer closePractice()
	if err := server.withReservations(ctx, func(active context.Context) error { return server.runWithDigest(active, moderation, configure) }); err != nil && err != ctx.Err() {
		return err
	}
	server.app.Logger.Info("Service shutdown completed", zap.String("event", "service.shutdown.completed"))
	return nil
}

func (s *problemServer) run(ctx context.Context, moderation *moderationBinding, configure func(*sarama.Config, config.KafkaConfig) error) (err error) {
	if moderation == nil {
		if schema.ProblemRuntimeVersion() == 14 {
			return errors.New("coding reference requires authenticated moderation")
		}
		return s.app.RunContext(ctx)
	}

	primary, err := s.primary.DB()
	if err != nil {
		return err
	}
	if err := verifyModerationGrants(ctx, primary, moderation.verifyGrants); err != nil {
		return err
	}
	if _, _, err := configureModerationBroker(moderation.brokerProfile, configure); err != nil {
		return err
	}
	accounts, err := privategrpc.NewAuthReviewAccountWithObservability(
		moderation.authorities.authAddress, moderation.authorities.authTLS, s.app.Logger, s.registry,
	)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := accounts.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	solves, err := privategrpc.NewSubmissionReviewSolveWithObservability(
		moderation.authorities.submissionAddress, moderation.authorities.submissionTLS, s.app.Logger, s.registry,
	)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := solves.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	authoring, err := container.ProvideQuizAuthoringHandler(s.primary, accounts, solves, "community-eligibility-v1", 5*time.Second)
	if err != nil {
		return err
	}

	profile, err := json.Marshal(moderation.brokerProfile)
	if err != nil {
		return errors.New("could not encode moderation broker profile")
	}

	executable, err := os.Executable()
	if err != nil {
		return err
	}
	policy := outbox.DefaultPolicy()
	sender, err := outbox.NewProcessSender(outbox.ProcessConfig{
		Path: executable, Args: []string{moderationSenderArg}, Capacity: policy.Capacity, MaxFrame: moderationFrameLimit,
		Deadline: policy.SendTimeout, Cleanup: policy.CleanupTimeout, Configuration: profile,
	})
	if err != nil {
		return err
	}
	// Run cancels and joins the relay. Close also runs on every failed bind or
	// registration after sender construction, before main can exit.
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), policy.CleanupTimeout)
		defer cancel()
		if closeErr := sender.Close(ctx); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	if err := ctx.Err(); err != nil {
		return err
	}
	producer, err := container.ProvidePrimaryCommunityProducer(s.primary, sender, moderation.owner)
	if err != nil {
		return err
	}
	reads, err := container.ProvideCommunityModeratorReadHandler(s.primary)
	if err != nil {
		return err
	}
	if err := s.app.Router.RegisterCommunityModeratorReadRoutes(reads); err != nil {
		return err
	}
	history, err := container.ProvideDecisionHistoryHandler(s.primary)
	if err != nil {
		return err
	}
	if err := s.app.Router.RegisterDecisionHistoryRoute(history); err != nil {
		return err
	}
	if err := s.app.Router.RegisterQuizAuthoringRoutes(authoring); err != nil {
		return err
	}
	if schema.ProblemRuntimeVersion() == 14 {
		coding, err := container.ProvideCodingHandler(s.primary, s.storage, accounts, solves)
		if err != nil {
			return err
		}
		if err = s.app.Router.RegisterCodingRoutes(coding); err != nil {
			return err
		}
	}
	if err := s.app.RegisterCommunityProducer(producer); err != nil {
		return err
	}
	return s.app.RunContext(ctx)
}

func verifyModerationGrants(parent context.Context, primary *sql.DB, verify func(context.Context, *sql.DB) error) error {
	if primary == nil || verify == nil {
		return errors.New("moderation runtime grants are not enrolled")
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	var writable bool
	if err := primary.QueryRowContext(ctx, `SELECT NOT pg_is_in_recovery() AND current_setting('transaction_read_only') = 'off'`).Scan(&writable); err != nil || !writable {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("moderation requires the writable Problem primary")
	}
	return verify(ctx, primary)
}
