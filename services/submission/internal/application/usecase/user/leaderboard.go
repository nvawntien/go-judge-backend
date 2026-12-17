package user

import (
	"context"
	"strings"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/application/dto"
	inbound "go-judge-system/services/submission/internal/application/port/inbound/user"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain"
	"go-judge-system/services/submission/internal/domain/entity"
)

type leaderboard struct {
	problems outbound.ProblemReader
	handles  outbound.PublicHandles
	repo     outbound.LeaderboardReader
	now      func() time.Time
}

func NewLeaderboard(problems outbound.ProblemReader, handles outbound.PublicHandles, repo outbound.LeaderboardReader) inbound.Leaderboard {
	return &leaderboard{problems, handles, repo, time.Now}
}

func (u *leaderboard) Execute(ctx context.Context, actor auth.Claims, q dto.BoardQuery) (dto.Leaderboard, error) {
	var empty dto.Leaderboard
	if strings.TrimSpace(actor.UserID) == "" || !actor.Role.AtLeast(rbac.RoleUser) {
		return empty, domain.ErrSubmissionUnauthenticated
	}
	if q.ProblemID <= 0 {
		return empty, domain.ErrInvalidProblemID
	}
	if q.SubmissionID != nil && *q.SubmissionID <= 0 {
		return empty, domain.ErrInvalidSubmissionID
	}
	if lang, ok := entity.ParseLanguage(q.Language); !ok || !lang.IsExecutable() {
		return empty, domain.ErrInvalidLanguage
	}
	p, err := u.problems.GetProblem(ctx, q.ProblemID, dto.ProblemActor{UserID: actor.UserID, Role: actor.Role, PremiumUntil: actor.PremiumUntil})
	if err != nil {
		return empty, err
	}
	if p.ID != q.ProblemID || !p.Track.Valid() || !allowsPractice(p, actor, u.now()) {
		return empty, domain.ErrProblemNotFound
	}
	results, comparison, err := u.repo.ReadBoard(ctx, q, actor.UserID, p.Track)
	if err != nil {
		return empty, domain.ErrInternalServer.Wrap(err)
	}
	if q.SubmissionID != nil && comparison == nil {
		return empty, domain.ErrSubmissionNotFound
	}
	seen := map[string]bool{}
	var names []string
	for _, r := range results {
		if r.Username != "" && !seen[r.Username] {
			seen[r.Username] = true
			names = append(names, r.Username)
		}
	}
	visible, err := u.handles.ResolveHandles(ctx, names)
	if err != nil {
		return empty, err
	}
	if !allowsPractice(p, actor, u.now()) {
		return empty, domain.ErrProblemNotFound
	}
	out := dto.Leaderboard{Items: make([]dto.BoardEntry, 0, len(results)), Comparison: comparison}
	for _, r := range results {
		entry := dto.BoardEntry{Rank: r.Rank, Runtime: r.Runtime, Memory: r.Memory}
		if r.UserID != "" && visible[r.Username] == r.UserID {
			entry.Username = r.Username
		}
		out.Items = append(out.Items, entry)
	}
	return out, nil
}
