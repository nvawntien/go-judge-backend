package outbound

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/domain/accountstate"
	"time"
)

// The primary read must return current state and its authoritative observation
// time together, including for an absent account. No private account fields.
type ReviewAccountStateReader interface {
	ObserveCurrentAccountState(context.Context, uuid.UUID) (accountstate.Current, time.Time, error)
}
