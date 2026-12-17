package postgres

import (
	"context"
	"database/sql"
	"math"
	"slices"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

type RatingPublisher func(context.Context, *sql.Tx, domain.RatingApplication) error

var _ application.RatingTx = (*transaction)(nil)

func (t *transaction) RatingApplication() (*domain.RatingApplication, error) {
	return readBody[domain.RatingApplication](t, `SELECT body FROM contest_rating_applications WHERE contest_id=$1`, t.contestID)
}

func (t *transaction) LockRatings(users []string) ([]domain.UserRating, error) {
	users = slices.Clone(users)
	slices.Sort(users)
	result := make([]domain.UserRating, 0, len(users))
	for i, user := range users {
		if !domain.IsCanonicalUUID(user) || i > 0 && users[i-1] == user {
			return nil, application.ErrInvalid
		}
		// revision0 is the unrated seed; revision1 is the first applied contest.
		// Seed rows and their first history/application commit in the SAME transaction.
		if _, err := t.tx.ExecContext(t.ctx, `INSERT INTO contest_user_ratings(user_id,rating,revision,updated_at) VALUES($1,$2,0,clock_timestamp()) ON CONFLICT(user_id) DO NOTHING`, user, domain.InitialRating); err != nil {
			return nil, err
		}
		var rating domain.UserRating
		rating.UserID = user
		if err := t.tx.QueryRowContext(t.ctx, `SELECT rating,revision,updated_at FROM contest_user_ratings WHERE user_id=$1 FOR UPDATE`, user).Scan(&rating.Rating, &rating.Revision, &rating.UpdatedAt); err != nil {
			return nil, err
		}
		if rating.Revision == math.MaxInt64 {
			return nil, application.ErrUnavailable
		}
		result = append(result, rating)
	}
	return result, nil
}

func (t *transaction) SaveRatingApplication(v domain.RatingApplication) error {
	if v.ContestID != t.contestID {
		return application.ErrConflict
	}
	return t.writeBody(v, `INSERT INTO contest_rating_applications(contest_id,application_id,rating_input_id,standings_revision,body) VALUES($1,$2,$3,$4,$5::jsonb)`, t.contestID, v.ID, v.RatingInputID, v.StandingsRevision)
}
func (t *transaction) SaveRating(old domain.UserRating, change domain.RatingChange) error {
	if old.UserID != change.UserID || old.Rating != change.OldRating || change.NewRating != change.OldRating+change.Delta || old.Revision == math.MaxInt64 || change.UserRevision != old.Revision+1 {
		return application.ErrConflict
	}
	result, err := t.tx.ExecContext(t.ctx, `UPDATE contest_user_ratings SET rating=$2,revision=$3,updated_at=clock_timestamp() WHERE user_id=$1 AND rating=$4 AND revision=$5`, change.UserID, change.NewRating, change.UserRevision, old.Rating, old.Revision)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return application.ErrConflict
	}
	return t.writeBody(change, `INSERT INTO contest_rating_history(contest_id,user_id,user_revision,body) VALUES($1,$2,$3,$4::jsonb)`, t.contestID, change.UserID, change.UserRevision)
}
func (t *transaction) PublishRatingCompletion(v domain.RatingApplication) error {
	if t.publishRating == nil {
		return application.ErrUnavailable
	}
	return t.publishRating(t.ctx, t.tx, v)
}

func (t *transaction) FrozenOperations(snapshot string) ([]domain.ReconciledOperation, error) {
	return readBodies[domain.ReconciledOperation](t, `SELECT body FROM contest_admission_reconciliations WHERE contest_id=$1 AND snapshot_id=$2 ORDER BY operation_id`, t.contestID, snapshot)
}
