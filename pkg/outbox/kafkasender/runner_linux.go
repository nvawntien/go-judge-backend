package kafkasender

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"github.com/google/uuid"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/outbox"
)

// ProcessRunner uses the owning executable's isolated sender command.
func ProcessRunner(store outbox.Store, cfg config.KafkaConfig, command string) (*outbox.Runner, func(), error) {
	path, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	if cfg.Brokers == "" || command == "" {
		return nil, nil, outbox.ErrInvalid
	}
	raw, err := json.Marshal(Profile{Brokers: strings.Split(cfg.Brokers, ","), TLS: cfg.TLS})
	if err != nil {
		return nil, nil, err
	}
	p := outbox.DefaultPolicy()
	sender, err := outbox.NewProcessSender(outbox.ProcessConfig{Path: path, Args: []string{command}, Capacity: p.Capacity, MaxFrame: 1 << 20, Deadline: p.SendTimeout, Cleanup: p.CleanupTimeout, Configuration: raw})
	if err != nil {
		return nil, nil, err
	}
	stop := func() {
		ctx, cancel := context.WithTimeout(context.Background(), p.CleanupTimeout)
		defer cancel()
		sender.Close(ctx)
	}
	runner, err := outbox.NewRunner(store, sender, outbox.WallClock{}, p, uuid.NewString())
	if err != nil {
		stop()
		return nil, nil, err
	}
	return runner, stop, nil
}
