package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"go-judge-system/pkg/schema"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

// Construct using the owning Problem pool (GORM's DB() supplies the same pool).
// Candidate tables must be promoted by an owning Goose migration before use.
// This adapter never runs DDL and must only be called through the authorized use case.
type ContestReservationRepository struct{ db *sql.DB }

var _ outbound.ContestReservationRepository = (*ContestReservationRepository)(nil)

func NewContestReservationRepository(db *sql.DB) *ContestReservationRepository {
	return &ContestReservationRepository{db: db}
}

const reservationRead = `SELECT binding, evidence FROM problem_contest_reservation_operations WHERE operation_id = $1`
const reservationLockProblems = `SELECT id, track, deleted_at FROM problems WHERE id IN ($1,$2,$3,$4) ORDER BY id FOR UPDATE`

func (r *ContestReservationRepository) Apply(ctx context.Context, c reservation.Command) (reservation.Evidence, error) {
	if err := c.Validate(); err != nil {
		return reservation.Evidence{}, err
	}
	c = c.Canonical()
	result, err := r.apply(ctx, c)
	return result, reservationError(err)
}

func (r *ContestReservationRepository) apply(ctx context.Context, c reservation.Command) (reservation.Evidence, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return reservation.Evidence{}, err
	}
	defer tx.Rollback()
	// Stable rows serialize even absent keys. A failed operation leaves no anchor.
	if _, err = tx.ExecContext(ctx, `INSERT INTO problem_contest_reservation_operation_keys (operation_id) VALUES ($1) ON CONFLICT DO NOTHING`, c.OperationID); err != nil {
		return reservation.Evidence{}, err
	}
	var key string
	if err = tx.QueryRowContext(ctx, `SELECT operation_id::text FROM problem_contest_reservation_operation_keys WHERE operation_id = $1 FOR UPDATE`, c.OperationID).Scan(&key); err != nil {
		return reservation.Evidence{}, err
	}
	bound, prior, err := readReservation(ctx, tx, c.OperationID)
	if err != nil {
		return reservation.Evidence{}, err
	}
	if prior != nil {
		if !bound.Equal(c) {
			return reservation.Evidence{}, reservation.ErrConflict
		}
		// Recover original evidence before checking current track, time or revision.
		if err = tx.Commit(); err != nil {
			return reservation.Evidence{}, err
		}
		return *prior, nil
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO problem_contest_reservations (contest_id) VALUES ($1) ON CONFLICT DO NOTHING`, c.ContestID); err != nil {
		return reservation.Evidence{}, err
	}
	var revision int64
	var currentOperation string
	if err = tx.QueryRowContext(ctx, `SELECT revision, COALESCE(current_operation_id::text, '') FROM problem_contest_reservations WHERE contest_id = $1 FOR UPDATE`, c.ContestID).Scan(&revision, &currentOperation); err != nil {
		return reservation.Evidence{}, err
	}
	if revision != c.ExpectedRevision {
		return reservation.Evidence{}, reservation.ErrConflict
	}
	var current *reservation.Evidence
	if currentOperation != "" {
		_, current, err = readReservation(ctx, tx, currentOperation)
		if err != nil {
			return reservation.Evidence{}, err
		}
		if current == nil {
			return reservation.Evidence{}, domain.ErrInternalServer
		}
	} else if revision != 0 {
		return reservation.Evidence{}, domain.ErrInternalServer
	}
	// Reject unsupported selection replacement before acquiring any Problem locks.
	if current != nil && !slices.Equal(current.ConfirmedProblemIDs, c.ProblemIDs) {
		return reservation.Evidence{}, reservation.ErrConflict
	}
	ids := slices.Clone(c.ProblemIDs)
	slices.Sort(ids)
	query := reservationLockProblems
	if schema.ProblemRuntimeVersion() >= 15 {
		query = `SELECT id, track, deleted_at FROM problems WHERE id IN ($1,$2,$3,$4) AND judge_mode = '' ORDER BY id FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, query, ids[0], ids[1], ids[2], ids[3])
	if err != nil {
		return reservation.Evidence{}, err
	}
	count := 0
	for rows.Next() {
		var id int64
		var track string
		var deleted sql.NullTime
		if err = rows.Scan(&id, &track, &deleted); err != nil {
			rows.Close()
			return reservation.Evidence{}, err
		}
		if deleted.Valid || track != "dsa" {
			rows.Close()
			return reservation.Evidence{}, domain.ErrProblemNotFound
		}
		if count >= 4 || id != ids[count] {
			rows.Close()
			return reservation.Evidence{}, domain.ErrInternalServer
		}
		count++
	}
	err = rows.Err()
	closeErr := rows.Close()
	if err != nil {
		return reservation.Evidence{}, err
	}
	if closeErr != nil {
		return reservation.Evidence{}, closeErr
	}
	if count != 4 {
		return reservation.Evidence{}, domain.ErrProblemNotFound
	}
	// The owning Problem locks protect absent claims and serialize competing
	// contests, alongside the existing edit/delete/publish/hide mutation path.
	for _, id := range ids {
		var owner string
		err = tx.QueryRowContext(ctx, `SELECT contest_id::text FROM problem_contest_reservation_claims WHERE problem_id = $1`, id).Scan(&owner)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if revision != 0 {
				return reservation.Evidence{}, reservation.ErrConflict
			}
		case err != nil:
			return reservation.Evidence{}, err
		default:
			if revision == 0 || owner != c.ContestID {
				return reservation.Evidence{}, reservation.ErrConflict
			}
		}
	}
	var now time.Time
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return reservation.Evidence{}, err
	}
	if err = reservation.CheckTransition(c, revision, current, now); err != nil {
		return reservation.Evidence{}, err
	}
	evidence := c.Evidence()
	bindingJSON, err := json.Marshal(c)
	if err != nil {
		return reservation.Evidence{}, err
	}
	evidenceJSON, err := json.Marshal(evidence)
	if err != nil {
		return reservation.Evidence{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO problem_contest_reservation_operations (operation_id, contest_id, revision, binding, evidence) VALUES ($1,$2,$3,$4::jsonb,$5::jsonb)`, c.OperationID, c.ContestID, evidence.Revision, string(bindingJSON), string(evidenceJSON)); err != nil {
		return reservation.Evidence{}, err
	}
	if revision == 0 {
		// A single four-row INSERT plus the ledger and current pointer form one commit.
		if _, err = tx.ExecContext(ctx, `INSERT INTO problem_contest_reservation_claims (problem_id, contest_id) VALUES ($1,$5),($2,$5),($3,$5),($4,$5)`, ids[0], ids[1], ids[2], ids[3], c.ContestID); err != nil {
			return reservation.Evidence{}, err
		}
	}
	changed, err := tx.ExecContext(ctx, `UPDATE problem_contest_reservations SET revision = $2, current_operation_id = $3 WHERE contest_id = $1 AND revision = $4`, c.ContestID, evidence.Revision, c.OperationID, c.ExpectedRevision)
	if err != nil {
		return reservation.Evidence{}, err
	}
	n, err := changed.RowsAffected()
	if err != nil {
		return reservation.Evidence{}, err
	}
	if n != 1 {
		return reservation.Evidence{}, reservation.ErrConflict
	}
	if err = tx.Commit(); err != nil {
		return reservation.Evidence{}, err
	}
	return evidence, nil
}

func (r *ContestReservationRepository) Resolve(ctx context.Context, c reservation.Command) (*reservation.Evidence, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	c = c.Canonical()
	result, err := r.resolve(ctx, c)
	return result, reservationError(err)
}
func (r *ContestReservationRepository) resolve(ctx context.Context, c reservation.Command) (*reservation.Evidence, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	binding, evidence, err := readReservation(ctx, tx, c.OperationID)
	if err != nil {
		return nil, err
	}
	if evidence != nil && !binding.Equal(c) {
		return nil, reservation.ErrConflict
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return evidence, nil
}

func readReservation(ctx context.Context, tx *sql.Tx, operationID string) (reservation.Command, *reservation.Evidence, error) {
	var bindingJSON, evidenceJSON []byte
	err := tx.QueryRowContext(ctx, reservationRead, operationID).Scan(&bindingJSON, &evidenceJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return reservation.Command{}, nil, nil
	}
	if err != nil {
		return reservation.Command{}, nil, err
	}
	var binding reservation.Command
	var evidence reservation.Evidence
	if json.Unmarshal(bindingJSON, &binding) != nil || json.Unmarshal(evidenceJSON, &evidence) != nil || binding.Validate() != nil || binding.OperationID != operationID || !evidence.Matches(binding) {
		return reservation.Command{}, nil, domain.ErrInternalServer
	}
	return binding, &evidence, nil
}

func reservationError(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{domain.ErrInvalidInput, domain.ErrProblemNotFound, reservation.ErrConflict, domain.ErrInternalServer, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return known
		}
	}
	return domain.ErrInternalServer.Wrap(err)
}
