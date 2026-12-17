package postgres

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

var _ outbound.ContestSubmissionMetadataRepository = (*ContestReservationRepository)(nil)

const reservationMetadataAnchor = `SELECT revision, COALESCE(current_operation_id::text, '') FROM problem_contest_reservations WHERE contest_id = $1 FOR SHARE`
const reservationMetadataProblem = `SELECT id, title, title_slug, track, time_limit, memory_limit, deleted_at FROM problems WHERE id = $1 FOR SHARE`

// GetSubmissionMetadata requires trusted admission authorization in the use case.
// Hidden is deliberately not read or mutated: an authorized contest admission is
// a separate, bound metadata path; it cannot publish or reveal statement content.
func (r *ContestReservationRepository) GetSubmissionMetadata(ctx context.Context, a reservation.Admission) (reservation.SubmissionMetadata, error) {
	if err := a.Validate(); err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	result, err := r.getSubmissionMetadata(ctx, a)
	return result, reservationError(err)
}
func (r *ContestReservationRepository) getSubmissionMetadata(ctx context.Context, a reservation.Admission) (reservation.SubmissionMetadata, error) {
	// PostgreSQL disallows row locking in a read-only transaction. This transaction
	// only reads, but takes share locks to serialize with scheduling and mutations.
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	defer tx.Rollback()
	var revision int64
	var operation string
	err = tx.QueryRowContext(ctx, reservationMetadataAnchor, a.ContestID).Scan(&revision, &operation)
	if errors.Is(err, sql.ErrNoRows) {
		return reservation.SubmissionMetadata{}, domain.ErrProblemNotFound
	}
	if err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	if revision != a.ScheduleRevision || operation == "" {
		return reservation.SubmissionMetadata{}, reservation.ErrConflict
	}
	_, evidence, err := readReservation(ctx, tx, operation)
	if err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	if evidence == nil || evidence.ContestID != a.ContestID || evidence.Revision != revision {
		return reservation.SubmissionMetadata{}, domain.ErrInternalServer
	}
	if !slices.Contains(evidence.ConfirmedProblemIDs, a.ProblemID) || a.AdmittedAt.Before(evidence.StartsAt) || !a.AdmittedAt.Before(evidence.EndsAt) {
		return reservation.SubmissionMetadata{}, reservation.ErrConflict
	}
	var result reservation.SubmissionMetadata
	var track string
	var deleted sql.NullTime
	err = tx.QueryRowContext(ctx, reservationMetadataProblem, a.ProblemID).Scan(&result.ID, &result.Title, &result.Slug, &track, &result.TimeLimit, &result.MemoryLimit, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return reservation.SubmissionMetadata{}, domain.ErrProblemNotFound
	}
	if err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	if result.ID != a.ProblemID || deleted.Valid || track != string(contenttrack.DSA) {
		return reservation.SubmissionMetadata{}, domain.ErrProblemNotFound
	}
	var owner string
	err = tx.QueryRowContext(ctx, `SELECT contest_id::text FROM problem_contest_reservation_claims WHERE problem_id = $1`, a.ProblemID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return reservation.SubmissionMetadata{}, reservation.ErrConflict
	}
	if err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	if owner != a.ContestID {
		return reservation.SubmissionMetadata{}, reservation.ErrConflict
	}
	var now time.Time
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	if now.Before(evidence.StartsAt) || a.AdmittedAt.After(now) {
		return reservation.SubmissionMetadata{}, reservation.ErrConflict
	}
	if result.TimeLimit <= 0 || math.IsNaN(result.TimeLimit) || math.IsInf(result.TimeLimit, 0) || result.MemoryLimit <= 0 || result.MemoryLimit > math.MaxInt32 {
		return reservation.SubmissionMetadata{}, domain.ErrInternalServer
	}
	result.Track = contenttrack.DSA
	if err = tx.Commit(); err != nil {
		return reservation.SubmissionMetadata{}, err
	}
	return result, nil
}
