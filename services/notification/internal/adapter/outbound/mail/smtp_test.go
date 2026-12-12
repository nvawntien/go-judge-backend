package mail

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/port/outbound"
	emailcase "go-judge-system/services/notification/internal/application/usecase/email"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

const smtpPrivateReply = "synthetic-password recipient@example.invalid synthetic-body"

func smtpTestConfig(helper string, port int) Config {
	return Config{Host: "127.0.0.1", Port: port, Security: "none", From: "sender@example.invalid", FromName: "Fixture Sender", Timeout: 5 * time.Second, HelperPath: helper}
}
func smtpTestMessage() outbound.TransientMessage {
	return outbound.TransientMessage{To: "recipient@example.invalid", Subject: "Synthetic subject", Body: "synthetic-body\n.dot-stuffed line\n"}
}
func smtpTestFence() entity.Fence {
	return entity.Fence{DeliveryID: uuid.New(), AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 1}
}

type smtpRelayResult struct {
	commands []string
	body     string
	err      error
}

// A one-connection relay. Every path has an I/O deadline and cleanup joins the
// goroutine, including when an assertion fails before the helper connects.
func smtpTestRelay(t *testing.T, final, quit, stall string) (int, <-chan struct{}, <-chan smtpRelayResult) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	reached := make(chan struct{})
	result := make(chan smtpRelayResult, 1)
	done := make(chan struct{})
	var observers sync.WaitGroup
	var extraConnections int
	go func() {
		defer close(done)
		var report smtpRelayResult
		defer func() { result <- report }()
		c, err := ln.Accept()
		if err != nil {
			report.err = err
			return
		}
		defer c.Close()
		// Keep accepting until test cleanup so an attempted second dispatch
		// cannot hide behind the first handler having already returned.
		observers.Add(1)
		go func() {
			defer observers.Done()
			for {
				extra, err := ln.Accept()
				if err != nil {
					return
				}
				extraConnections++
				_ = extra.Close()
			}
		}()
		if err := c.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
			report.err = err
			return
		}
		r := textproto.NewReader(bufio.NewReader(c))
		write := func(reply string) bool {
			_, err := io.WriteString(c, reply+"\r\n")
			if err != nil {
				report.err = err
			}
			return err == nil
		}
		waitForClose := func() {
			close(reached)
			// EOF proves the helper closed its socket; a timeout is a test failure.
			_, err := r.ReadLine()
			if !errors.Is(err, io.EOF) {
				report.err = fmt.Errorf("stalled socket did not close with EOF: %v", err)
			}
		}
		if stall == "greeting" {
			waitForClose()
			return
		}
		if !write("220 fixture relay") {
			return
		}
		for {
			line, err := r.ReadLine()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				report.err = err
				return
			}
			report.commands = append(report.commands, line)
			switch {
			case strings.HasPrefix(line, "EHLO "), strings.HasPrefix(line, "HELO "):
				if !write("250 fixture relay") {
					return
				}
			case line == "MAIL FROM:<sender@example.invalid>", line == "RCPT TO:<recipient@example.invalid>":
				if !write("250 ok") {
					return
				}
			case line == "DATA":
				if !write("354 send message") {
					return
				}
				body, err := io.ReadAll(r.DotReader())
				if err != nil {
					report.err = err
					return
				}
				report.body = string(body)
				if stall == "data" {
					waitForClose()
					return
				}
				if final == "drop" {
					return
				}
				if !write(final) {
					return
				}
			case line == "QUIT":
				if quit != "drop" {
					write(quit)
				}
				return
			default:
				report.err = fmt.Errorf("unexpected SMTP command %q", line)
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		select {
		case <-done:
		case <-time.After(9 * time.Second):
			t.Error("relay goroutine did not exit")
		}
		observers.Wait()
		if extraConnections != 0 {
			t.Errorf("relay observed %d extra dispatch connections", extraConnections)
		}
	})
	return ln.Addr().(*net.TCPAddr).Port, reached, result
}

