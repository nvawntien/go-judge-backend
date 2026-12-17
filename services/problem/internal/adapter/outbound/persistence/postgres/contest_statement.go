package postgres

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
	"go-judge-system/services/problem/internal/domain/entity"
)

var _ outbound.ContestStatementRepository = (*ContestReservationRepository)(nil)

// Explicit public statement projection: no author, official testcase, storage or
// reference data. Hidden is retained only to preserve canonical visibility.
const contestStatementProblem = `SELECT id, title_slug, title, description, input_format, output_format, difficulty, examples, constraints, hints, time_limit, memory_limit, track, is_hidden, created_at, updated_at, deleted_at FROM problems WHERE id = $1 FOR SHARE`
const contestStatementClaim = `SELECT contest_id::text FROM problem_contest_reservation_claims WHERE problem_id = $1`

// Match loadTagsByProblemIDs, including inactive but undeleted tags.
const contestStatementTags = `SELECT tags.id, tags.name, tags.slug, COALESCE(tags.description, ''), tags.is_active, tags.created_at, tags.updated_at FROM problem_tags JOIN tags ON tags.id = problem_tags.tag_id WHERE problem_tags.problem_id = $1 AND tags.deleted_at IS NULL ORDER BY tags.name ASC`

// GetContestStatement accepts only an access freshly obtained from the trusted
// Contest authority by the application. It grants no practice visibility.
func (r *ContestReservationRepository) GetContestStatement(ctx context.Context, a reservation.StatementAccess) (*entity.Problem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := a.Validate(a.StatementRequest); err != nil {
		return nil, err
	}
	if r == nil || r.db == nil {
		return nil, domain.ErrInternalServer
	}
	p, err := r.getContestStatement(ctx, a)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		// Keep infrastructure details (including JSON values) out of public errors.
		for _, known := range []error{domain.ErrPermissionDenied, domain.ErrProblemNotFound, reservation.ErrConflict, context.Canceled, context.DeadlineExceeded} {
			if errors.Is(err, known) {
				return nil, known
			}
		}
		return nil, domain.ErrInternalServer
	}
	return p, nil
}

func (r *ContestReservationRepository) getContestStatement(ctx context.Context, a reservation.StatementAccess) (*entity.Problem, error) {
	// PostgreSQL row locks require a writable transaction, although we only read.
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var revision int64
	var operation string
	err = tx.QueryRowContext(ctx, reservationMetadataAnchor, a.ContestID).Scan(&revision, &operation)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrProblemNotFound
	}
	if err != nil {
		return nil, err
	}
	if revision != a.ScheduleRevision || operation == "" {
		return nil, reservation.ErrConflict
	}
	_, evidence, err := readReservation(ctx, tx, operation)
	if err != nil {
		return nil, err
	}
	if evidence == nil || evidence.ContestID != a.ContestID || evidence.Revision != revision {
		return nil, domain.ErrInternalServer
	}
	if !slices.Contains(evidence.ConfirmedProblemIDs, a.ProblemID) || !a.StartsAt.Equal(evidence.StartsAt) || !a.EndsAt.Equal(evidence.EndsAt) {
		return nil, reservation.ErrConflict
	}
	var dao ProblemDAO
	err = tx.QueryRowContext(ctx, contestStatementProblem, a.ProblemID).Scan(&dao.ID, &dao.TitleSlug, &dao.Title, &dao.Description, &dao.InputFormat, &dao.OutputFormat, &dao.Difficulty, &dao.Examples, &dao.Constraints, &dao.Hints, &dao.TimeLimit, &dao.MemoryLimit, &dao.Track, &dao.IsHidden, &dao.CreatedAt, &dao.UpdatedAt, &dao.DeletedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrProblemNotFound
	}
	if err != nil {
		return nil, err
	}
	if dao.ID != a.ProblemID || dao.Track != contenttrack.DSA || dao.DeletedAt.Valid {
		return nil, domain.ErrProblemNotFound
	}
	var owner string
	err = tx.QueryRowContext(ctx, contestStatementClaim, a.ProblemID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, reservation.ErrConflict
	}
	if err != nil {
		return nil, err
	}
	if owner != a.ContestID {
		return nil, reservation.ErrConflict
	}
	var now time.Time
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, err
	}
	// StartsAt is inclusive. EndsAt binds the schedule but never expires a read.
	if now.Before(a.StartsAt) || now.Before(a.EvaluatedAt) {
		return nil, reservation.ErrConflict
	}
	rows, err := tx.QueryContext(ctx, contestStatementTags, a.ProblemID)
	if err != nil {
		return nil, err
	}
	tags := make([]entity.Tag, 0)
	for rows.Next() {
		var tag entity.Tag
		if err = rows.Scan(&tag.ID, &tag.Name, &tag.Slug, &tag.Description, &tag.IsActive, &tag.CreatedAt, &tag.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		tags = append(tags, tag)
	}
	err = rows.Err()
	closeErr := rows.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	return toProblemEntity(&dao, tags), nil
}
