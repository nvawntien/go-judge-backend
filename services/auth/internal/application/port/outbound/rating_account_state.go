package outbound

import (
	"context"

	"go-judge-system/services/auth/internal/domain/accountstate"
)

type RatingAccountSnapshotStore interface {
	ResolveRatingAccountSnapshot(context.Context, accountstate.RatingAccountRequest) (accountstate.AccountEvidence, error)
}
