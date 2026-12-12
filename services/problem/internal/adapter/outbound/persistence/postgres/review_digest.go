package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	digest "go-judge-system/services/problem/internal/domain/reviewdigest"
)

// ReviewDigestRepository is dormant. The caller must supply the owning PRIMARY
// database, with the separately promoted candidate schema. It never runs DDL.
// NewReviewDigestRepository deliberately has no success-capable queue source:
// this baseline has neither authoritative review transitions nor Quiz coverage.
type ReviewDigestRepository struct {
	db       *sql.DB
	clock    digest.Clock
	observe  reviewDigestObserver
	nowQuery string
}

type reviewDigestObservation struct {
	StatementStarted digest.Instant
	ObservedAt       digest.Instant
	ProblemCount     int64
	QuizCount        int64
	MVCCSnapshot     string
}

// Unexported and transaction-bound: fixture implementations can exercise actual
// persistence, but cannot be installed through the production constructor.
type reviewDigestObserver func(context.Context, *sql.Tx, digest.Binding) (reviewDigestObservation, error)

func NewReviewDigestRepository(primary *sql.DB, clock digest.Clock) *ReviewDigestRepository {
	return &ReviewDigestRepository{db: primary, clock: clock, nowQuery: reviewDigestNowSQL,
		observe: func(context.Context, *sql.Tx, digest.Binding) (reviewDigestObservation, error) {
			return reviewDigestObservation{}, digest.ErrUnavailable
		}}
}

// NewAuditedReviewDigestRepository uses a single owning SQL observation for
// the audit and both counts. Missing or inconsistent evidence remains unavailable.
func NewAuditedReviewDigestRepository(primary *sql.DB, clock digest.Clock) *ReviewDigestRepository {
	return &ReviewDigestRepository{db: primary, clock: clock, nowQuery: reviewDigestNowSQL, observe: observeReviewLifecycleQueue}
}

const reviewDigestNowSQL = `WITH sample AS MATERIALIZED (SELECT clock_timestamp() AS t)
SELECT floor(extract(epoch FROM t))::bigint,
 ((extract(epoch FROM t) - floor(extract(epoch FROM t))) * 1000000000)::integer FROM sample`

const reviewDigestInsertSQL = `INSERT INTO public.review_digest_requests
 (request_id, caller, purpose, due_seconds, due_nanos, expires_seconds, expires_nanos)
 VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (request_id) DO NOTHING`

const reviewDigestReadSQL = `SELECT caller, purpose, due_seconds, due_nanos, state,
 snapshot_id::text, statement_seconds, statement_nanos, observed_seconds, observed_nanos,
 expires_seconds, expires_nanos, problem_count, quiz_count, mvcc_snapshot
 FROM public.review_digest_requests WHERE request_id=$1 FOR UPDATE`

const reviewDigestSaveSQL = `UPDATE public.review_digest_requests SET state='ready', snapshot_id=$2,
 statement_seconds=$3, statement_nanos=$4, observed_seconds=$5, observed_nanos=$6,
 problem_count=$7, quiz_count=$8, mvcc_snapshot=$9 WHERE request_id=$1 AND state='prepared'`

type reviewDigestRow struct {
	binding                              digest.Binding
	state                                string
	id                                   sql.NullString
	startS, startN, observedS, observedN sql.NullInt64
	expires                              digest.Instant
	problems, quizzes                    sql.NullInt64
	mvcc                                 sql.NullString
}

func readReviewDigest(ctx context.Context, tx *sql.Tx, b digest.Binding) (reviewDigestRow, error) {
	r := reviewDigestRow{binding: digest.Binding{RequestID: b.RequestID}}
	err := tx.QueryRowContext(ctx, reviewDigestReadSQL, b.RequestID).Scan(
		&r.binding.Caller, &r.binding.Purpose, &r.binding.Due.Seconds, &r.binding.Due.Nanos,
		&r.state, &r.id, &r.startS, &r.startN, &r.observedS, &r.observedN,
		&r.expires.Seconds, &r.expires.Nanos, &r.problems, &r.quizzes, &r.mvcc)
	if err != nil {
		return r, reviewDigestStorageError(ctx, err)
	}
	if r.binding != b {
		return r, digest.ErrFailedPrecondition
	}
	return r, nil
}

func reviewDigestStorageError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return digest.ErrUnavailable // Never return/log a driver message or request binding.
}

type reviewDigestQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (r *ReviewDigestRepository) databaseNow(ctx context.Context, q reviewDigestQuerier) (time.Time, error) {
	return reviewDigestReadClock(ctx, q, r.nowQuery)
}

func reviewDigestReadClock(ctx context.Context, q reviewDigestQuerier, query string) (time.Time, error) {
	var stamp digest.Instant
	if err := q.QueryRowContext(ctx, query).Scan(&stamp.Seconds, &stamp.Nanos); err != nil {
		return time.Time{}, reviewDigestStorageError(ctx, err)
	}
	if stamp.Validate() != nil {
		return time.Time{}, digest.ErrUnavailable
	}
	return stamp.Time(), nil
}

func (r *ReviewDigestRepository) checkWindow(ctx context.Context, q reviewDigestQuerier, b digest.Binding) error {
	if _, err := digest.Window(r.clock.Now(), b.Due); err != nil {
		return err
	}
	now, err := r.databaseNow(ctx, q)
	if err != nil {
		return err
	}
	_, err = digest.Window(now, b.Due)
	return err
}

func (r *ReviewDigestRepository) bind(ctx context.Context, b digest.Binding, expires digest.Instant) error {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return reviewDigestStorageError(ctx, err)
	}
	defer tx.Rollback()
	if err = r.checkWindow(ctx, tx, b); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, reviewDigestInsertSQL, b.RequestID, b.Caller, b.Purpose,
		b.Due.Seconds, b.Due.Nanos, expires.Seconds, expires.Nanos); err != nil {
		return reviewDigestStorageError(ctx, err)
	}
	if _, err = readReviewDigest(ctx, tx, b); err != nil {
		return err
	}
	// A commit error is uncertainty, never permission to generate another request.
	if err = tx.Commit(); err != nil {
		return reviewDigestStorageError(ctx, err)
	}
	return nil
}

