package postgres

import (
	"context"
	"database/sql"
	"time"

	observation "go-judge-system/services/submission/internal/application/usecase/revieweligibility"
	"go-judge-system/services/submission/internal/domain/entity"
)

type ReviewSolveObserver struct{ primary *sql.DB }

var _ observation.Reader = (*ReviewSolveObserver)(nil)

func NewReviewSolveObserver(primary *sql.DB) *ReviewSolveObserver {
	return &ReviewSolveObserver{primary: primary}
}

// The same current-status DISTINCT aggregate is used by owning profile stats.
// A statement timestamp binds the count to this statement's MVCC observation,
// rather than relabeling it with RPC completion time. No foreign database join.
const reviewSolveObservationSQL = `SELECT count(DISTINCT problem_id),
 count(*) FILTER (WHERE problem_id <= 0), statement_timestamp()
 FROM public.submissions WHERE user_id=$1 AND status=$2`

func (r *ReviewSolveObserver) Observe(ctx context.Context, request observation.Request) (observation.Observation, error) {
	if err := ctx.Err(); err != nil {
		return observation.Observation{}, err
	}
	if err := request.Validate(); err != nil {
		return observation.Observation{}, err
	}
	if r == nil || r.primary == nil {
		return observation.Observation{}, observation.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	result := observation.Observation{Request: request}
	var invalid int64
	err := r.primary.QueryRowContext(ctx, reviewSolveObservationSQL, request.AuthorID, string(entity.StatusAccepted)).Scan(&result.DistinctAccepted, &invalid, &result.ObservedAt)
	if err := ctx.Err(); err != nil {
		return observation.Observation{}, err
	}
	if err != nil || invalid != 0 || result.DistinctAccepted < 0 || result.ObservedAt.IsZero() || result.ObservedAt.Year() < 1 || result.ObservedAt.Year() > 9999 {
		return observation.Observation{}, observation.ErrUnavailable
	}
	result.ObservedAt = result.ObservedAt.UTC()
	return result, nil
}
