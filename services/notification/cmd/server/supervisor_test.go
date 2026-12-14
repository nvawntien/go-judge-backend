package main

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/adapter/outbound/mail"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain/entity"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestEmailSupervisorSelection(t *testing.T) {
	for _, tc := range []struct {
		pid  int
		flag string
		want bool
	}{
		{1, "true", true}, {2, "true", false}, {1, "", false}, {1, "false", false}, {1, "TRUE", false},
	} {
		if needsEmailSupervisor(tc.pid, tc.flag) != tc.want {
			t.Fatalf("unexpected selection for %v", tc)
		}
	}
}

func TestEmailSupervisorPreservesExit(t *testing.T) {
	if os.Getenv("TEST_NOTIFICATION_PARENT") == "1" {
		os.Unsetenv("TEST_NOTIFICATION_PARENT")
		os.Exit(superviseEmailServer())
	}
	if os.Getenv("TEST_NOTIFICATION_CHILD") == "1" {
		if os.Getppid() <= 1 {
			os.Exit(2)
		}
		os.Exit(23)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestEmailSupervisorPreservesExit$")
	child.Env = append(os.Environ(), "TEST_NOTIFICATION_PARENT=1", "TEST_NOTIFICATION_CHILD=1")
	if err := child.Run(); err == nil || child.ProcessState.ExitCode() != 23 {
		t.Fatalf("unexpected server exit: %v", err)
	}
}

// Run the compiled test binary as PID 1 in a disposable network namespace
// with the release smtp-attempt and the loopback S2 sink.
func TestContainerSMTP(t *testing.T) {
	if os.Getenv("TEST_NOTIFICATION_SMTP_CONTAINER") != "1" {
		t.Skip("requires isolated container fixture")
	}
	if needsEmailSupervisor(os.Getpid(), os.Getenv("NOTIFICATION_ENABLE_EMAIL")) {
		os.Exit(superviseEmailServer())
	}
	smtp, err := mail.NewSMTP(mail.Config{Host: "127.0.0.1", Port: 1025, Security: "none", From: "contest@s2.invalid", Timeout: 3 * time.Second, HelperPath: "/fixture/smtp-attempt"})
	if err != nil {
		t.Fatal("invalid fixture")
	}
	outcome, err := smtp.SendBounded(context.Background(), entity.Fence{Generation: 1, DeliveryID: uuid.New(), AttemptID: uuid.New(), OwnerID: uuid.New()}, outbound.TransientMessage{To: "contest-01@s2.invalid", Subject: "Test", Body: "Synthetic"})
	if err != nil || outcome.Outcome != entity.RelayAccepted || !outcome.CleanupJoined {
		t.Fatal("SMTP receipt missing")
	}
}
