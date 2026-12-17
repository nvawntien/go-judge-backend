package grpc

import (
	"context"
	"crypto/tls"
	"strings"
	"time"

	pkggrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/metrics"
	submissionv1 "go-judge-system/pkg/pb/submission/v1"
	"go-judge-system/services/problem/internal/application/port/outbound"
	domain "go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// SubmissionReviewSolve owns the private connection to Submission's solve authority.
type SubmissionReviewSolve struct {
	client submissionv1.ReviewSolveServiceClient
	conn   *googlegrpc.ClientConn
}

// NewSubmissionReviewSolveWithObservability requires Submission's verified server
// identity and Problem's client credentials. The caller owns Close.
func NewSubmissionReviewSolveWithObservability(target string, cfg *tls.Config, log *zap.Logger, registry *metrics.Registry) (*SubmissionReviewSolve, error) {
	if cfg == nil || cfg.InsecureSkipVerify || cfg.RootCAs == nil || strings.TrimSpace(cfg.ServerName) == "" ||
		(len(cfg.Certificates) == 0 && cfg.GetClientCertificate == nil) {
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
		pkggrpc.WithUnaryClientInterceptor(pkggrpc.UnaryClientObservability(log, "submission-service", registry)),
	)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	return &SubmissionReviewSolve{client: submissionv1.NewReviewSolveServiceClient(conn), conn: conn}, nil
}

// ObserveSolves returns Submission's bound count and timestamp. The application
// owns the freshness and eligibility policy.
func (r *SubmissionReviewSolve) ObserveSolves(ctx context.Context, request outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
	if err := ctx.Err(); err != nil {
		return outbound.ReviewSolveObservation{}, err
	}
	if r == nil || r.client == nil || !validReviewRequest(request) {
		return outbound.ReviewSolveObservation{}, domain.ErrUnavailable
	}

	operation, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	wire := &submissionv1.ReviewSolveRequest{
		RequestId:  request.RequestID,
		AuthorId:   request.AuthorID,
		ReviewId:   request.ReviewID,
		RevisionId: request.RevisionID,
		Purpose:    request.Purpose,
	}
	// Disable buffering for replay as well as the connection's retry policy.
	response, err := r.client.ObserveSolves(operation, wire,
		googlegrpc.WaitForReady(false), googlegrpc.MaxRetryRPCBufferSize(0),
		googlegrpc.MaxCallRecvMsgSize(2048), googlegrpc.MaxCallSendMsgSize(1024))
	if err := operation.Err(); err != nil {
		return outbound.ReviewSolveObservation{}, err
	}
	if err != nil || response.GetOriginalRequest() == nil || response.GetDistinctAccepted() < 0 {
		return outbound.ReviewSolveObservation{}, domain.ErrUnavailable
	}
	original := response.GetOriginalRequest()
	bound := outbound.ReviewAuthorityRequest{
		RequestID:  original.RequestId,
		AuthorID:   original.AuthorId,
		ReviewID:   original.ReviewId,
		RevisionID: original.RevisionId,
		Purpose:    original.Purpose,
	}
	// Exact equality also establishes canonical IDs in the echo.
	stamp := response.GetObservedAt()
	if bound != request || stamp.CheckValid() != nil || stamp.AsTime().IsZero() {
		return outbound.ReviewSolveObservation{}, domain.ErrUnavailable
	}
	return outbound.ReviewSolveObservation{
		Request:          bound,
		DistinctAccepted: response.GetDistinctAccepted(),
		ObservedAt:       stamp.AsTime(),
	}, nil
}

// Close releases the private client connection.
func (r *SubmissionReviewSolve) Close() error {
	if r != nil && r.conn != nil && r.conn.Close() != nil {
		return domain.ErrUnavailable
	}
	return nil
}

var _ outbound.ReviewSolveAuthority = (*SubmissionReviewSolve)(nil)
