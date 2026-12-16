package outbound

import (
	"context"

	"go-judge-system/services/notification/internal/domain/entity"
)

// PremiumMailStore consumes a one-use right. The attempt is never re-leased.
type PremiumMailStore interface {
	Pending(context.Context) (entity.PremiumMail, bool, error)
	Admit(context.Context, entity.PremiumMail, entity.Fence, bool) (bool, error)
	Finish(context.Context, entity.Fence, entity.Outcome) error
}
