package grpc

import (
	"context"
	"errors"

	contestv1 "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Only the private server registers this service. Its method ACL authenticates
// the Notification workload before any handler supplies NotificationReminderCaller.
type reminderService struct {
	contestv1.UnimplementedReminderAuthorizationServiceServer
	authority *application.ReminderAuthority
}

func (s *reminderService) AuthorizeReminderAttempt(ctx context.Context, req *contestv1.AuthorizeReminderAttemptRequest) (*contestv1.ReminderAttemptState, error) {
	binding, err := decodeBinding(req.GetBinding())
	if err != nil {
		return nil, authorityStatus(err)
	}
	attempt, err := s.authority.AuthorizeReminderAttempt(ctx, application.NotificationReminderCaller, binding)
	return attemptResponse(binding, attempt, err)
}

func (s *reminderService) ResolveReminderAttempt(ctx context.Context, req *contestv1.ResolveReminderAttemptRequest) (*contestv1.ReminderAttemptState, error) {
	binding, err := decodeBinding(req.GetBinding())
	if err != nil {
		return nil, authorityStatus(err)
	}
	var mode domain.ResolveMode
	switch req.GetIntent() {
	case contestv1.ResolveIntent_RESOLVE_INTENT_OBSERVE:
		mode = domain.Observe
	case contestv1.ResolveIntent_RESOLVE_INTENT_SEAL_NO_GRANT:
		mode = domain.SealNoGrant
	default:
		return nil, authorityStatus(application.ErrInvalid)
	}
	attempt, err := s.authority.ResolveReminderAttempt(ctx, application.NotificationReminderCaller, binding, mode)
	return attemptResponse(binding, attempt, err)
}

func (s *reminderService) RecordReminderAttemptOutcome(ctx context.Context, req *contestv1.RecordReminderAttemptOutcomeRequest) (*contestv1.RecordReminderAttemptOutcomeResponse, error) {
	binding, err := decodeBinding(req.GetBinding())
	if err != nil {
		return nil, authorityStatus(err)
	}
	report, err := decodeOutcomeReport(req, binding.Channel)
	if err != nil {
		return nil, authorityStatus(err)
	}
	attempt, err := s.authority.RecordReminderAttemptOutcome(ctx, application.NotificationReminderCaller, binding, report)
	state, err := attemptResponse(binding, attempt, err)
	if err != nil {
		return nil, err
	}
	if state.Outcome == nil {
		return nil, authorityStatus(application.ErrUnavailable)
	}
	return &contestv1.RecordReminderAttemptOutcomeResponse{State: state}, nil
}

func attemptResponse(requested domain.Binding, attempt domain.Attempt, err error) (*contestv1.ReminderAttemptState, error) {
	if err != nil {
		return nil, authorityStatus(err)
	}
	attempt.Binding.StartsAt = attempt.Binding.StartsAt.UTC()
	if attempt.Binding != requested {
		return nil, authorityStatus(application.ErrUnavailable)
	}
	state, err := encodeAttempt(attempt)
	if err != nil {
		return nil, authorityStatus(err)
	}
	return state, nil
}

func authorityStatus(err error) error {
	code := codes.Unavailable
	switch {
	case errors.Is(err, context.Canceled):
		code = codes.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		code = codes.DeadlineExceeded
	case errors.Is(err, application.ErrReminderCaller):
		code = codes.PermissionDenied
	case errors.Is(err, application.ErrInvalid):
		code = codes.InvalidArgument
	case errors.Is(err, application.ErrConflict):
		code = codes.FailedPrecondition
	}
	return status.Error(code, "reminder authority request not completed")
}