func smtpRelayReport(t *testing.T, result <-chan smtpRelayResult) smtpRelayResult {
	t.Helper()
	select {
	case report := <-result:
		if report.err != nil {
			t.Fatal(report.err)
		}
		return report
	case <-time.After(3 * time.Second):
		t.Fatal("helper left the relay connection open")
		return smtpRelayResult{}
	}
}

func smtpAssertOutcome(t *testing.T, got outbound.MailOutcome, err error, want entity.Outcome, wantErr bool) {
	t.Helper()
	if got.Outcome != want || !got.CleanupJoined || (err != nil) != wantErr {
		t.Fatalf("SendBounded = %+v, %v; want %s, joined=true, error=%v", got, err, want, wantErr)
	}
	if err != nil && err != domain.ErrUnavailable && err != domain.ErrDeadline && err != domain.ErrUnapproved {
		t.Fatalf("returned raw dependency error: %v", err)
	}
	if err != nil {
		for _, private := range strings.Fields(smtpPrivateReply) {
			if strings.Contains(err.Error(), private) {
				t.Fatalf("returned error contains private relay data: %v", err)
			}
		}
	}
}

func TestSMTPAdapter(t *testing.T) {
	// The parent test owns the directory so it survives all subtests. Build the
	// actual executable once, including when individual subtests are selected.
	dir := t.TempDir()
	helper := filepath.Join(dir, "smtp-attempt")
	var build sync.Once
	build.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", "build", "-o", helper, "./cmd/smtp-attempt")
		cmd.Dir = filepath.Join("..", "..", "..", "..")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build smtp-attempt: %v\n%s", err, output)
		}
	})

	t.Run("real_child_outcomes", func(t *testing.T) {
		for _, tc := range []struct {
			name, final, quit string
			want              entity.Outcome
			wantErr           bool
		}{
			{"accepted", "250 accepted", "221 bye", entity.RelayAccepted, false},
			{"accepted_quit_rejected", "250 accepted", "500 " + smtpPrivateReply, entity.RelayAccepted, true},
			{"accepted_quit_lost", "250 accepted", "drop", entity.RelayAccepted, true},
			{"lost_DATA_reply", "drop", "221 bye", entity.Indeterminate, true},
			{"transient_DATA_rejection", "451 " + smtpPrivateReply, "221 bye", entity.TransientNotAccepted, true},
			{"permanent_DATA_rejection", "550 " + smtpPrivateReply, "221 bye", entity.PermanentNotAccepted, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				port, _, result := smtpTestRelay(t, tc.final, tc.quit, "")
				adapter, err := NewSMTP(smtpTestConfig(helper, port))
				if err != nil {
					t.Fatal(err)
				}
				got, err := adapter.SendBounded(context.Background(), smtpTestFence(), smtpTestMessage())
				smtpAssertOutcome(t, got, err, tc.want, tc.wantErr)
				report := smtpRelayReport(t, result)
				for _, fragment := range []string{"From: \"Fixture Sender\" <sender@example.invalid>", "To: recipient@example.invalid", "Subject: Synthetic subject", "Content-Type: text/plain; charset=UTF-8", "\n\nsynthetic-body\n.dot-stuffed line\n"} {
					if !strings.Contains(report.body, fragment) {
						t.Errorf("message missing %q: %q", fragment, report.body)
					}
				}
				// One transaction: no retry or repeated DATA on either rejection class.
				commands := strings.Join(report.commands, "\n")
				if strings.Count(commands, "MAIL FROM:") != 1 || strings.Count(commands, "RCPT TO:") != 1 || strings.Count(commands, "DATA") != 1 {
					t.Fatalf("unexpected SMTP transaction: %q", commands)
				}
				wantQuit := tc.want == entity.RelayAccepted
				if strings.Contains(commands, "QUIT") != wantQuit {
					t.Fatalf("unexpected QUIT behavior: %q", commands)
				}
			})
		}
	})

	t.Run("cancel_stalled_child_killed_and_reaped", func(t *testing.T) {
		for _, phase := range []string{"greeting", "data"} {
			t.Run(phase, func(t *testing.T) {
				port, reached, result := smtpTestRelay(t, "250 accepted", "221 bye", phase)
				adapter, err := NewSMTP(smtpTestConfig(helper, port))
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				type response struct {
					outcome outbound.MailOutcome
					err     error
				}
				returned := make(chan response, 1)
				go func() {
					got, err := adapter.SendBounded(ctx, smtpTestFence(), smtpTestMessage())
					returned <- response{got, err}
				}()
				select {
				case <-reached:
				case <-time.After(3 * time.Second):
					t.Fatal("child did not reach stalled relay")
				}
				pid := smtpChildPID(t, helper)
				start := time.Now()
				cancel()
				select {
				case got := <-returned:
					smtpAssertOutcome(t, got.outcome, got.err, entity.Indeterminate, true)
				case <-time.After(2 * time.Second):
					t.Fatal("SendBounded did not join cancellation")
				}
				if time.Since(start) >= 2*time.Second {
					t.Fatal("cancellation exceeded bound")
				}
				smtpRelayReport(t, result)
				if pid != 0 {
					if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
						t.Fatalf("child %d still exists: %v", pid, err)
					}
					var status syscall.WaitStatus
					if _, err := syscall.Wait4(pid, &status, syscall.WNOHANG, nil); !errors.Is(err, syscall.ECHILD) {
						t.Fatalf("child %d was not reaped: %v", pid, err)
					}
				}
			})
		}
	})

	t.Run("paused_child", func(t *testing.T) { smtpTestPausedChild(t, helper) })
	t.Run("parent_SIGKILL", func(t *testing.T) { smtpTestParentDeath(t, helper) })
	t.Run("controller_composition", func(t *testing.T) { smtpTestControllerComposition(t, helper) })

	t.Run("earlier_deadline", func(t *testing.T) {
		for _, tc := range []struct {
			name               string
			caller, configured time.Duration
		}{
			{"caller", 700 * time.Millisecond, 5 * time.Second},
			{"configured", 5 * time.Second, 700 * time.Millisecond},
		} {
			t.Run(tc.name, func(t *testing.T) {
				port, reached, result := smtpTestRelay(t, "", "", "greeting")
				cfg := smtpTestConfig(helper, port)
				cfg.Timeout = tc.configured
				adapter, err := NewSMTP(cfg)
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), tc.caller)
				defer cancel()
				start := time.Now()
				got, err := adapter.SendBounded(ctx, smtpTestFence(), smtpTestMessage())
				smtpAssertOutcome(t, got, err, entity.Indeterminate, true)
				elapsed := time.Since(start)
				if elapsed < 500*time.Millisecond || elapsed > 3*time.Second {
					t.Fatalf("earlier deadline not enforced: %s", elapsed)
				}
				select {
				case <-reached:
				default:
					t.Fatal("deadline test never connected")
				}
				smtpRelayReport(t, result)
			})
		}
	})
}

