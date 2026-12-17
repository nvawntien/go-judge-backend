package inbound

import (
	"context"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/domain"
	"time"
)

type PracticeActivity interface {
	RecordContest(ctx context.Context, judged dto.Evidence, contestID string, admitted, completed time.Time, accepted bool) error
	RecordSuccess(context.Context, dto.Evidence, contenttrack.Track, time.Time) error
}

type AchievementReader interface {
	ReadAchievements(context.Context, domain.Actor) (domain.Achievements, error)
}
