package mail

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type smtpPausedResponse struct {
	outcome outbound.MailOutcome
	err     error
}

// A completed attempt or failed relay cannot become ready later. Observe both
// during the existing three-second startup bound, without printing dependency
// errors, protocol commands, addresses or message contents.
func smtpWaitPausedRelay(ctx context.Context, reached <-chan struct{}, relay <-chan smtpRelayResult, returned <-chan smtpPausedResponse) error {
	started := time.Now()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	completion := func(got smtpPausedResponse) error {
		return fmt.Errorf("attempt returned before relay readiness: outcome=%s cleanup_joined=%t error=%s caller=%s elapsed=%s",
			got.outcome.Outcome, got.outcome.CleanupJoined, smtpReadinessErrorCategory(got.err), smtpReadinessErrorCategory(ctx.Err()), time.Since(started))
	}
	// Prefer evidence of a finished attempt even if readiness is also buffered.
	select {
	case got := <-returned:
		return completion(got)
	default:
	}
	select {
	case <-reached:
		select {
		case got := <-returned:
			return completion(got)
		default:
			return nil
		}
	case got := <-returned:
		return completion(got)
	case report := <-relay:
		return fmt.Errorf("relay ended before readiness: failed=%t commands=%d caller=%s elapsed=%s",
			report.err != nil, len(report.commands), smtpReadinessErrorCategory(ctx.Err()), time.Since(started))
	case <-deadline.C:
		return fmt.Errorf("child never reached relay: caller=%s elapsed=%s", smtpReadinessErrorCategory(ctx.Err()), time.Since(started))
	}
}

func smtpReadinessErrorCategory(err error) string {
	switch {
	case err == nil:
		return "none"
	case errors.Is(err, domain.ErrDeadline), errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, domain.ErrUnavailable):
		return "unavailable"
	case errors.Is(err, domain.ErrUnapproved):
		return "unapproved"
	default:
		return "unexpected"
	}
}

func TestSMTPPausedReadinessReportsEarlyReturn(t *testing.T) {
	for _, tc := range []struct {
		name, category string
		delayedLaunch  bool
		wantErr        error
	}{
		{"failed_launch", "unavailable", false, domain.ErrUnavailable},
		{"expired_before_launch", "deadline", true, domain.ErrDeadline},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port, reached, relay := smtpTestRelay(t, "250 accepted", "221 bye", "data")
			cfg := smtpTestConfig(filepath.Join(t.TempDir(), "nonexistent-smtp-attempt"), port)
			cfg.Timeout = 10 * time.Second
			adapter, err := NewSMTP(cfg)
			if err != nil {
				t.Fatal("create synthetic SMTP adapter")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			returned := make(chan smtpPausedResponse, 1)
			completed := make(chan smtpPausedResponse, 1)
			go func() {
				if tc.delayedLaunch {
					// A deterministic gate models dispatch not being scheduled until
					// its existing two-second caller budget is exhausted. No sleep.
					<-ctx.Done()
				}
				got, err := adapter.SendBounded(ctx, smtpTestFence(), smtpTestMessage())
				response := smtpPausedResponse{got, err}
				returned <- response
				completed <- response
			}()
			err = smtpWaitPausedRelay(ctx, reached, relay, returned)
			if err == nil || !strings.Contains(err.Error(), "attempt returned before relay readiness") || !strings.Contains(err.Error(), "error="+tc.category) {
				t.Errorf("readiness did not expose the controlled %s completion: %v", tc.category, err)
			}
			select {
			case got := <-completed:
				if got.err != tc.wantErr || got.outcome.Outcome != entity.Indeterminate || !got.outcome.CleanupJoined {
					t.Fatal("controlled adapter completion had unexpected outcome")
				}
			case <-time.After(time.Second):
				t.Fatal("controlled dispatch goroutine did not join")
			}
			select {
			case <-reached:
				t.Fatal("failed or expired launch unexpectedly reached DATA")
			default:
			}
		})
	}
}

func TestSMTPPausedReadinessFailuresStayPrivate(t *testing.T) {
	for _, source := range []string{"attempt", "relay"} {
		t.Run(source, func(t *testing.T) {
			reached := make(chan struct{})
			relay := make(chan smtpRelayResult, 1)
			returned := make(chan smtpPausedResponse, 1)
			want := "error=unexpected"
			if source == "attempt" {
				returned <- smtpPausedResponse{err: errors.New(smtpPrivateReply)}
			} else {
				relay <- smtpRelayResult{err: errors.New(smtpPrivateReply), commands: []string{smtpPrivateReply}, body: smtpPrivateReply}
				want = "relay ended before readiness: failed=true commands=1"
			}
			err := smtpWaitPausedRelay(context.Background(), reached, relay, returned)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatal("readiness failure did not identify its source")
			}
			for _, private := range strings.Fields(smtpPrivateReply) {
				if strings.Contains(err.Error(), private) {
					t.Fatal("readiness diagnostics disclosed private dependency data")
				}
			}
		})
	}
}