// Observe only this test's real helper; avoid process-name scans or relying on
// CleanupJoined alone as evidence of kill/reap. Other platforms still test EOF.
func smtpChildPID(t *testing.T, helper string) int {
	t.Helper()
	if runtime.GOOS != "linux" {
		return 0
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		target, err := os.Readlink(filepath.Join("/proc", entry.Name(), "exe"))
		if err == nil && target == helper {
			return pid
		}
	}
	t.Fatal("connected smtp-attempt child was not observable")
	return 0
}

func TestSMTPRejectsInvalidConfig(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Config)
	}{
		{"blank_host", func(c *Config) { c.Host = "" }},
		{"host_header", func(c *Config) { c.Host = "127.0.0.1\r\nsecret" }},
		{"external_plaintext", func(c *Config) { c.Host = "smtp.example.invalid" }},
		{"plaintext_credentials", func(c *Config) { c.Username, c.Password = "synthetic-user", "synthetic-password" }},
		{"partial_credentials", func(c *Config) { c.Security, c.Username = "tls", "synthetic-user" }},
		{"tls_missing_credentials", func(c *Config) { c.Security = "tls" }},
		{"unknown_security", func(c *Config) { c.Security = "automatic" }},
		{"zero_port", func(c *Config) { c.Port = 0 }},
		{"large_port", func(c *Config) { c.Port = 65536 }},
		{"zero_timeout", func(c *Config) { c.Timeout = 0 }},
		{"excess_timeout", func(c *Config) { c.Timeout = 31 * time.Second }},
		{"relative_helper", func(c *Config) { c.HelperPath = "smtp-attempt" }},
		{"sender_display_address", func(c *Config) { c.From = "Sender <sender@example.invalid>" }},
		{"sender_header", func(c *Config) { c.From = "sender@example.invalid\r\nBcc: recipient@example.invalid" }},
		{"sender_name_header", func(c *Config) { c.FromName = "Sender\nBcc: recipient@example.invalid" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := smtpTestConfig(filepath.Join(t.TempDir(), "unused-helper"), 1)
			tc.mutate(&cfg)
			adapter, err := NewSMTP(cfg)
			if adapter != nil || err != domain.ErrUnapproved {
				t.Fatalf("NewSMTP = %v, %v", adapter, err)
			}
		})
	}
}

