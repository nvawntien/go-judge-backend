package problem

import (
	"context"
	"go-judge-system/pkg/contenttrack"
	"strings"
	"time"

	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type grpcProblemReader struct {
	client  problemv1.ProblemServiceClient
	timeout time.Duration
}

func NewGRPCProblemReader(
	client problemv1.ProblemServiceClient,
	timeout time.Duration,
) outbound.ProblemReader {
	return &grpcProblemReader{client: client, timeout: timeout}
}

func (r *grpcProblemReader) GetProblem(
	ctx context.Context,
	problemID int64,
	actor dto.ProblemActor,
) (dto.ProblemMetadata, error) {
	callCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	var expiry int64
	if !actor.PremiumUntil.IsZero() {
		expiry = actor.PremiumUntil.Unix()
	}
	response, err := r.client.GetProblem(
		callCtx,
		&problemv1.GetProblemRequest{
			ProblemId:         problemID,
			ActorUserId:       actor.UserID,
			ActorRole:         string(actor.Role),
			ActorPremiumUntil: &expiry,
		},
	)
	if err != nil {
		switch status.Code(err) {
		case codes.InvalidArgument:
			return dto.ProblemMetadata{}, domain.ErrInvalidProblemID
		case codes.Unauthenticated:
			return dto.ProblemMetadata{}, domain.ErrProblemActorUnauthenticated
		case codes.PermissionDenied:
			return dto.ProblemMetadata{}, domain.ErrProblemActorForbidden
		case codes.NotFound:
			return dto.ProblemMetadata{}, domain.ErrProblemNotFound
		case codes.Canceled:
			if ctx.Err() != nil {
				return dto.ProblemMetadata{}, ctx.Err()
			}
			return dto.ProblemMetadata{}, context.Canceled
		case codes.DeadlineExceeded, codes.Unavailable, codes.Internal:
			return dto.ProblemMetadata{}, domain.ErrProblemServiceUnavailable.Wrap(err)
		default:
			return dto.ProblemMetadata{}, domain.ErrProblemServiceUnavailable.Wrap(err)
		}
	}
	if response == nil || response.GetProblemId() <= 0 || response.GetProblemId() != problemID || strings.TrimSpace(response.GetTitle()) == "" || strings.TrimSpace(response.GetSlug()) == "" {
		return dto.ProblemMetadata{}, domain.ErrProblemServiceUnavailable
	}

	track, valid := contenttrack.Parse(response.GetTrack())
	if !valid {
		return dto.ProblemMetadata{}, domain.ErrProblemServiceUnavailable
	}
	if track == contenttrack.BeyondLeetcode && !response.GetPremiumAccessChecked() {
		return dto.ProblemMetadata{}, domain.ErrProblemNotFound
	}

	return dto.ProblemMetadata{
		Track:     track,
		JudgeMode: response.GetJudgeMode(), ForbidIncludes: response.GetForbidIncludes(), PremiumAccessChecked: response.GetPremiumAccessChecked(),
		ID:          response.GetProblemId(),
		Title:       response.GetTitle(),
		Slug:        response.GetSlug(),
		TimeLimit:   response.GetTimeLimit(),
		MemoryLimit: int(response.GetMemoryLimit()),
	}, nil
}

func (r *grpcProblemReader) GetTestCaseMetadata(
	ctx context.Context,
	problemID int64,
) (dto.ProblemTestCaseMetadata, error) {
	callCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	response, err := r.client.GetTestCase(
		callCtx,
		&problemv1.GetTestCaseRequest{ProblemId: problemID},
	)
	if err != nil {
		switch status.Code(err) {
		case codes.InvalidArgument:
			return dto.ProblemTestCaseMetadata{}, domain.ErrInvalidProblemID
		case codes.NotFound:
			return dto.ProblemTestCaseMetadata{}, domain.ErrSubmissionTestCaseRequired
		case codes.Canceled:
			if ctx.Err() != nil {
				return dto.ProblemTestCaseMetadata{}, ctx.Err()
			}
			return dto.ProblemTestCaseMetadata{}, context.Canceled
		case codes.DeadlineExceeded, codes.Unavailable, codes.Internal:
			return dto.ProblemTestCaseMetadata{}, domain.ErrProblemServiceUnavailable.Wrap(err)
		default:
			return dto.ProblemTestCaseMetadata{}, domain.ErrProblemServiceUnavailable.Wrap(err)
		}
	}
	if response == nil || response.GetTestCount() <= 0 || response.GetVersion() <= 0 {
		return dto.ProblemTestCaseMetadata{}, domain.ErrSubmissionTestCaseRequired
	}

	return dto.ProblemTestCaseMetadata{
		ProblemID: problemID,
		TestCount: int(response.GetTestCount()),
		Version:   int(response.GetVersion()),
	}, nil
}
