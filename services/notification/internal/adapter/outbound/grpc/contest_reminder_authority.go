package grpc

import (
	"context"
	"crypto/tls"
	"strings"
	"time"

	"github.com/google/uuid"
	sharedgrpc "go-judge-system/pkg/grpc"
	contestv1 "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ContestReminderAuthority uses Contest's private, mutually authenticated listener.
type ContestReminderAuthority struct {
	client contestv1.ReminderAuthorizationServiceClient
	conn   *googlegrpc.ClientConn
}

var _ outbound.ReminderAuthority = (*ContestReminderAuthority)(nil)

func NewContestReminderAuthority(target string, cfg *tls.Config) (*ContestReminderAuthority, error) {
	if cfg == nil || cfg.InsecureSkipVerify || cfg.RootCAs == nil || strings.TrimSpace(cfg.ServerName) == "" ||
		(len(cfg.Certificates) == 0 && cfg.GetClientCertificate == nil) {
		return nil, domain.ErrUnapproved
	}
	secure := cfg.Clone()
	secure.RootCAs = cfg.RootCAs.Clone()
	secure.MinVersion = max(secure.MinVersion, tls.VersionTLS12)
	if secure.MaxVersion != 0 && secure.MaxVersion < secure.MinVersion {
		return nil, domain.ErrUnapproved
	}
	conn, err := sharedgrpc.NewClientConn(target, sharedgrpc.WithTransportCredentials(credentials.NewTLS(secure)),
		sharedgrpc.WithDialOption(googlegrpc.WithDisableRetry()))
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	return &ContestReminderAuthority{client: contestv1.NewReminderAuthorizationServiceClient(conn), conn: conn}, nil
}

func (a *ContestReminderAuthority) Close() error {
	if a == nil || a.conn == nil {
		return nil
	}
	if a.conn.Close() != nil {
		return domain.ErrUnavailable
	}
	return nil
}

func (a *ContestReminderAuthority) Authorize(ctx context.Context, binding entity.ReminderBinding) (entity.AttemptState, error) {
	return a.call(ctx, binding, func(ctx context.Context, b *contestv1.ReminderBinding, opts ...googlegrpc.CallOption) (*contestv1.ReminderAttemptState, error) {
		return a.client.AuthorizeReminderAttempt(ctx, &contestv1.AuthorizeReminderAttemptRequest{Binding: b}, opts...)
	})
}

func (a *ContestReminderAuthority) Resolve(ctx context.Context, binding entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
	intent := contestv1.ResolveIntent_RESOLVE_INTENT_OBSERVE
	if seal {
		intent = contestv1.ResolveIntent_RESOLVE_INTENT_SEAL_NO_GRANT
	}
	return a.call(ctx, binding, func(ctx context.Context, b *contestv1.ReminderBinding, opts ...googlegrpc.CallOption) (*contestv1.ReminderAttemptState, error) {
		return a.client.ResolveReminderAttempt(ctx, &contestv1.ResolveReminderAttemptRequest{Binding: b, Intent: intent}, opts...)
	})
}

func (a *ContestReminderAuthority) RecordOutcome(ctx context.Context, evidence entity.OutcomeEvidence) (entity.AttemptState, error) {
	recorded := timestamppb.New(evidence.RecordedAt)
	if evidence.ID == uuid.Nil || evidence.GrantID == uuid.Nil || evidence.RecordedAt.IsZero() ||
		recorded.CheckValid() != nil || !evidence.Outcome.ValidFor(evidence.Binding.Channel) {
		return entity.AttemptState{}, domain.ErrConflict
	}
	state, err := a.call(ctx, evidence.Binding, func(ctx context.Context, b *contestv1.ReminderBinding, opts ...googlegrpc.CallOption) (*contestv1.ReminderAttemptState, error) {
		response, err := a.client.RecordReminderAttemptOutcome(ctx, &contestv1.RecordReminderAttemptOutcomeRequest{
			Binding: b, AuthorizationId: evidence.GrantID.String(), EvidenceId: evidence.ID.String(),
			Outcome: contestOutcome(evidence.Outcome), RecordedAt: recorded,
		}, opts...)
		return response.GetState(), err
	})
	if err != nil {
		return entity.AttemptState{}, err
	}
	outcome := state.Outcome
	if outcome == nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	if outcome.ID != evidence.ID || outcome.GrantID != evidence.GrantID ||
		outcome.Outcome != evidence.Outcome || !outcome.RecordedAt.Equal(evidence.RecordedAt) {
		return entity.AttemptState{}, domain.ErrConflict
	}
	return state, nil
}

func (a *ContestReminderAuthority) call(ctx context.Context, binding entity.ReminderBinding,
	invoke func(context.Context, *contestv1.ReminderBinding, ...googlegrpc.CallOption) (*contestv1.ReminderAttemptState, error),
) (entity.AttemptState, error) {
	wire, err := encodeReminderBinding(binding)
	if err != nil {
		return entity.AttemptState{}, err
	}
	if a == nil || a.client == nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	call, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := call.Err(); err != nil {
		return entity.AttemptState{}, err
	}
	response, err := invoke(call, wire, googlegrpc.WaitForReady(false),
		googlegrpc.MaxCallSendMsgSize(1024), googlegrpc.MaxCallRecvMsgSize(4096))
	if ctxErr := call.Err(); ctxErr != nil {
		return entity.AttemptState{}, ctxErr
	}
	if err != nil {
		return entity.AttemptState{}, reminderRPCError(err)
	}
	state, err := decodeReminderState(response, wire, binding)
	if err != nil {
		return entity.AttemptState{}, err
	}
	if err := reminder.ValidateAuthorityState(binding, state); err != nil {
		return entity.AttemptState{}, err
	}
	return state, nil
}

func reminderRPCError(err error) error {
	switch status.Code(err) {
	case codes.Unauthenticated:
		return domain.ErrUnauthenticated
	case codes.PermissionDenied:
		return domain.ErrForbidden
	case codes.InvalidArgument, codes.FailedPrecondition, codes.AlreadyExists, codes.OutOfRange:
		return domain.ErrConflict
	default:
		return domain.ErrUnavailable
	}
}
