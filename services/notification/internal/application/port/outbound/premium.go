package outbound

import (
	"context"
	"github.com/google/uuid"
	"time"
)

type PremiumAuthority interface {
	CheckPremium(context.Context, uuid.UUID, uuid.UUID, string, time.Time) (bool, error)
}
