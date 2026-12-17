package outbound

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/learning/internal/domain"
	"time"
)

type ProfileSnapshot interface {
	ReadSnapshot(context.Context, uuid.UUID, time.Time) (domain.ProfileActivity, []int64, error)
}
type ProfileTags interface {
	SolvedTags(context.Context, []int64, bool) ([]domain.SolvedTag, error)
}
