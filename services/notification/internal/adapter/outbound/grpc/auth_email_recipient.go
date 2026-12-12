// Package grpc contains Notification-owned private service clients.
package grpc

import (
	"context"
	"crypto/tls"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	pkggrpc "go-judge-system/pkg/grpc"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// AuthEmailRecipient owns a private, lazy connection. Central composition supplies
// approved Auth roots/name and Notification client credentials; no public listener
// or insecure fallback is constructed here. The caller must Close on shutdown.
type AuthEmailRecipient struct {
	client authv1.NotificationRecipientServiceClient
	conn   *googlegrpc.ClientConn
}

func NewAuthEmailRecipient(target string, cfg *tls.Config) (*AuthEmailRecipient, error) {
	if cfg == nil || cfg.InsecureSkipVerify || cfg.RootCAs == nil || strings.TrimSpace(cfg.ServerName) == "" || (len(cfg.Certificates) == 0 && cfg.GetClientCertificate == nil) {
		return nil, domain.ErrUnapproved
	}
	secure := cfg.Clone()
	secure.RootCAs = cfg.RootCAs.Clone()
	if secure.MinVersion < tls.VersionTLS12 {
		secure.MinVersion = tls.VersionTLS12
	}
	if secure.MaxVersion != 0 && secure.MaxVersion < secure.MinVersion {
		return nil, domain.ErrUnapproved
	}
	conn, err := pkggrpc.NewClientConn(target, pkggrpc.WithTransportCredentials(credentials.NewTLS(secure)), pkggrpc.WithDialOption(googlegrpc.WithDisableRetry()))
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	return &AuthEmailRecipient{client: authv1.NewNotificationRecipientServiceClient(conn), conn: conn}, nil
}

// ResolveCurrent performs one bounded RPC with no application retry or cache.
// Unavailable/malformed responses never become a false ineligible result.
func (r *AuthEmailRecipient) ResolveCurrent(ctx context.Context, id uuid.UUID) (entity.EmailRecipient, error) {
	unavailable := func() (entity.EmailRecipient, error) { return entity.EmailRecipient{}, domain.ErrUnavailable }
	if r == nil || r.client == nil || id == uuid.Nil || ctx.Err() != nil {
		return unavailable()
	}
	operation, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	response, err := r.client.GetEmailRecipient(operation, &authv1.GetEmailRecipientRequest{UserId: id.String()}, googlegrpc.WaitForReady(false), googlegrpc.MaxCallRecvMsgSize(1024), googlegrpc.MaxCallSendMsgSize(128))
	if err != nil || operation.Err() != nil || response == nil || len(response.ProtoReflect().GetUnknown()) != 0 {
		return unavailable()
	}
	switch value := response.Result.(type) {
	case *authv1.GetEmailRecipientResponse_Ineligible:
		if value == nil || value.Ineligible == nil || len(value.Ineligible.ProtoReflect().GetUnknown()) != 0 {
			return unavailable()
		}
		return entity.EmailRecipient{}, nil
	case *authv1.GetEmailRecipientResponse_Eligible:
		if value == nil || value.Eligible == nil || len(value.Eligible.ProtoReflect().GetUnknown()) != 0 || !validRecipientMailbox(value.Eligible.Address) {
			return unavailable()
		}
		return entity.EmailRecipient{Eligible: true, Address: value.Eligible.Address}, nil
	default:
		return unavailable()
	}
}

func (r *AuthEmailRecipient) Close() error {
	if r == nil || r.conn == nil {
		return nil
	}
	if r.conn.Close() != nil {
		return domain.ErrUnavailable
	}
	return nil
}

// This validates the approved wire envelope, not account eligibility. Auth owns
// active/verified/suspended policy. Do not repair malformed data into eligibility.
func validRecipientMailbox(value string) bool {
	if value == "" || len(value) > 254 || !utf8.ValidString(value) || strings.TrimSpace(value) != value || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return false
	}
	parsed, err := mail.ParseAddress(value)
	at := strings.LastIndexByte(value, '@')
	return err == nil && parsed.Name == "" && parsed.Address == value && at > 0 && at <= 64 && at < len(value)-1
}

var _ outbound.EmailRecipientResolver = (*AuthEmailRecipient)(nil)
