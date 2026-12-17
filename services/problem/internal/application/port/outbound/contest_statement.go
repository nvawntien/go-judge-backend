package outbound

import (
	"context"

	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
	"go-judge-system/services/problem/internal/domain/entity"
)

type ContestStatementAuthority interface {
	AuthorizeStatement(context.Context, reservation.StatementRequest) (reservation.StatementAccess, error)
}

// CurrentStatementAccount resolves only the VERIFIED claims username against
// existing Auth public-user eligibility on EVERY request; no cached role grant.
type CurrentStatementAccount interface {
	ResolveCurrentAccount(context.Context, string) (string, error)
}

type ContestStatementRepository interface {
	GetContestStatement(context.Context, reservation.StatementAccess) (*entity.Problem, error)
}
