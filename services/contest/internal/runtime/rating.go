package runtime

import (
	"context"
	"errors"
	"time"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
	"go.uber.org/zap"
)

const ratingBatchSize = 20

// One bounded step of the existing lifecycle ticker. Cursor advancement records
// traversal only; normal application remains transactional and contest-idempotent.
func ratingTick(ctx context.Context, cursor *application.RatingCursor,
	due func(context.Context, application.RatingCursor, int) ([]application.RatingCursor, error),
	apply func(context.Context, string) (domain.RatingApplication, error), log *zap.Logger) {
	if ctx.Err() != nil {
		return
	}
	budget, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	query, cancelQuery := context.WithTimeout(budget, 2*time.Second)
	batch, err := due(query, *cursor, ratingBatchSize)
	cancelQuery()
	if err != nil {
		if ctx.Err() == nil {
			log.Warn("Contest pending rating query failed", zap.String("event", "service.diagnostic"), zap.String("dependency", "postgres"), zap.String("error_type", "storage"), zap.String("outcome", "retry"))
		}
		return // Do not skip unseen candidates on a failed query.
	}
	if len(batch) == 0 {
		*cursor = application.RatingCursor{}
		return
	}
	for _, candidate := range batch {
		if budget.Err() != nil {
			return
		}
		_, err := apply(budget, candidate.ContestID)
		*cursor = candidate // Includes unavailable eligibility; retry on the next sweep.
		if err != nil && ctx.Err() == nil {
			category := "application"
			if errors.Is(err, application.ErrUnavailable) {
				category = "dependency"
			}
			log.Warn("Contest rating application remains pending", zap.String("event", "service.diagnostic"), zap.String("dependency", "unknown"), zap.String("error_type", category), zap.String("outcome", "retry"))
		} else if err == nil {
			log.Info("Contest rating application committed or recovered", zap.String("event", "service.diagnostic"), zap.String("outcome", "success"))
		}
	}
}