func TestSMTPRejectsInvalidMessageAndFenceBeforeLaunch(t *testing.T) {
	// A nonexistent helper distinguishes preflight rejection from child startup.
	cfg := smtpTestConfig(filepath.Join(t.TempDir(), "must-not-launch"), 1)
	adapter, err := NewSMTP(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*entity.Fence, *outbound.TransientMessage)
	}{
		{"recipient_header", func(_ *entity.Fence, m *outbound.TransientMessage) { m.To += "\r\nBcc: other@example.invalid" }},
		{"recipient_display_address", func(_ *entity.Fence, m *outbound.TransientMessage) { m.To = "Recipient <recipient@example.invalid>" }},
		{"subject_header", func(_ *entity.Fence, m *outbound.TransientMessage) { m.Subject += "\nBcc: other@example.invalid" }},
		{"subject_nul", func(_ *entity.Fence, m *outbound.TransientMessage) { m.Subject += "\x00" }},
		{"delivery_missing", func(f *entity.Fence, _ *outbound.TransientMessage) { f.DeliveryID = uuid.Nil }},
		{"attempt_missing", func(f *entity.Fence, _ *outbound.TransientMessage) { f.AttemptID = uuid.Nil }},
		{"owner_missing", func(f *entity.Fence, _ *outbound.TransientMessage) { f.OwnerID = uuid.Nil }},
		{"generation_missing", func(f *entity.Fence, _ *outbound.TransientMessage) { f.Generation = 0 }},
		{"oversized_request", func(_ *entity.Fence, m *outbound.TransientMessage) { m.Body = strings.Repeat("x", maxRequestBytes) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fence, message := smtpTestFence(), smtpTestMessage()
			tc.mutate(&fence, &message)
			got, err := adapter.SendBounded(context.Background(), fence, message)
			smtpAssertOutcome(t, got, err, entity.Indeterminate, true)
			if err != domain.ErrUnapproved {
				t.Fatalf("preflight reached helper: %v", err)
			}
		})
	}
	t.Run("already_cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		got, err := adapter.SendBounded(ctx, smtpTestFence(), smtpTestMessage())
		smtpAssertOutcome(t, got, err, entity.Indeterminate, true)
		if err != domain.ErrDeadline {
			t.Fatalf("cancelled caller reached helper: %v", err)
		}
	})
	t.Run("already_expired", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		got, err := adapter.SendBounded(ctx, smtpTestFence(), smtpTestMessage())
		smtpAssertOutcome(t, got, err, entity.Indeterminate, true)
		if err != domain.ErrDeadline {
			t.Fatalf("expired caller reached helper: %v", err)
		}
	})
}

