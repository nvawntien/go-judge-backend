package user

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"strings"
)

type follow struct{ store outbound.FollowStore }

func NewFollow(s outbound.FollowStore) inbound.Follow { return follow{s} }
func followError(err error) error {
	if err == nil || errors.Is(err, domain.ErrUserNotFound) {
		return err
	}
	return domain.ErrInternalServer.Wrap(err)
}
func (f follow) edge(ctx context.Context, a auth.Claims, t dto.FollowTarget, set *bool) (dto.FollowState, error) {
	var empty dto.FollowState
	id, err := uuid.Parse(a.UserID)
	if err != nil || id == uuid.Nil || id.String() != a.UserID || !a.Role.AtLeast(rbac.RoleUser) {
		return empty, domain.ErrInvalidOrExpiredToken
	}
	if t.Username == "" || strings.TrimSpace(t.Username) != t.Username {
		return empty, domain.ErrUserNotFound
	}
	var present bool
	if set == nil {
		present, err = f.store.Following(ctx, a.UserID, t.Username)
	} else {
		present, err = f.store.SetFollowing(ctx, a.UserID, t.Username, *set)
	}
	if err != nil {
		return empty, followError(err)
	}
	return dto.FollowState{Following: present}, nil
}
func (f follow) State(ctx context.Context, a auth.Claims, t dto.FollowTarget) (dto.FollowState, error) {
	return f.edge(ctx, a, t, nil)
}
func (f follow) Add(ctx context.Context, a auth.Claims, t dto.FollowTarget) (dto.FollowState, error) {
	on := true
	return f.edge(ctx, a, t, &on)
}
func (f follow) Remove(ctx context.Context, a auth.Claims, t dto.FollowTarget) (dto.FollowState, error) {
	on := false
	return f.edge(ctx, a, t, &on)
}
func (f follow) List(ctx context.Context, t dto.FollowTarget, q dto.ConnectionQuery) (dto.Connections, error) {
	const size = 20
	if t.Username == "" || q.Direction != "followers" && q.Direction != "following" {
		return dto.Connections{}, domain.ErrUserNotFound
	}
	names, err := f.store.ListConnections(ctx, t.Username, q.Direction == "followers", q.After, size+1)
	if err != nil {
		return dto.Connections{}, followError(err)
	}
	result := dto.Connections{Usernames: names}
	if len(names) > size {
		result.Usernames = names[:size]
		result.Next = names[size-1]
	}
	return result, nil
}
