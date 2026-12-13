package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// SMTP starts the trusted smtp-attempt executable once and waits for it to exit.
// Credentials and message content travel only over stdin, never argv/environment.
// NewSMTP alone does not prove deployment-wide fencing or authorize activation.
type SMTP struct{ config Config }

func NewSMTP(cfg Config) (*SMTP, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &SMTP{config: cfg}, nil
}
func (s *SMTP) SendBounded(ctx context.Context, fence entity.Fence, message outbound.TransientMessage) (outbound.MailOutcome, error) {
	uncertain := outbound.MailOutcome{Outcome: entity.Indeterminate, CleanupJoined: true}
	if s == nil || s.config.validate() != nil || fence.DeliveryID == uuid.Nil || fence.AttemptID == uuid.Nil || fence.OwnerID == uuid.Nil || fence.Generation <= 0 || !bareMailbox(message.To) || strings.ContainsAny(message.Subject, "\r\n\x00") {
		return uncertain, domain.ErrUnapproved
	}
	deadline := time.Now().Add(s.config.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if ctx.Err() != nil || !time.Now().Before(deadline) {
		return uncertain, domain.ErrDeadline
	}
	// Stop I/O before the exclusive caller/configured bound so kill, pipe drain,
	// process reap and durable outcome recording retain a cleanup reservation.
	cleanupReserve := min(time.Second, time.Until(deadline)/10)
	if cleanupReserve <= 0 {
		return uncertain, domain.ErrDeadline
	}
	executionDeadline := deadline.Add(-cleanupReserve)
	request := attemptRequest{Config: s.config, Fence: fence, Message: message, Deadline: executionDeadline, SupervisorPID: os.Getpid()}
	payload, err := json.Marshal(request)
	if err != nil || len(payload) > maxRequestBytes {
		return uncertain, domain.ErrUnapproved
	}
	operation, cancel := context.WithDeadline(ctx, executionDeadline)
	defer cancel()
	cmd := exec.CommandContext(operation, s.config.HelperPath)
	cmd.Env = []string{"TZ=UTC"}
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stderr = io.Discard
	var output boundedOutput
	cmd.Stdout = &output
	// The dedicated helper does not fork. Kill its entire process group on
	// cancellation and join Wait before returning or exposing retryable evidence.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = cleanupReserve
	runErr := cmd.Run()
	if output.overflow {
		return uncertain, domain.ErrUnavailable
	}
	var result attemptResult
	decoder := json.NewDecoder(bytes.NewReader(output.data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&result) != nil || decoder.Decode(new(any)) != io.EOF || !result.Outcome.ValidFor(entity.Email) || result.Outcome == entity.NotStarted {
		return uncertain, domain.ErrUnavailable
	}
	// A positive DATA result survives later cleanup failure. Every other abnormal
	// process exit is uncertain, even if partial output claimed a safe rejection.
	if runErr != nil && result.Outcome != entity.RelayAccepted {
		return uncertain, domain.ErrUnavailable
	}
	outcome := outbound.MailOutcome{Outcome: result.Outcome, CleanupJoined: true}
	if runErr != nil || result.Failed {
		return outcome, domain.ErrUnavailable
	}
	return outcome, nil
}

type boundedOutput struct {
	data     []byte
	overflow bool
}

func (w *boundedOutput) Write(p []byte) (int, error) {
	const limit = 256
	n := len(p)
	if len(w.data)+n > limit {
		w.overflow = true
	}
	remaining := limit - len(w.data)
	if len(p) > remaining {
		p = p[:remaining]
	}
	w.data = append(w.data, p...)
	return n, nil
}

var _ outbound.MailTransport = (*SMTP)(nil)