func TestSMTPLoadConfig(t *testing.T) {
	env := map[string]string{
		"NOTIFICATION_SMTP_HOST": "smtp.example.invalid", "NOTIFICATION_SMTP_PORT": "465",
		"NOTIFICATION_SMTP_SECURITY": "tls", "NOTIFICATION_SMTP_USERNAME": "synthetic-user",
		"NOTIFICATION_SMTP_PASSWORD": "synthetic-password", "NOTIFICATION_SMTP_FROM": "sender@example.invalid",
		"NOTIFICATION_SMTP_FROM_NAME": "Fixture Sender", "NOTIFICATION_SMTP_TIMEOUT": "3s",
		"NOTIFICATION_SMTP_HELPER_PATH": filepath.Join(t.TempDir(), "smtp-attempt"),
	}
	cfg, err := LoadConfig(func(key string) string { return env[key] })
	want := Config{Host: env["NOTIFICATION_SMTP_HOST"], Port: 465, Security: "tls", Username: "synthetic-user", Password: "synthetic-password", From: "sender@example.invalid", FromName: "Fixture Sender", Timeout: 3 * time.Second, HelperPath: env["NOTIFICATION_SMTP_HELPER_PATH"]}
	if err != nil || cfg != want {
		t.Fatal("Notification SMTP environment mapping did not round-trip")
	}
	for _, mode := range []string{"tls", "starttls"} {
		cfg.Security = mode
		if _, err := NewSMTP(cfg); err != nil {
			t.Fatalf("valid %s config rejected: %v", mode, err)
		}
	}
	if _, err := LoadConfig(nil); err != domain.ErrUnapproved {
		t.Fatalf("nil getenv: %v", err)
	}
	for _, key := range []string{"NOTIFICATION_SMTP_PORT", "NOTIFICATION_SMTP_TIMEOUT", "NOTIFICATION_SMTP_PASSWORD", "NOTIFICATION_SMTP_HELPER_PATH"} {
		t.Run("missing_"+key, func(t *testing.T) {
			_, err := LoadConfig(func(k string) string {
				if k == key {
					return ""
				}
				return env[k]
			})
			if err != domain.ErrUnapproved {
				t.Fatalf("incomplete config: %v", err)
			}
		})
	}
}

func smtpTestPausedChild(t *testing.T, helper string) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux /proc process-state evidence")
	}
	for _, phase := range []string{"greeting", "data"} {
		for _, termination := range []string{"cancel", "deadline"} {
			t.Run(phase+"_"+termination, func(t *testing.T) {
				port, reached, relay := smtpTestRelay(t, "250 accepted", "221 bye", phase)
				cfg := smtpTestConfig(helper, port)
				cfg.Timeout = 10 * time.Second
				adapter, err := NewSMTP(cfg)
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithCancel(context.Background())
				if termination == "deadline" {
					cancel()
					ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
				}
				defer cancel()
				type response struct {
					outcome outbound.MailOutcome
					err     error
				}
				returned := make(chan response, 1)
				go func() {
					got, err := adapter.SendBounded(ctx, smtpTestFence(), smtpTestMessage())
					returned <- response{got, err}
				}()
				select {
				case <-reached:
				case <-time.After(3 * time.Second):
					t.Fatal("child never reached relay")
				}
				pid := smtpChildPID(t, helper)
				// Also contain the deliberately stopped child if an assertion aborts.
				defer func() { _ = syscall.Kill(pid, syscall.SIGKILL) }()
				if err := syscall.Kill(pid, syscall.SIGSTOP); err != nil {
					t.Fatal(err)
				}
				smtpWaitProcessState(t, pid, func(state string) bool { return state == "T" }, "stopped")
				select {
				case <-returned:
					t.Fatal("attempt returned before parent cancellation/deadline")
				default:
				}
				if termination == "cancel" {
					cancel()
				}
				select {
				case got := <-returned:
					smtpAssertOutcome(t, got.outcome, got.err, entity.Indeterminate, true)
				case <-time.After(3 * time.Second):
					t.Fatal("paused child prevented bounded parent return")
				}
				report := smtpRelayReport(t, relay)
				wantDATA := 0
				if phase == "data" {
					wantDATA = 1
				}
				if strings.Count(strings.Join(report.commands, "\n"), "DATA") != wantDATA {
					t.Fatalf("unexpected DATA count: %q", report.commands)
				}
				if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
					t.Fatalf("stale child survived: %v", err)
				}
				var status syscall.WaitStatus
				if _, err := syscall.Wait4(pid, &status, syscall.WNOHANG, nil); !errors.Is(err, syscall.ECHILD) {
					t.Fatalf("paused child not reaped: %v", err)
				}
				// The relay remains listening until cleanup and rejects/counts any second
				// connection, so a surviving sender or internal retry cannot pass unnoticed.
			})
		}
	}
}