func (r *ReviewDigestRepository) GetOrCreate(ctx context.Context, b digest.Binding) (digest.Snapshot, error) {
	var zero digest.Snapshot
	if err := b.Validate(); err != nil {
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if r == nil || r.db == nil || r.clock == nil || r.observe == nil {
		return zero, digest.ErrUnavailable
	}
	expires, err := digest.Window(r.clock.Now(), b.Due)
	if err != nil {
		return zero, err
	}
	if err = r.bind(ctx, b, expires); err != nil {
		return zero, err
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return zero, reviewDigestStorageError(ctx, err)
	}
	defer tx.Rollback()
	row, err := readReviewDigest(ctx, tx, b) // Waits for any unresolved previous materialization on PRIMARY.
	if err != nil {
		return zero, err
	}
	if row.expires != expires {
		return zero, digest.ErrUnavailable
	}
	if err = r.checkWindow(ctx, tx, b); err != nil {
		return zero, err
	}
	var snapshot digest.Snapshot
	switch row.state {
	case "evicted":
		return zero, digest.ErrFailedPrecondition
	case "ready":
		if !row.id.Valid || !row.observedS.Valid || !row.observedN.Valid || !row.problems.Valid || !row.quizzes.Valid ||
			!row.startS.Valid || !row.startN.Valid || !row.mvcc.Valid ||
			row.startN.Int64 < 0 || row.startN.Int64 > 999999999 || row.observedN.Int64 < 0 || row.observedN.Int64 > 999999999 {
			return zero, digest.ErrUnavailable
		}
		snapshot = digest.Snapshot{ID: row.id.String, ObservedAt: digest.Instant{Seconds: row.observedS.Int64, Nanos: int32(row.observedN.Int64)},
			ExpiresAt: row.expires, ProblemCount: row.problems.Int64, QuizCount: row.quizzes.Int64}
		observation := reviewDigestObservation{StatementStarted: digest.Instant{Seconds: row.startS.Int64, Nanos: int32(row.startN.Int64)},
			ObservedAt: snapshot.ObservedAt, ProblemCount: snapshot.ProblemCount, QuizCount: snapshot.QuizCount, MVCCSnapshot: row.mvcc.String}
		if err = validateReviewDigestObservation(b, expires, observation); err != nil {
			if errors.Is(err, digest.ErrOutOfRange) {
				return zero, err
			}
			return zero, digest.ErrUnavailable // Corrupt stored evidence is not a caller precondition.
		}
	case "prepared":
		observation, observeErr := r.observe(ctx, tx, b)
		if observeErr != nil {
			return zero, reviewDigestStorageError(ctx, observeErr)
		}
		if err = validateReviewDigestObservation(b, expires, observation); err != nil {
			return zero, err
		}
		snapshot = digest.Snapshot{ID: uuid.NewString(), ObservedAt: observation.ObservedAt, ExpiresAt: expires,
			ProblemCount: observation.ProblemCount, QuizCount: observation.QuizCount}
		if err = snapshot.Validate(b); err != nil {
			return zero, err
		}
		result, saveErr := tx.ExecContext(ctx, reviewDigestSaveSQL, b.RequestID, snapshot.ID,
			observation.StatementStarted.Seconds, observation.StatementStarted.Nanos, snapshot.ObservedAt.Seconds, snapshot.ObservedAt.Nanos,
			snapshot.ProblemCount, snapshot.QuizCount, observation.MVCCSnapshot)
		if saveErr != nil {
			return zero, reviewDigestStorageError(ctx, saveErr)
		}
		if changed, e := result.RowsAffected(); e != nil || changed != 1 {
			return zero, digest.ErrUnavailable
		}
	default:
		return zero, digest.ErrUnavailable
	}
	if err = snapshot.Validate(b); err != nil {
		return zero, err
	}
	if err = r.checkWindow(ctx, tx, b); err != nil {
		return zero, err
	}
	if err = tx.Commit(); err != nil {
		return zero, reviewDigestStorageError(ctx, err)
	}
	// A response after a cutoff/clock disagreement cannot be called successful.
	// The immutable committed evidence remains present even if this check fails.
	if err = r.checkWindow(ctx, r.db, b); err != nil {
		return zero, err
	}
	if err = ctx.Err(); err != nil {
		return zero, err
	}
	return snapshot, nil
}

func validateReviewDigestObservation(b digest.Binding, expires digest.Instant, o reviewDigestObservation) error {
	if o.StatementStarted.Validate() != nil || o.ObservedAt.Validate() != nil ||
		o.StatementStarted.Compare(b.Due) < 0 || o.StatementStarted.Compare(o.ObservedAt) > 0 ||
		o.ObservedAt.Compare(expires) >= 0 || len(o.MVCCSnapshot) == 0 || len(o.MVCCSnapshot) > 4096 {
		return digest.ErrFailedPrecondition
	}
	if o.ProblemCount < 0 || o.QuizCount < 0 || o.ProblemCount > 9007199254740991 || o.QuizCount > 9007199254740991 {
		return digest.ErrOutOfRange
	}
	return nil
}

// EvictExpired removes payload only after the real database clock reaches the
// exclusive cutoff. It deliberately ignores the window-test nowQuery override;
// the candidate database trigger independently enforces the same authority.
// Request binding and snapshot identity remain globally reserved; no
// cleanup/delete is exposed.
// This dormant maintenance operation has no scheduler or runtime registration.
func (r *ReviewDigestRepository) EvictExpired(ctx context.Context, requestID string) error {
	if err := digest.ValidateUUID(requestID); err != nil {
		return err
	}
	if r == nil || r.db == nil {
		return digest.ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return reviewDigestStorageError(ctx, err)
	}
	defer tx.Rollback()
	var seconds int64
	var nanos int32
	var state string
	err = tx.QueryRowContext(ctx, `SELECT expires_seconds, expires_nanos, state FROM public.review_digest_requests WHERE request_id=$1 FOR UPDATE`, requestID).Scan(&seconds, &nanos, &state)
	if err != nil {
		return reviewDigestStorageError(ctx, err)
	}
	if state == "evicted" {
		return nil
	}
	now, err := reviewDigestReadClock(ctx, tx, reviewDigestNowSQL)
	if err != nil {
		return err
	}
	if digest.NewInstant(now).Compare(digest.Instant{Seconds: seconds, Nanos: nanos}) < 0 {
		return digest.ErrFailedPrecondition
	}
	_, err = tx.ExecContext(ctx, `UPDATE public.review_digest_requests SET state='evicted', problem_count=NULL, quiz_count=NULL WHERE request_id=$1`, requestID)
	if err != nil {
		return reviewDigestStorageError(ctx, err)
	}
	if err = tx.Commit(); err != nil {
		return reviewDigestStorageError(ctx, err)
	}
	return nil
}
