// Package mailtransport performs one SMTP exchange. It owns no retry or delivery policy.
package mailtransport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"time"
)

type Outcome string

const (
	Accepted             Outcome = "accepted"
	TransientNotAccepted Outcome = "transient_not_accepted"
	PermanentNotAccepted Outcome = "permanent_not_accepted"
	Indeterminate        Outcome = "indeterminate"
)

type Config struct {
	// DialIPv4 only selects the socket destination. TLS and AUTH retain Host.
	DialIPv4                     string
	Host                         string
	Port                         int
	Security, Username, Password string
	Timeout                      time.Duration
}
type Envelope struct{ From, To string }

// Result separates final DATA acceptance from subsequent SMTP cleanup. Errors may
// contain server data and must never be logged or persisted without sanitization.
type Result struct {
	Outcome      Outcome
	Err, QuitErr error
}

func rejected(err error) Outcome {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		if reply.Code >= 400 && reply.Code < 500 {
			return TransientNotAccepted
		}
		if reply.Code >= 500 && reply.Code < 600 {
			return PermanentNotAccepted
		}
	}
	return Indeterminate
}

// Send executes exactly one attempt and synchronously joins its cancellation watcher.
// A positive final DATA reply always wins over any later QUIT failure.
func Send(ctx context.Context, cfg Config, env Envelope, message []byte) Result {
	return send(ctx, cfg, env, message, nil)
}

// roots is injected only by package tests; production uses the system trust store.
func send(ctx context.Context, cfg Config, env Envelope, message []byte, roots *x509.CertPool) (result Result) {
	result.Outcome = Indeterminate
	if (cfg.Username == "") != (cfg.Password == "") {
		result.Err = errors.New("SMTP username and password must be configured together")
		return
	}
	if cfg.Security == "none" && cfg.Username != "" {
		result.Err = errors.New("SMTP authentication requires TLS")
		return
	}
	if cfg.Security != "none" && cfg.Security != "starttls" && cfg.Security != "tls" {
		result.Err = errors.New("invalid SMTP security mode")
		return
	}
	if cfg.Timeout <= 0 {
		result.Err = errors.New("invalid SMTP timeout")
		return
	}
	deadline := time.Now().Add(cfg.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	attemptCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	dialer := net.Dialer{Timeout: cfg.Timeout}
	target := cfg.Host
	if cfg.DialIPv4 != "" {
		ip := net.ParseIP(cfg.DialIPv4)
		if ip.To4() == nil || ip.String() != cfg.DialIPv4 || (cfg.Security != "tls" && cfg.Security != "starttls") {
			result.Err = errors.New("invalid SMTP dial configuration")
			return
		}
		target = cfg.DialIPv4
	}
	conn, err := dialer.DialContext(attemptCtx, "tcp", net.JoinHostPort(target, strconv.Itoa(cfg.Port)))
	if err != nil {
		result.Err = fmt.Errorf("failed to connect to SMTP server: %w", err)
		return
	}
	stop := make(chan struct{})
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		select {
		case <-attemptCtx.Done():
			_ = conn.Close()
		case <-stop:
		}
	}()
	defer func() { close(stop); _ = conn.Close(); <-joined }()
	if err = conn.SetDeadline(deadline); err != nil {
		result.Err = fmt.Errorf("set SMTP connection deadline: %w", err)
		return
	}
	var wire net.Conn = conn
	if cfg.Security == "tls" {
		wire = tls.Client(conn, &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12, RootCAs: roots})
	}
	client, err := smtp.NewClient(wire, cfg.Host)
	if err != nil {
		result.Outcome = rejected(err)
		result.Err = fmt.Errorf("failed to create SMTP client: %w", err)
		return
	}
	defer client.Close()
	fail := func(prefix string, e error) {
		result.Outcome = rejected(e)
		result.Err = fmt.Errorf("%s: %w", prefix, e)
	}
	if cfg.Security == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			result.Err = errors.New("SMTP server does not support STARTTLS")
			return
		}
		if err = client.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12, RootCAs: roots}); err != nil {
			fail("STARTTLS failed", err)
			return
		}
	}
	if cfg.Username != "" && cfg.Password != "" {
		if err = client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)); err != nil {
			fail("SMTP auth failed", err)
			return
		}
	}
	if err = client.Mail(env.From); err != nil {
		fail("MAIL FROM failed", err)
		return
	}
	if err = client.Rcpt(env.To); err != nil {
		fail("RCPT TO failed", err)
		return
	}
	w, err := client.Data()
	if err != nil {
		fail("DATA command failed", err)
		return
	}
	if _, err = w.Write(message); err != nil {
		result.Err = fmt.Errorf("failed to write email body: %w", err)
		return
	}
	if err = w.Close(); err != nil {
		fail("failed to close email body", err)
		return
	}
	result.Outcome = Accepted
	result.QuitErr = client.Quit()
	return
}
