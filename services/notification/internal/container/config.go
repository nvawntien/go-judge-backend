// Package container owns disabled Foundation composition; no business workers are registered.
package container

import (
	"errors"
	"time"
)

type Config struct {
	Inbox, Moderation, Digest, Realtime, Email, Reminders bool
	ListenAddress                                         string
	ShutdownTimeout                                       time.Duration
}

func DefaultConfig() Config {
	return Config{ListenAddress: "127.0.0.1:8084", ShutdownTimeout: 5 * time.Second}
}
func (c Config) Validate() error {
	if c.Inbox || c.Moderation || c.Digest || c.Realtime || c.Email || c.Reminders {
		return errors.New("Foundation business capabilities must remain disabled")
	}
	if c.ListenAddress != "127.0.0.1:8084" || c.ShutdownTimeout <= 0 || c.ShutdownTimeout > 5*time.Second {
		return errors.New("invalid bounded Foundation listener/shutdown")
	}
	return nil
}
