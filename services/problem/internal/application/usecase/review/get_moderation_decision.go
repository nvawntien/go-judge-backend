package review

import (
	"context"
	"errors"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
	"time"
)

type GetModerationDecision struct {
	repository outbound.ModerationDetailRepository
	access     outbound.ModerationDetailAccess
}

func NewGetModerationDecision(r outbound.ModerationDetailRepository, a outbound.ModerationDetailAccess) *GetModerationDecision {
	return &GetModerationDecision{repository: r, access: a}
}
func (u *GetModerationDecision) Get(ctx context.Context, actor moderationdetail.Actor, reviewID, decisionID string) (dto.ModerationDetail, error) {
	var zero dto.ModerationDetail
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if err := actor.Validate(); err != nil {
		return zero, err
	}
	if !moderationdetail.ValidID(reviewID) || !moderationdetail.ValidID(decisionID) {
		return zero, moderationdetail.ErrInvalid
	}
	if u == nil || u.repository == nil {
		return zero, moderationdetail.ErrUnavailable
	}
	r, err := u.repository.Read(ctx, reviewID, decisionID)
	if err != nil {
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		if errors.Is(err, moderationdetail.ErrNotFound) {
			return zero, moderationdetail.ErrNotFound
		}
		return zero, moderationdetail.ErrUnavailable
	}
	if r.Validate() != nil || r.ReviewID != reviewID || r.DecisionID != decisionID {
		return zero, moderationdetail.ErrUnavailable
	}
	if r.Deleted {
		return zero, moderationdetail.ErrNotFound
	}
	owner := actor.UserID == r.AuthorID
	if !owner && !actor.Role.AtLeast(rbac.RoleModerator) {
		return zero, moderationdetail.ErrNotFound
	}
	if u.access == nil {
		return zero, moderationdetail.ErrUnavailable
	}
	a, err := u.access.Evaluate(ctx, actor, r.AccessSubject())
	if err != nil {
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		return zero, moderationdetail.ErrUnavailable
	}
	if !owner && !a.StaffAuthorized {
		return zero, moderationdetail.ErrNotFound
	}
	if !a.Visible {
		return zero, moderationdetail.ErrNotFound
	}
	if !a.TrackAllowed {
		if owner {
			return zero, moderationdetail.ErrForbidden
		}
		return zero, moderationdetail.ErrNotFound
	}
	result := dto.ModerationDetail{ReviewID: r.ReviewID, DecisionID: r.DecisionID, ContentKind: r.Kind, Subject: r.Subject, Decision: r.Decision, ReasonCategory: r.Category, Reason: r.Reason, Comment: r.Comment, DecidedAt: r.DecidedAt.UTC().Format(time.RFC3339Nano)}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return result, nil
}

// UnavailableModerationDetailAccess is the explicit default until actual current
// permission/visibility/TrackAccess authority is accepted and implemented.
type UnavailableModerationDetailAccess struct{}

func (UnavailableModerationDetailAccess) Evaluate(context.Context, moderationdetail.Actor, moderationdetail.Subject) (moderationdetail.Access, error) {
	return moderationdetail.Access{}, moderationdetail.ErrUnavailable
}