func smtpWaitProcessState(t *testing.T, pid int, matches func(string) bool, description string) {
	t.Helper()
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
		state := ""
		if smtpProcessStatusGone(err) {
			state = "gone"
		} else if err != nil {
			t.Fatal(err)
		} else {
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "State:") {
					fields := strings.Fields(line)
					if len(fields) >= 2 {
						state = fields[1]
					}
					break
				}
			}
		}
		if matches(state) {
			return
		}
		select {
		case <-deadline.C:
			t.Fatalf("child %d did not become %s; last state=%q", pid, description, state)
		case <-tick.C:
		}
	}
}

// This double models one already claimed attempt in memory. It is controller
// composition evidence only, not SQL persistence, transaction or crash acceptance.
type smtpDeliveryStore struct {
	mu               sync.Mutex
	decision         entity.ReminderDecision
	launched         bool
	launches, writes int
	outcome          *entity.OutcomeEvidence
}

var _ outbound.DeliveryStore = (*smtpDeliveryStore)(nil)

func (*smtpDeliveryStore) Claim(context.Context, uuid.UUID, time.Time) (entity.Fence, error) {
	return entity.Fence{}, domain.ErrUnapproved
}
func (*smtpDeliveryStore) RenewCAS(context.Context, entity.Fence, time.Time) error {
	return domain.ErrUnapproved
}
func (s *smtpDeliveryStore) StoreDecisionCAS(ctx context.Context, f entity.Fence, d entity.ReminderDecision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if f != s.decision.Binding.Fence {
		return domain.ErrStaleFence
	}
	if !emailcase.EqualDecision(s.decision, d) {
		return domain.ErrConflict
	}
	return nil
}
func (s *smtpDeliveryStore) BeginLaunchCAS(ctx context.Context, f entity.Fence, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if f != s.decision.Binding.Fence {
		return domain.ErrStaleFence
	}
	if s.launched || s.outcome != nil {
		return domain.ErrConflict
	}
	s.launched = true
	s.launches++
	return nil
}
func (s *smtpDeliveryStore) RecordOutcomeCAS(ctx context.Context, f entity.Fence, e entity.OutcomeEvidence) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if f != s.decision.Binding.Fence {
		return domain.ErrStaleFence
	}
	if !s.launched || s.outcome != nil {
		return domain.ErrConflict
	}
	if err := emailcase.ValidateEvidence(s.decision, e); err != nil {
		return err
	}
	copy := e
	s.outcome = &copy
	s.writes++
	return nil
}
func (s *smtpDeliveryStore) RecoverPrimary(ctx context.Context, f entity.Fence) (entity.AttemptState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return entity.AttemptState{}, ctx.Err()
	}
	if f != s.decision.Binding.Fence {
		return entity.AttemptState{}, domain.ErrStaleFence
	}
	state := entity.AttemptState{Decision: s.decision}
	if s.outcome != nil {
		copy := *s.outcome
		state.Outcome = &copy
	}
	return state, nil
}
func (*smtpDeliveryStore) ScheduleKnownSafeRetry(context.Context, entity.Fence, time.Time) error {
	return domain.ErrConflict
}

type smtpWallClock struct{}

func (smtpWallClock) Now() time.Time { return time.Now() }

type smtpRecipientFunc func(context.Context, uuid.UUID) (entity.EmailRecipient, error)

func (f smtpRecipientFunc) ResolveCurrent(ctx context.Context, id uuid.UUID) (entity.EmailRecipient, error) {
	return f(ctx, id)
}

