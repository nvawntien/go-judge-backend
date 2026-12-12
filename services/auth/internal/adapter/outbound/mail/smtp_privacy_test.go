package mail

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-judge-system/pkg/config"
	"go-judge-system/pkg/middleware"
	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/domain"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// Exercise the real adapter -> AppError.Wrap -> HandleError -> UnifiedLogger
// path. The wrapping is the same operation used by ForgotPassword.Execute; no
// global logging or application-policy change is needed to protect this path.
func TestSMTPDiagnosticsDoNotReachAuthTelemetry(t *testing.T) {
	const marker = "PRIVATE-SMTP-MARKER token=synthetic-token password=synthetic-password recipient=private@example.test body=synthetic-body"
	for _, stage := range []string{"greeting", "data", "quit"} {
		for _, purpose := range []string{"verification", "reset"} {
			t.Run(stage+"/"+purpose, func(t *testing.T) {
				port, done := privateDiagnosticRelay(t, stage, marker)
				core, logs := observer.New(zap.DebugLevel)
				logger := zap.New(core)
				provider := NewSMTPProvider(config.SMTPConfig{Host: "127.0.0.1", Port: port, Security: "none", Timeout: time.Second, FromName: "AstraCode", From: "noreply@example.test"}, config.AppConfig{FrontendURL: "https://astracode.example"}, logger)
				var err error
				if purpose == "verification" {
					err = provider.SendVerificationEmail(context.Background(), "private@example.test", "synthetic-token")
				} else {
					err = provider.SendForgotPasswordEmail(context.Background(), "private@example.test", "synthetic-token")
				}
				if err == nil {
					t.Fatal("SMTP failure was suppressed")
				}
				if errors.Unwrap(err) != nil {
					t.Fatal("private transport cause remains reachable through unwrapping")
				}
				wantError := "SMTP delivery failed"
				if stage == "quit" {
					wantError = "SMTP QUIT failed after DATA acceptance"
				}
				if err.Error() != wantError {
					t.Fatal("unexpected sanitized failure category")
				}
				select {
				case accepted := <-done:
					if accepted != (stage == "quit") {
						t.Fatal("fixture did not establish the expected DATA/QUIT boundary")
					}
				case <-time.After(3 * time.Second):
					t.Fatal("SMTP fixture did not finish")
				}

				router := gin.New()
				router.Use(middleware.UnifiedLogger(logger))
				router.POST("/api/v1/auth/password/forgot", func(c *gin.Context) {
					response.HandleError(c, domain.ErrInternalServer.Wrap(err))
				})
				writer := httptest.NewRecorder()
				router.ServeHTTP(writer, httptest.NewRequest(http.MethodPost, "/api/v1/auth/password/forgot", nil))
				var body response.APIResponse
				if json.Unmarshal(writer.Body.Bytes(), &body) != nil || writer.Code != http.StatusInternalServerError || body.Status != "error" || body.Code != response.CodeInternalServer || body.Msg != "internal server error" {
					t.Fatal("Auth public error response changed")
				}
				entries := logs.All()
				if len(entries) != 1 || entries[0].Level != zap.ErrorLevel {
					t.Fatal("actual error logging path was not exercised")
				}
				telemetry := err.Error() + writer.Body.String()
				var logged strings.Builder
				for _, entry := range entries {
					fields, e := json.Marshal(entry.ContextMap())
					if e != nil {
						t.Fatal(e)
					}
					logged.WriteString(entry.Message + string(fields))
				}
				// M0-14 emits structured completion categories without error values;
				// the previous logger rendered the safe cause in its message. Require
				// an actual routed error log for either form, never cause disclosure.
				if !strings.Contains(logged.String(), "/api/v1/auth/password/forgot") {
					t.Fatal("Auth request was not observed by the real logger")
				}
				telemetry += logged.String()
				for _, sensitive := range []string{marker, "PRIVATE-SMTP-MARKER", "synthetic-token", "synthetic-password", "private@example.test", "synthetic-body"} {
					if strings.Contains(telemetry, sensitive) {
						t.Fatal("private SMTP data escaped the adapter")
					}
				}
			})
		}
	}
}

func privateDiagnosticRelay(t *testing.T, stage, marker string) (int, <-chan bool) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	done := make(chan bool, 1)
	go func() {
		accepted := false
		defer func() { done <- accepted }()
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		if stage == "greeting" {
			_, _ = io.WriteString(c, "421 "+marker+"\r\n")
			return
		}
		_, _ = io.WriteString(c, "220 controlled relay\r\n")
		reader := bufio.NewReader(c)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO "), strings.HasPrefix(line, "HELO "):
				_, _ = io.WriteString(c, "250 controlled relay\r\n")
			case strings.HasPrefix(line, "MAIL FROM:"), strings.HasPrefix(line, "RCPT TO:"):
				_, _ = io.WriteString(c, "250 OK\r\n")
			case strings.HasPrefix(line, "DATA"):
				_, _ = io.WriteString(c, "354 send body\r\n")
				for {
					part, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					if part == ".\r\n" {
						break
					}
				}
				if stage == "data" {
					_, _ = io.WriteString(c, "451 "+marker+"\r\n")
					return
				}
				_, _ = io.WriteString(c, "250 accepted\r\n")
				accepted = true
			case strings.HasPrefix(line, "QUIT"):
				_, _ = io.WriteString(c, "554 "+marker+"\r\n")
				return
			}
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, done
}
