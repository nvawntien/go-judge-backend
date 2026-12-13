package review

import (
	"context"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
)

// CurrentAccess uses session-checked claims and the same primary snapshot as
// the immutable decision. Community supports DSA only, even for staff.
type CurrentAccess struct{}

func (CurrentAccess) Evaluate(ctx context.Context, actor moderationdetail.Actor, subject moderationdetail.Subject) (moderationdetail.Access, error) {
	if err := ctx.Err(); err != nil {
		return moderationdetail.Access{}, err
	}
	if err := actor.Validate(); err != nil {
		return moderationdetail.Access{}, err
	}
	track, ok := contenttrack.Parse(subject.Track)
	if !ok || !moderationdetail.ValidID(subject.AuthorID) || !moderationdetail.ValidID(subject.ContentID) {
		return moderationdetail.Access{}, moderationdetail.ErrUnavailable
	}
	staff := actor.Role.AtLeast(rbac.RoleModerator)
	return moderationdetail.Access{
		StaffAuthorized: staff,
		Visible:         !subject.Hidden && (actor.UserID == subject.AuthorID || staff),
		TrackAllowed:    track == contenttrack.DSA && contenttrack.TrackAccess(track, actor.Role, time.Time{}, time.Now()) == contenttrack.Full,
	}, nil
}