func smtpTestControllerComposition(t *testing.T, helper string) {
	port, _, relay := smtpTestRelay(t, "250 accepted", "221 bye", "")
	transport, err := NewSMTP(smtpTestConfig(helper, port))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	binding := entity.ReminderBinding{Fence: smtpTestFence(), ReminderID: uuid.New(), ContestID: uuid.New(), RecipientID: uuid.New(), ScheduleRevision: 1, Channel: entity.Email, Kind: entity.ThirtyMinute, StartsAt: now.Add(time.Minute)}
	decision := entity.ReminderDecision{Binding: binding, Decision: entity.DecisionGranted, Revision: 1, Category: entity.Eligible, ObservedAt: now, Grant: &entity.Grant{ID: uuid.New(), AuthorizedAt: now, StartsAt: binding.StartsAt, NotAfter: now.Add(30 * time.Second)}}
	if err := emailcase.ValidateGranted(decision); err != nil {
		t.Fatal(err)
	}
	store := &smtpDeliveryStore{decision: decision}
	const callers = 16
	ready, release := make(chan struct{}, callers), make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	resolver := smtpRecipientFunc(func(ctx context.Context, id uuid.UUID) (entity.EmailRecipient, error) {
		if id != binding.RecipientID {
			return entity.EmailRecipient{}, domain.ErrNotFound
		}
		ready <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
			return entity.EmailRecipient{}, ctx.Err()
		}
		return entity.EmailRecipient{Eligible: true, Address: smtpTestMessage().To}, nil
	})
	controller := emailcase.Controller{Store: store, Recipients: resolver, Transport: transport, Clock: smtpWallClock{}, Timeout: 5 * time.Second}
	type response struct {
		result emailcase.Result
		err    error
	}
	responses := make(chan response, callers)
	for i := 0; i < callers; i++ {
		go func() {
			result, err := controller.Send(ctx, decision, smtpTestMessage().Subject, smtpTestMessage().Body)
			responses <- response{result, err}
		}()
	}
	// Every caller reaches the resolver before any may attempt BeginLaunchCAS.
	for i := 0; i < callers; i++ {
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal("concurrent callers did not reach launch barrier")
		}
	}
	close(release)
	var accepted entity.OutcomeEvidence
	successes, conflicts := 0, 0
	for i := 0; i < callers; i++ {
		select {
		case got := <-responses:
			switch {
			case got.err == nil:
				successes++
				if !got.result.Durable || got.result.Recovering || got.result.Evidence.Outcome != entity.RelayAccepted {
					t.Fatalf("acceptance not durable in double: %+v", got.result)
				}
				if err := emailcase.ValidateEvidence(decision, got.result.Evidence); err != nil {
					t.Fatal(err)
				}
				accepted = got.result.Evidence
			case got.err == domain.ErrConflict:
				conflicts++
				if got.result.Durable {
					t.Fatal("losing sender claimed durable evidence")
				}
			default:
				t.Fatalf("unexpected concurrent Send error: %v", got.err)
			}
		case <-ctx.Done():
			t.Fatal("concurrent sends did not finish")
		}
	}
	if successes != 1 || conflicts != callers-1 {
		t.Fatalf("successes=%d conflicts=%d", successes, conflicts)
	}
	report := smtpRelayReport(t, relay)
	if strings.Count(strings.Join(report.commands, "\n"), "DATA") != 1 {
		t.Fatalf("expected exactly one SMTP DATA: %q", report.commands)
	}
	// Recreate both controller and adapter; only the store double retains state.
	restartedTransport, err := NewSMTP(smtpTestConfig(helper, port))
	if err != nil {
		t.Fatal(err)
	}
	restarted := emailcase.Controller{Store: store, Recipients: smtpRecipientFunc(func(context.Context, uuid.UUID) (entity.EmailRecipient, error) {
		return entity.EmailRecipient{Eligible: true, Address: smtpTestMessage().To}, nil
	}), Transport: restartedTransport, Clock: smtpWallClock{}, Timeout: 5 * time.Second}
	recovered, err := restarted.Recover(ctx, decision)
	if err != nil || !recovered.Durable || recovered.Recovering || recovered.Evidence != accepted {
		t.Fatalf("restart lost accepted evidence: %+v, %v", recovered, err)
	}
	for i := 0; i < 3; i++ {
		if _, err := restarted.Send(ctx, decision, "replay", "must not dispatch"); err != domain.ErrConflict {
			t.Fatalf("accepted resend allowed: %v", err)
		}
	}
	if err := restarted.ScheduleRetry(ctx, decision, time.Now().Add(time.Second)); err != domain.ErrConflict {
		t.Fatalf("accepted outcome allowed retry: %v", err)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.launches != 1 || store.writes != 1 || store.outcome == nil || *store.outcome != accepted {
		t.Fatalf("store changed after replay: launches=%d writes=%d", store.launches, store.writes)
	}
}

