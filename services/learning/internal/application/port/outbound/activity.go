package outbound

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/domain"
	"time"
)

type ActivityLedger interface {
	RecordedActivity(context.Context, domain.Activity) (bool, error)
	RecordActivity(context.Context, domain.Activity, ...domain.Activity) error
	Achievements(context.Context, uuid.UUID, time.Time) (domain.Achievements, error)
}

type ActivityCatalog interface {
	Difficulty(context.Context, domain.Item, contenttrack.Track, string) (string, error)
}
