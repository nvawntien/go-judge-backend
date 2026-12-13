package application

import (
	"context"
	"go-judge-system/services/contest/internal/domain"
	"time"
)

type RatingHistory struct {
	ContestID         string
	ApplicationID     string
	RatingInputID     string
	StandingsRevision int64
	Algorithm         string
	AppliedAt         string
	Change            domain.RatingChange
}

type RatingReadStore interface {
	UserRating(context.Context, string) (*domain.UserRating, error)
	UserRatingHistory(context.Context, string, int, int) ([]RatingHistory, int64, error)
	ContestRatings(context.Context, string) (*domain.RatingApplication, error)
}

// Profile reads preserve Auth-owned visibility. An unavailable adapter must not
// become an alternate public account/visibility path.
type RatingProfileVisibility interface {
	Visible(context.Context, string) (bool, error)
}

type RatingQueries struct {
	read       RatingReadStore
	visibility RatingProfileVisibility
}

func NewRatingQueries(read RatingReadStore, visibility RatingProfileVisibility) *RatingQueries {
	return &RatingQueries{read, visibility}
}
func (q *RatingQueries) Contest(ctx context.Context, id string) (*domain.RatingApplication, error) {
	if !domain.IsCanonicalUUID(id) {
		return nil, ErrInvalid
	}
	return q.read.ContestRatings(ctx, id)
}
func (q *RatingQueries) User(ctx context.Context, id string) (*domain.UserRating, error) {
	if err := q.authorize(ctx, id); err != nil {
		return nil, err
	}
	return q.read.UserRating(ctx, id)
}
func (q *RatingQueries) History(ctx context.Context, id string, page, size int) ([]RatingHistory, int64, error) {
	if page < 1 || page > 1000000 || size < 1 || size > 100 {
		return nil, 0, ErrInvalid
	}
	if err := q.authorize(ctx, id); err != nil {
		return nil, 0, err
	}
	return q.read.UserRatingHistory(ctx, id, size, (page-1)*size)
}
func (q *RatingQueries) authorize(ctx context.Context, id string) error {
	if !domain.IsCanonicalUUID(id) {
		return ErrInvalid
	}
	if q.visibility == nil {
		return ErrUnavailable
	}
	visible, err := q.visibility.Visible(ctx, id)
	if err != nil {
		return ErrUnavailable
	}
	if !visible {
		return ErrNotFound
	}
	return nil
}

// RatingCursor orders pending applications without making eligibility failures
// permanent. A zero cursor starts a new sweep; it carries no account evidence.
type RatingCursor struct {
	FinalizedAt time.Time
	ContestID   string
}
