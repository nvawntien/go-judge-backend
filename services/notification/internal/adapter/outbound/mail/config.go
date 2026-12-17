// Package mail owns Notification's one-attempt SMTP process adapter. It owns no
// scheduler, retries or public entry point. The durable controller admits launches.
package mail

import (
	"net"
	"net/mail"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go-judge-system/pkg/mailtransport"
	"go-judge-system/services/notification/internal/domain"
)

type Config struct {
	Host                         string
	Port                         int
	Security, Username, Password string
	From, FromName               string
	Timeout                      time.Duration
	HelperPath                   string
}

// LoadConfig reads separately scoped Notification credentials. It does not
// register a worker or enable delivery; an incomplete configuration fails closed.
func LoadConfig(getenv func(string) string) (Config, error) {
	if getenv == nil {
		return Config{}, domain.ErrUnapproved
	}
	port, err := strconv.Atoi(getenv("NOTIFICATION_SMTP_PORT"))
	if err != nil {
		return Config{}, domain.ErrUnapproved
	}
	timeout, err := time.ParseDuration(getenv("NOTIFICATION_SMTP_TIMEOUT"))
	if err != nil {
		return Config{}, domain.ErrUnapproved
	}
	cfg := Config{Host: getenv("NOTIFICATION_SMTP_HOST"), Port: port,
		Security: getenv("NOTIFICATION_SMTP_SECURITY"), Username: getenv("NOTIFICATION_SMTP_USERNAME"), Password: getenv("NOTIFICATION_SMTP_PASSWORD"),
		From: getenv("NOTIFICATION_SMTP_FROM"), FromName: getenv("NOTIFICATION_SMTP_FROM_NAME"), Timeout: timeout, HelperPath: getenv("NOTIFICATION_SMTP_HELPER_PATH")}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
func (c Config) validate() error {
	if strings.TrimSpace(c.Host) == "" || c.Host != strings.TrimSpace(c.Host) || strings.ContainsAny(c.Host, "\r\n\x00") || c.Port < 1 || c.Port > 65535 || c.Timeout <= 0 || c.Timeout > 30*time.Second || !filepath.IsAbs(c.HelperPath) || !bareMailbox(c.From) || strings.ContainsAny(c.FromName, "\r\n\x00") {
		return domain.ErrUnapproved
	}
	if (c.Username == "") != (c.Password == "") {
		return domain.ErrUnapproved
	}
	switch c.Security {
	case "tls", "starttls":
		if c.Username == "" {
			return domain.ErrUnapproved
		}
	case "none":
		// Unauthenticated plaintext is restricted to literal loopback fixtures.
		ip := net.ParseIP(c.Host)
		if ip == nil || !ip.IsLoopback() || c.Username != "" {
			return domain.ErrUnapproved
		}
	default:
		return domain.ErrUnapproved
	}
	return nil
}
func (c Config) transport() mailtransport.Config {
	return mailtransport.Config{Host: c.Host, Port: c.Port, Security: c.Security, Username: c.Username, Password: c.Password, Timeout: c.Timeout}
}
func bareMailbox(value string) bool {
	if value == "" || strings.ContainsAny(value, "\r\n\x00") {
		return false
	}
	parsed, err := mail.ParseAddress(value)
	return err == nil && parsed.Name == "" && parsed.Address == value
}