// TestSMTPParentProcess is entered only by this test binary's disposable parent
// mode. It uses the real SMTP adapter; no alternate runner or mocked exec path.
func TestSMTPParentProcess(t *testing.T) {
	if os.Getenv("ASTRACODE_SMTP_TEST_PARENT") != "1" {
		t.Skip("subprocess entry point")
	}
	port, err := strconv.Atoi(os.Getenv("ASTRACODE_SMTP_TEST_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := smtpTestConfig(os.Getenv("ASTRACODE_SMTP_TEST_HELPER"), port)
	// Longer than the outer test's observation window: socket EOF cannot be
	// attributed to the helper naturally reaching its operation deadline.
	cfg.Timeout = 25 * time.Second
	adapter, err := NewSMTP(cfg)
	if err != nil {
		t.Fatal(err)
	}
	outcome, err := adapter.SendBounded(context.Background(), smtpTestFence(), smtpTestMessage())
	t.Fatalf("parent should have been SIGKILLed while SendBounded was stalled: %+v, %v", outcome, err)
}

func smtpTestParentDeath(t *testing.T, helper string) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux parent-death signal and /proc evidence")
	}
	port, reached, relay := smtpTestRelay(t, "250 accepted", "221 bye", "data")
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	lifetime, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	parent := exec.CommandContext(lifetime, binary, "-test.run=^TestSMTPParentProcess$", "-test.timeout=15s")
	parent.Env = append(os.Environ(), "ASTRACODE_SMTP_TEST_PARENT=1", "ASTRACODE_SMTP_TEST_HELPER="+helper, "ASTRACODE_SMTP_TEST_PORT="+strconv.Itoa(port))
	parent.Stdout, parent.Stderr = io.Discard, io.Discard
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if parent.ProcessState == nil {
			_ = parent.Process.Kill()
			_ = parent.Wait()
		}
	}()
	select {
	case <-reached:
	case <-time.After(3 * time.Second):
		t.Fatal("disposable parent never established stalled DATA")
	}
	pid := smtpChildPID(t, helper)
	defer func() { _ = syscall.Kill(pid, syscall.SIGKILL) }()
	// Confirm this is the disposable parent's helper, not another local process.
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		t.Fatal(err)
	}
	matchedParent := false
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "PPid:") {
			fields := strings.Fields(line)
			matchedParent = len(fields) == 2 && fields[1] == strconv.Itoa(parent.Process.Pid)
		}
	}
	if !matchedParent {
		t.Fatal("observed helper is not owned by disposable parent")
	}
	// A paused stale sender cannot run its own timeout/cancellation watcher. Only
	// kernel-enforced parent-death containment can close it promptly after SIGKILL.
	if err := syscall.Kill(pid, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	smtpWaitProcessState(t, pid, func(state string) bool { return state == "T" }, "stopped")
	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	err = parent.Wait()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("parent did not exit by SIGKILL: %v", err)
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Fatalf("parent exit status was not SIGKILL: %v", exit)
	}
	report := smtpRelayReport(t, relay)
	if strings.Count(strings.Join(report.commands, "\n"), "DATA") != 1 {
		t.Fatalf("unexpected DATA count: %q", report.commands)
	}
	// It is now an orphan: PID 1 owns reaping. A zombie cannot execute, resume or
	// hold the socket, and Wait4 here would say nothing about that nonchild's reap.
	smtpWaitProcessState(t, pid, func(state string) bool { return state == "gone" || state == "Z" }, "dead or orphan zombie")
}

// Only actual process-disappearance errors from the expected /proc PID count as
// termination. Other read failures must still fail the observation.
func smtpProcessStatusGone(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}
