package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go-judge-system/pkg/config"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/pkg/outbox"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/problem/internal/container"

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
	schemaVersion int
	verifyGrants  func(context.Context, *sql.DB) error
	brokerProfile json.RawMessage
	owner         string
}

type problemServer struct {
	app     *container.App
	primary *gorm.DB
}

func newProblemServer(app *container.App, primary *gorm.DB) *problemServer {
	return &problemServer{app: app, primary: primary}
}

func provideProblemSchemaVersion(moderation *moderationBinding) (container.ProblemSchemaVersion, error) {
	if moderation == nil {
		return schema.ProblemVersion, nil
	}
	if moderation.schemaVersion <= schema.ProblemVersion || moderation.verifyGrants == nil {
		return 0, errors.New("moderation schema and grants are not enrolled")
	}
	return container.ProblemSchemaVersion(moderation.schemaVersion), nil
}

func main() {
	if err := executeProblem(os.Args[1:], os.Stdin, os.Stdout, nil, nil); err != nil {
		pkglogger.NewLogger(config.LoggerConfig{Service: "problem-service", Version: version}, "release").
			Error("Problem Service stopped with failure", zap.String("error_type", "runtime"))
		os.Exit(1)
	}
}

func executeProblem(args []string, in io.Reader, out io.Writer, loadModeration func(*config.Config) (*moderationBinding, error), factory func(json.RawMessage) (outbox.Transport, error)) error {
	// The factory and binding are supplied together when the owning authenticated
	// profile and schema are enrolled. Legacy startup uses no moderation binding.
	if loadModeration != nil && factory == nil {
		return errors.New("authenticated moderation sender is not enrolled")
	}
	return runCommand(args, in, out, factory, func() error { return runServer(loadModeration) })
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

func runServer(loadModeration func(*config.Config) (*moderationBinding, error)) error {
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
	server, err := InitializeApp(cfg, moderation)
	if err != nil {
		return err
	}

	if err := server.run(ctx, moderation); err != nil && err != ctx.Err() {
		return err
	}
	server.app.Logger.Info("Service shutdown completed", zap.String("event", "service.shutdown.completed"))
	return nil
}

func (s *problemServer) run(ctx context.Context, moderation *moderationBinding) (err error) {
	if moderation == nil {
		return s.app.RunContext(ctx)
	}

	primary, err := s.primary.DB()
	if err != nil {
		return err
	}
	if err := verifyModerationGrants(ctx, primary, moderation.verifyGrants); err != nil {
		return err
	}
	profile := bytes.TrimSpace(moderation.brokerProfile)
	if len(profile) == 0 || profile[0] != '{' || !json.Valid(profile) || moderation.owner == "" {
		return errors.New("moderation broker profile or worker identity is missing")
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
		err = errors.Join(err, sender.Close(ctx))
	}()

	if err := ctx.Err(); err != nil {
		return err
	}
	producer, err := container.ProvidePrimaryCommunityProducer(s.primary, sender, moderation.owner)
	if err != nil {
		return err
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
