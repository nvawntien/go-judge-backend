package outbound

import (
	"context"
	"github.com/google/uuid"
	"time"
)

type Audience interface {
	Followers(context.Context, uuid.UUID, time.Time) ([]uuid.UUID, error)
}
