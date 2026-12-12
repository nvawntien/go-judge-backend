// Package grpc contains Problem-owned private service clients.
package grpc

import (
	"context"
	"crypto/tls"
	"strings"
	"time"

	"github.com/google/uuid"
	pkggrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/metrics"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/problem/internal/application/port/outbound"
	domain "go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// AuthReviewAccount owns a private, lazy connection. Central composition supplies
// approved Auth roots/name and Problem client credentials; no public listener
// or insecure fallback is constructed here. The caller must Close on shutdown.
type AuthReviewAccount struct {
	client authv1.ReviewAccountServiceClient
	conn   *googlegrpc.ClientConn
}

func NewAuthReviewAccount(target string, cfg *tls.Config) (*AuthReviewAccount, error) {
	return NewAuthReviewAccountWithObservability(target, cfg, zap.NewNop(), nil)
}

// NewAuthReviewAccountWithObservability installs the shared gRPC correlation,
// logging and metrics interceptor while retaining the validated TLS boundary.
func NewAuthReviewAccountWithObservability(target string, cfg *tls.Config, log *zap.Logger, registry *metrics.Registry) (*AuthReviewAccount, error) {
	if cfg == nil || cfg.InsecureSkipVerify || cfg.RootCAs == nil || strings.TrimSpace(cfg.ServerName) == "" || (len(cfg.Certificates) == 0 && cfg.GetClientCertificate == nil) {
		return nil, domain.ErrUnavailable
	}
	if log == nil {
		log = zap.NewNop()
	}
	secure := cfg.Clone()
	secure.RootCAs = cfg.RootCAs.Clone()
	if secure.MinVersion < tls.VersionTLS12 {
		secure.MinVersion = tls.VersionTLS12
	}
	if secure.MaxVersion != 0 && secure.MaxVersion < secure.MinVersion {
		return nil, domain.ErrUnavailable
	}
	conn, err := pkggrpc.NewClientConn(target,
		pkggrpc.WithTransportCredentials(credentials.NewTLS(secure)),
		pkggrpc.WithDialOption(googlegrpc.WithDisableRetry()),
		pkggrpc.WithUnaryClientInterceptor(pkggrpc.UnaryClientObservability(log, "auth-service", registry)),
	)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	return &AuthReviewAccount{client: authv1.NewReviewAccountServiceClient(conn), conn: conn}, nil
}

// ObserveAccount performs one bounded call; transport or binding failures never
// become authoritative negative eligibility. Freshness policy stays in application.
func (r *AuthReviewAccount) ObserveAccount(ctx context.Context, request outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
	fail := func() (outbound.ReviewAccountObservation, error) {
		return outbound.ReviewAccountObservation{}, domain.ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return outbound.ReviewAccountObservation{}, err
	}
	if r == nil || r.client == nil || !validReviewRequest(request) {
		return fail()
	}
	operation, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	wire := &authv1.ReviewAccountRequest{RequestId: request.RequestID, AuthorId: request.AuthorID, ReviewId: request.ReviewID, RevisionId: request.RevisionID, Purpose: request.Purpose}
	response, err := r.client.ObserveAccount(operation, wire, googlegrpc.WaitForReady(false), googlegrpc.MaxCallRecvMsgSize(2048), googlegrpc.MaxCallSendMsgSize(1024))
	if operation.Err() != nil {
		return outbound.ReviewAccountObservation{}, operation.Err()
	}
	if err != nil || response == nil || response.OriginalRequest == nil || response.ObservedAt == nil {
		return fail()
	}
	original := response.OriginalRequest
	bound := outbound.ReviewAuthorityRequest{RequestID: original.RequestId, AuthorID: original.AuthorId, ReviewID: original.ReviewId, RevisionID: original.RevisionId, Purpose: original.Purpose}
	if bound != request || !validReviewRequest(bound) || response.ObservedAt.CheckValid() != nil || response.ObservedAt.AsTime().IsZero() {
		return fail()
	}
	return outbound.ReviewAccountObservation{Request: bound, Eligible: response.Eligible, ObservedAt: response.ObservedAt.AsTime()}, nil
}
func validReviewRequest(r outbound.ReviewAuthorityRequest) bool {
	for _, value := range []string{r.RequestID, r.AuthorID, r.ReviewID, r.RevisionID} {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil || id.String() != value {
			return false
		}
	}
	return r.Purpose == outbound.ReviewAdmissionPurpose
}
func (r *AuthReviewAccount) Close() error {
	if r == nil || r.conn == nil {
		return nil
	}
	if r.conn.Close() != nil {
		return domain.ErrUnavailable
	}
	return nil
}

var _ outbound.ReviewAccountAuthority = (*AuthReviewAccount)(nil)
