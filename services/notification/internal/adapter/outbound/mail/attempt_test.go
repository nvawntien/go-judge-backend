package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAttemptRejectsInvalidAdmissionWithoutOutput(t *testing.T) {
	for _, mode := range []string{"wrong-parent", "expired", "unbounded", "cancelled", "unknown-field", "trailing-value", "oversized", "bad-recipient", "bad-subject"} {
		t.Run(mode, func(t *testing.T) {
			request := attemptRequest{Config: smtpTestConfig(filepath.Join(t.TempDir(), "not-executed"), 1), Fence: smtpTestFence(), Message: smtpTestMessage(), Deadline: time.Now().Add(time.Second), SupervisorPID: os.Getppid()}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch mode {
			case "wrong-parent":
				request.SupervisorPID = 1
			case "expired":
				request.Deadline = time.Now().Add(-time.Second)
			case "unbounded":
				request.Deadline = time.Now().Add(time.Minute)
			case "cancelled":
				cancel()
			case "oversized":
				request.Message.Body = strings.Repeat("x", maxRequestBytes)
			case "bad-recipient":
				request.Message.To += "\r\nBcc: synthetic@example.invalid"
			case "bad-subject":
				request.Message.Subject += "\nBcc: synthetic@example.invalid"
			}
			input, err := json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "unknown-field" {
				input = append([]byte(`{"Unknown":true,`), input[1:]...)
			}
			if mode == "trailing-value" {
				input = append(input, []byte(`{}`)...)
			}
			var output bytes.Buffer
			if code := RunAttempt(ctx, bytes.NewReader(input), &output); code != 1 || output.Len() != 0 {
				t.Fatalf("unsafe helper admission: code=%d output bytes=%d", code, output.Len())
			}
		})
	}
}
