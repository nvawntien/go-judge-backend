package postgres

// Candidate only. No service composition or frozen interface imports this helper.
import (
	"context"
	"crypto/sha256"
	"errors"
	"math"
	"sort"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain"
)

const digestLockNamespace int32 = 1313821769

// DigestRequestID exactly preserves Member3's dailyID(date,"counts"/"directory").
func DigestRequestID(date, kind string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("moderator_daily/"+date+"/"+kind))
}
func DigestTargetID(date string, recipient uuid.UUID) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("moderator_daily/"+date+"/recipient/"+recipient.String()))
}
func digestWindow(date string) (time.Time, time.Time, int32, error) {
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		return time.Time{}, time.Time{}, 0, err
	}
	day, err := time.ParseInLocation(time.DateOnly, date, loc)
	if err != nil {
		return time.Time{}, time.Time{}, 0, domain.ErrConflict
	}
	due := day.Add(9 * time.Hour)
	days := day.UTC().Add(7*time.Hour).Unix() / 86400
	if days < math.MinInt32 || days > math.MaxInt32 {
		return time.Time{}, time.Time{}, 0, domain.ErrConflict
	}
	return due, due.Add(15 * time.Minute), int32(days), nil
}

// Unexported timing seam for owning SQL tests. Production always uses the database wall clock and
// the real cutoff context; no environment/configuration switch can enable fixture timing in a service.
type digestTiming struct {
	now   func(context.Context, pgx.Tx) (time.Time, error)
	bound func(context.Context, time.Time) (context.Context, context.CancelFunc)
}

func productionDigestTiming() digestTiming {
	return digestTiming{
		now: func(ctx context.Context, tx pgx.Tx) (time.Time, error) {
			var now time.Time
			err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
			return now, err
		},
		bound: func(ctx context.Context, cutoff time.Time) (context.Context, context.CancelFunc) {
			return context.WithDeadline(ctx, cutoff)
		},
	}
}

// DigestSession owns one dedicated connection and its advisory lock. All calls serialize on mu.
// The caller must Close and join its RPCs before discarding the session. No shared pool transaction writes.
type DigestSession struct {
	mu          sync.Mutex
	conn        *pgxpool.Conn
	ctx         context.Context
	cancel      context.CancelFunc
	date        string
	due, cutoff time.Time
	lockDay     int32
	generation  int64
	runID       uuid.UUID
	closed      bool
	closeOnce   sync.Once
	closeErr    error
	watchDone   chan struct{}
	timing      digestTiming
}

func AcquireDigestSession(ctx context.Context, pool *pgxpool.Pool, date string) (*DigestSession, error) {
	return acquireDigestSession(ctx, pool, date, productionDigestTiming())
}
func acquireDigestSession(ctx context.Context, pool *pgxpool.Pool, date string, timing digestTiming) (*DigestSession, error) {
	due, cutoff, day, err := digestWindow(date)
	if err != nil || pool == nil {
		return nil, domain.ErrConflict
	}
	runCtx, cancel := timing.bound(ctx, cutoff)
	conn, err := pool.Acquire(runCtx)
	if err != nil {
		cancel()
		return nil, domain.ErrUnavailable
	}
	s := &DigestSession{conn: conn, ctx: runCtx, cancel: cancel, date: date, due: due, cutoff: cutoff, lockDay: day, runID: uuid.New(), timing: timing}
	failed := true
	defer func() {
		if failed {
			_ = s.Close()
		}
	}()
	var locked bool
	if err = conn.QueryRow(runCtx, `SELECT pg_try_advisory_lock($1,$2)`, digestLockNamespace, day).Scan(&locked); err != nil {
		return nil, domain.ErrUnavailable
	}
	if !locked {
		return nil, domain.ErrStaleFence
	}
	tx, err := conn.Begin(runCtx)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	defer rollback(tx)
	now, err := s.timing.now(runCtx, tx)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	if now.Before(due) || !now.Before(cutoff) {
		return nil, domain.ErrDeadline
	}
	if _, err = tx.Exec(runCtx, `INSERT INTO digest_batches(batch_date,due_at,cutoff_at,status) VALUES($1,$2,$3,'pending') ON CONFLICT DO NOTHING`, date, due, cutoff); err != nil {
		return nil, domain.ErrUnavailable
	}
	// All writes take this row lock after the same session advisory lock; takeover waits out predecessor txs.
	var gotDue, gotCutoff time.Time
	if err = tx.QueryRow(runCtx, `SELECT due_at,cutoff_at FROM digest_batches WHERE batch_date=$1 FOR UPDATE`, date).Scan(&gotDue, &gotCutoff); err != nil {
		return nil, domain.ErrUnavailable
	}
	if !gotDue.Equal(due) || !gotCutoff.Equal(cutoff) {
		return nil, domain.ErrConflict
	}
	err = tx.QueryRow(runCtx, `INSERT INTO digest_run_state(batch_date,generation,run_id) VALUES($1,1,$2)
 ON CONFLICT(batch_date) DO UPDATE SET generation=digest_run_state.generation+1,run_id=EXCLUDED.run_id RETURNING generation`, date, s.runID).Scan(&s.generation)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	if err = tx.Commit(runCtx); err != nil {
		return nil, domain.ErrUnavailable
	}
	s.watchDone = make(chan struct{})
	go s.watchConnection()
	failed = false
	return s, nil
}

// Close never puts a possibly locked session back in the pool. Hijack+close removes it outright.
func (s *DigestSession) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.cancel()
		s.mu.Unlock()
		if s.watchDone != nil {
			<-s.watchDone
		}
		conn := s.conn.Hijack()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		s.closeErr = conn.Close(ctx)
	})
	return s.closeErr
}
func (s *DigestSession) watchConnection() {
	defer close(s.watchDone)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			if !s.closed && s.ctx.Err() == nil {
				ctx, cancel := context.WithTimeout(s.ctx, time.Second)
				err := s.conn.Ping(ctx)
				cancel()
				if err != nil {
					s.cancel()
				}
			}
			s.mu.Unlock()
		}
	}
}

// Done is closed on deadline/caller cancellation or observed connection failure; Close joins supervision.
func (s *DigestSession) Done() <-chan struct{} { return s.ctx.Done() }
func (s *DigestSession) transaction(ctx context.Context, fn func(context.Context, pgx.Tx, time.Time) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return domain.ErrStaleFence
	}
	opCtx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	if err := opCtx.Err(); err != nil {
		return err
	}
	tx, err := s.conn.Begin(opCtx)
	if err != nil {
		return domain.ErrUnavailable
	}
	defer rollback(tx)
	var generation int64
	var runID uuid.UUID
	var lockHeld bool
	err = tx.QueryRow(opCtx, `SELECT r.generation,r.run_id,EXISTS(SELECT 1 FROM pg_locks WHERE locktype='advisory' AND pid=pg_backend_pid() AND classid=$2::oid AND objid=$3::oid AND objsubid=2 AND granted)
 FROM digest_batches b JOIN digest_run_state r USING(batch_date) WHERE b.batch_date=$1 FOR UPDATE OF b`, s.date, digestLockNamespace, s.lockDay).Scan(&generation, &runID, &lockHeld)
	if err != nil {
		return domain.ErrUnavailable
	}
	if !lockHeld || generation != s.generation || runID != s.runID {
		return domain.ErrStaleFence
	}
	now, clockErr := s.timing.now(opCtx, tx)
	if clockErr != nil {
		return domain.ErrUnavailable
	}
	if now.Before(s.due) || !now.Before(s.cutoff) {
		return domain.ErrDeadline
	}
	if err = fn(opCtx, tx, now); err != nil {
		return digestCandidateError(err)
	}
	// Cancellation can race COMMIT: return uncertainty, reconcile on primary; never invent commit time.
	if err = tx.Commit(opCtx); err != nil {
		return domain.ErrUnavailable
	}
	return nil
}

func validSource(kind string) bool { return kind == "counts" || kind == "directory" }

// PrepareRequest MUST commit before ReserveCall/network I/O. Lost replies recover the same deterministic ID.
func (s *DigestSession) PrepareRequest(ctx context.Context, kind string) (uuid.UUID, error) {
	if !validSource(kind) {
		return uuid.Nil, domain.ErrConflict
	}
	id := DigestRequestID(s.date, kind)
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx, _ time.Time) error {
		if _, err := tx.Exec(ctx, `INSERT INTO digest_requests(batch_date,source_kind,request_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, s.date, kind, id); err != nil {
			return err
		}
		var stored uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT request_id FROM digest_requests WHERE batch_date=$1 AND source_kind=$2`, s.date, kind).Scan(&stored); err != nil {
			return err
		}
		if stored != id {
			return domain.ErrConflict
		}
		return nil
	})
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

type DigestCall struct {
	RequestID uuid.UUID
	Ordinal   int
	Deadline  time.Time
}

// nextDigestBudget is deliberately conservative: a reserved-but-never-sent call consumes budget.
func nextDigestBudget(now time.Time, calls, windowCalls int, start time.Time) (int, time.Time, error) {
	if calls >= 9 {
		return 0, time.Time{}, domain.ErrDeadline
	}
	if start.IsZero() || !now.Before(start.Add(5*time.Second)) {
		return 1, now, nil
	}
	if windowCalls >= 3 {
		return 0, start, domain.ErrUnavailable
	}
	return windowCalls + 1, start, nil
}

// ReserveCall durably increments before every RPC, including retries. New generation does not reset it.
func (s *DigestSession) ReserveCall(ctx context.Context, kind, token string) (DigestCall, error) {
	var result DigestCall
	if !validSource(kind) || len(token) > 4096 || (kind == "counts" && token != "") {
		return result, domain.ErrConflict
	}
	id := DigestRequestID(s.date, kind)
	key := sha256.Sum256([]byte(token))
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx, now time.Time) error {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM digest_rpc_operations WHERE request_id=$1`, id).Scan(&count); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO digest_rpc_operations(request_id,page_key,page_token) SELECT $1,$2,$3 WHERE $4<100 ON CONFLICT DO NOTHING`, id, key[:], token, count)
		if err != nil {
			return err
		}
		_ = tag
		var calls, wc int
		var start *time.Time
		var stored string
		if err = tx.QueryRow(ctx, `SELECT calls,window_calls,window_started_at,page_token FROM digest_rpc_operations WHERE request_id=$1 AND page_key=$2 FOR UPDATE`, id, key[:]).Scan(&calls, &wc, &start, &stored); err != nil {
			return domain.ErrUnavailable
		}
		if stored != token {
			return domain.ErrConflict
		}
		var previous time.Time
		if start != nil {
			previous = *start
		}
		next, began, err := nextDigestBudget(now, calls, wc, previous)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE digest_rpc_operations SET calls=calls+1,window_calls=$3,window_started_at=$4 WHERE request_id=$1 AND page_key=$2`, id, key[:], next, began)
		if err != nil {
			return err
		}
		deadline := now.Add(2 * time.Second)
		for _, limit := range []time.Time{began.Add(5 * time.Second), s.cutoff} {
			if limit.Before(deadline) {
				deadline = limit
			}
		}
		result = DigestCall{RequestID: id, Ordinal: calls + 1, Deadline: deadline}
		return nil
	})
	return result, err
}

type DigestEvidence struct {
	RequestID, SnapshotID uuid.UUID
	ObservedAt, ExpiresAt time.Time
	Problems, Quizzes     int64
}

// Native timestamps retain nanoseconds; PostgreSQL timestamptz retains microseconds.
// Keep the remainder explicitly, rather than silently changing immutable RPC evidence.
func digestObservedProjection(observed time.Time) (time.Time, int16) {
	return observed.UTC().Truncate(time.Microsecond), int16(observed.Nanosecond() % 1000)
}

func digestObservedExact(projected time.Time, remainder int16) (time.Time, error) {
	if projected.Nanosecond()%1000 != 0 || remainder < 0 || remainder > 999 {
		return time.Time{}, domain.ErrConflict
	}
	return projected.UTC().Add(time.Duration(remainder) * time.Nanosecond), nil
}

// ReadFrozenDigestEvidence returns immutable positive evidence, including exact
// native observation precision. Absence is NOT permission for another RPC/effect:
// the caller must still acquire the generation fence and reuse the stable request.
func ReadFrozenDigestEvidence(ctx context.Context, pool *pgxpool.Pool, date, kind string) (DigestEvidence, bool, error) {
	var e DigestEvidence
	if pool == nil {
		return e, false, domain.ErrUnavailable
	}
	due, cutoff, _, err := digestWindow(date)
	if err != nil || !validSource(kind) {
		return e, false, domain.ErrConflict
	}
	var snapshot *uuid.UUID
	var observed, expires *time.Time
	var remainder *int16
	var problems, quizzes *int64
	var sealed bool
	err = pool.QueryRow(ctx, `SELECT request_id,snapshot_id,observed_at,observed_at_submicro,expires_at,problem_count,quiz_count,directory_sealed
 FROM digest_requests WHERE batch_date=$1 AND source_kind=$2`, date, kind).Scan(&e.RequestID, &snapshot, &observed, &remainder, &expires, &problems, &quizzes, &sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, false, nil
	}
	if err != nil {
		return e, false, digestCandidateError(err)
	}
	if e.RequestID != DigestRequestID(date, kind) {
		return DigestEvidence{}, false, domain.ErrConflict
	}
	if snapshot == nil {
		return e, false, nil
	}
	if observed == nil || remainder == nil || expires == nil {
		return DigestEvidence{}, false, domain.ErrConflict
	}
	e.ObservedAt, err = digestObservedExact(*observed, *remainder)
	if err != nil {
		return DigestEvidence{}, false, err
	}
	e.SnapshotID, e.ExpiresAt = *snapshot, *expires
	if kind == "counts" {
		if problems == nil || quizzes == nil {
			return DigestEvidence{}, false, domain.ErrConflict
		}
		e.Problems, e.Quizzes = *problems, *quizzes
	} else if !sealed || problems != nil || quizzes != nil {
		return DigestEvidence{}, false, domain.ErrConflict
	}
	s := DigestSession{date: date, due: due, cutoff: cutoff}
	if err = s.validateEvidence(kind, e); err != nil {
		return DigestEvidence{}, false, err
	}
	return e, true, nil
}

func (s *DigestSession) validateEvidence(kind string, e DigestEvidence) error {
	if !validSource(kind) || e.RequestID != DigestRequestID(s.date, kind) || e.SnapshotID == uuid.Nil || e.ObservedAt.Before(s.due) || !e.ObservedAt.Before(e.ExpiresAt) || !e.ExpiresAt.Equal(s.cutoff) || e.Problems < 0 || e.Quizzes < 0 || e.Problems > 1<<53-1 || e.Quizzes > 1<<53-1 {
		return domain.ErrConflict
	}
	if kind == "directory" && (e.Problems != 0 || e.Quizzes != 0) {
		return domain.ErrConflict
	}
	return nil
}

// FreezeEvidence is called only after a complete validated RPC result. Directory members are frozen atomically.
func (s *DigestSession) FreezeEvidence(ctx context.Context, kind string, e DigestEvidence, complete bool, members []uuid.UUID) error {
	if err := s.validateEvidence(kind, e); err != nil {
		return err
	}
	members = append([]uuid.UUID(nil), members...)
	sort.Slice(members, func(i, j int) bool { return members[i].String() < members[j].String() })
	if !complete || len(members) > 10000 || (kind == "counts" && len(members) != 0) {
		return domain.ErrConflict
	}
	for i, id := range members {
		if id == uuid.Nil || (i > 0 && members[i-1] == id) {
			return domain.ErrConflict
		}
	}
	return s.transaction(ctx, func(ctx context.Context, tx pgx.Tx, now time.Time) error {
		var prior *uuid.UUID
		var rid uuid.UUID
		var sealed bool
		if err := tx.QueryRow(ctx, `SELECT request_id,snapshot_id,directory_sealed FROM digest_requests WHERE batch_date=$1 AND source_kind=$2 FOR UPDATE`, s.date, kind).Scan(&rid, &prior, &sealed); err != nil {
			return err
		}
		if rid != e.RequestID {
			return domain.ErrConflict
		}
		if prior != nil {
			if kind == "directory" && !sealed {
				return domain.ErrConflict
			}
			var observed, expires time.Time
			var remainder int16
			var p, q *int64
			if err := tx.QueryRow(ctx, `SELECT observed_at,observed_at_submicro,expires_at,problem_count,quiz_count FROM digest_requests WHERE request_id=$1`, rid).Scan(&observed, &remainder, &expires, &p, &q); err != nil {
				return err
			}
			observed, err := digestObservedExact(observed, remainder)
			if err != nil {
				return err
			}
			if *prior != e.SnapshotID || !observed.Equal(e.ObservedAt) || !expires.Equal(e.ExpiresAt) || (kind == "counts" && (p == nil || q == nil || *p != e.Problems || *q != e.Quizzes)) {
				return domain.ErrConflict
			}
			if kind == "directory" {
				rows, err := tx.Query(ctx, `SELECT recipient_id FROM digest_directory_members WHERE batch_date=$1 ORDER BY recipient_id`, s.date)
				if err != nil {
					return err
				}
				defer rows.Close()
				i := 0
				for rows.Next() {
					var id uuid.UUID
					if err = rows.Scan(&id); err != nil {
						return err
					}
					if i >= len(members) || members[i] != id {
						return domain.ErrConflict
					}
					i++
				}
				if rows.Err() != nil {
					return rows.Err()
				}
				if i != len(members) {
					return domain.ErrConflict
				}
			}
			return nil
		}
		var p, q any
		if kind == "counts" {
			p = e.Problems
			q = e.Quizzes
		}
		projected, remainder := digestObservedProjection(e.ObservedAt)
		if _, err := tx.Exec(ctx, `UPDATE digest_requests SET snapshot_id=$2,observed_at=$3,observed_at_submicro=$8,expires_at=$4,frozen_at=$5,problem_count=$6,quiz_count=$7 WHERE request_id=$1`, rid, e.SnapshotID, projected, e.ExpiresAt, now, p, q, remainder); err != nil {
			return err
		}
		if kind == "counts" {
			_, err := tx.Exec(ctx, `UPDATE digest_batches SET problem_snapshot=$2,problem_count=$3,quiz_count=$4,status=CASE WHEN $3::bigint=0 AND $4::bigint=0 THEN 'zero' ELSE status END WHERE batch_date=$1`, s.date, e.SnapshotID, e.Problems, e.Quizzes)
			return err
		}
		var problems, quizzes int64
		if err := tx.QueryRow(ctx, `SELECT problem_count,quiz_count FROM digest_batches WHERE batch_date=$1`, s.date).Scan(&problems, &quizzes); err != nil {
			return domain.ErrConflict
		}
		if problems == 0 && quizzes == 0 {
			return domain.ErrConflict
		}
		for _, id := range members {
			if _, err := tx.Exec(ctx, `INSERT INTO digest_directory_members(batch_date,snapshot_id,recipient_id) VALUES($1,$2,$3)`, s.date, e.SnapshotID, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE digest_requests SET directory_sealed=true WHERE request_id=$1`, rid); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE digest_batches SET directory_snapshot=$2,status='snapshots_complete' WHERE batch_date=$1`, s.date, e.SnapshotID)
		return err
	})
}

type DigestRecipientResult struct {
	TargetID   uuid.UUID
	Exists     bool
	ObservedAt time.Time
}

// DigestInboxWriter is owning SQL only. It inserts the typed digest inbox item; central owns version increment.
// No network, RPC, SMTP or arbitrary application callback is permitted inside this adapter boundary.
type DigestInboxWriter interface {
	InsertDigestSQL(context.Context, pgx.Tx, string, uuid.UUID, uuid.UUID, int64, int64) error
}

func (s *DigestSession) CommitRecipient(ctx context.Context, recipient uuid.UUID, writer DigestInboxWriter) (DigestRecipientResult, error) {
	result := DigestRecipientResult{TargetID: DigestTargetID(s.date, recipient)}
	if recipient == uuid.Nil || writer == nil {
		return result, domain.ErrConflict
	}
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx, _ time.Time) error {
		var target uuid.UUID
		err := tx.QueryRow(ctx, `SELECT r.inbox_id FROM digest_recipients r JOIN inbox_items i ON i.id=r.inbox_id AND i.batch_date=r.batch_date AND i.digest_recipient=r.recipient_id AND i.recipient_id=r.recipient_id AND i.kind='moderator_digest' WHERE r.batch_date=$1 AND r.recipient_id=$2 AND r.status='committed'`, s.date, recipient).Scan(&target)
		if err == nil {
			if target != result.TargetID {
				return domain.ErrConflict
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var p, q int64
		var expires time.Time
		err = tx.QueryRow(ctx, `SELECT b.problem_count,b.quiz_count,LEAST(c.expires_at,d.expires_at) FROM digest_batches b
 JOIN digest_requests c ON c.batch_date=b.batch_date AND c.source_kind='counts' AND c.snapshot_id=b.problem_snapshot
 JOIN digest_requests d ON d.batch_date=b.batch_date AND d.source_kind='directory' AND d.snapshot_id=b.directory_snapshot AND d.directory_sealed
 JOIN digest_directory_members m ON m.batch_date=b.batch_date AND m.recipient_id=$2 WHERE b.batch_date=$1 AND b.status='snapshots_complete'`, s.date, recipient).Scan(&p, &q, &expires)
		if err != nil {
			return domain.ErrConflict
		}
		if _, err = tx.Exec(ctx, `INSERT INTO recipient_state(recipient_id) VALUES($1) ON CONFLICT DO NOTHING`, recipient); err != nil {
			return err
		}
		var version int64
		if err = tx.QueryRow(ctx, `SELECT version FROM recipient_state WHERE recipient_id=$1 FOR UPDATE`, recipient).Scan(&version); err != nil {
			return err
		}
		// This INSERT is the admission point, after all blocking row locks. It records ADMISSION, never commit time.
		admitted, clockErr := s.timing.now(ctx, tx)
		if clockErr != nil {
			return domain.ErrUnavailable
		}
		tag, err := tx.Exec(ctx, `INSERT INTO digest_effect_attempts(attempt_id,batch_date,recipient_id,target_id,generation,run_id,admitted_at)
 SELECT $1,$2,$3,$4,$5,$6,$7::timestamptz WHERE $7::timestamptz<$8 AND $7::timestamptz<$9 AND $7::timestamptz>=$10`, uuid.New(), s.date, recipient, result.TargetID, s.generation, s.runID, admitted, s.cutoff, expires, s.due)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return domain.ErrDeadline
		}
		if _, err = tx.Exec(ctx, `INSERT INTO digest_recipients(batch_date,recipient_id,inbox_id,status) VALUES($1,$2,$3,'committed')`, s.date, recipient, result.TargetID); err != nil {
			return err
		}
		if err = writer.InsertDigestSQL(ctx, tx, s.date, recipient, result.TargetID, p, q); err != nil {
			return err
		}
		var matches bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inbox_items WHERE id=$1 AND recipient_id=$2 AND kind='moderator_digest' AND batch_date=$3 AND digest_recipient=$2 AND problem_count=$4 AND quiz_count=$5)`, result.TargetID, recipient, s.date, p, q).Scan(&matches); err != nil {
			return err
		}
		if !matches {
			return domain.ErrConflict
		}
		// A writer may not silently mutate version as well; reject and roll back that ownership violation.
		tag, err = tx.Exec(ctx, `UPDATE recipient_state SET version=version+1 WHERE recipient_id=$1 AND version=$2`, recipient, version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return domain.ErrConflict
		}
		return nil
	})
	if err != nil {
		return DigestRecipientResult{}, err
	}
	result.Exists = true
	return result, nil
}

// ResolveDigestRecipient is read-only recovery, allowed after cutoff. The SAME advisory key and batch row
// serialize with the predecessor. Failure to acquire/observe means unknown, never authoritative absence.
func ResolveDigestRecipient(ctx context.Context, pool *pgxpool.Pool, date string, recipient uuid.UUID) (DigestRecipientResult, error) {
	_, _, day, err := digestWindow(date)
	if err != nil || recipient == uuid.Nil || pool == nil {
		return DigestRecipientResult{}, domain.ErrConflict
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return DigestRecipientResult{}, domain.ErrUnavailable
	}
	defer rollback(tx)
	var held bool
	if err = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1,$2)`, digestLockNamespace, day).Scan(&held); err != nil || !held {
		return DigestRecipientResult{}, domain.ErrUnavailable
	}
	var ignored string
	if err = tx.QueryRow(ctx, `SELECT batch_date::text FROM digest_batches WHERE batch_date=$1 FOR UPDATE`, date).Scan(&ignored); err != nil {
		return DigestRecipientResult{}, domain.ErrUnavailable
	}
	result := DigestRecipientResult{}
	var id *uuid.UUID
	var status *string
	err = tx.QueryRow(ctx, `SELECT (SELECT inbox_id FROM digest_recipients WHERE batch_date=$1 AND recipient_id=$2),
 (SELECT CASE WHEN EXISTS(SELECT 1 FROM inbox_items i WHERE i.id=r.inbox_id AND i.batch_date=r.batch_date AND i.digest_recipient=r.recipient_id AND i.recipient_id=r.recipient_id AND i.kind='moderator_digest') THEN r.status ELSE 'pending' END FROM digest_recipients r WHERE r.batch_date=$1 AND r.recipient_id=$2),clock_timestamp()`, date, recipient).Scan(&id, &status, &result.ObservedAt)
	if err != nil {
		return result, domain.ErrUnavailable
	}
	result, err = digestRecoveredRecipient(date, recipient, id, status, result.ObservedAt)
	if err != nil {
		return DigestRecipientResult{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return DigestRecipientResult{}, domain.ErrUnavailable
	}
	return result, nil
}

// Binding exposes immutable values for the member-owned Run/BatchStore bridge, never a transferable lease.
func (s *DigestSession) Binding() (string, int64, uuid.UUID) { return s.date, s.generation, s.runID }

// ResolveRecipient is for the current live lease. After lease loss/cutoff, Close first and use primary recovery.
func (s *DigestSession) ResolveRecipient(ctx context.Context, recipient uuid.UUID) (DigestRecipientResult, error) {
	var result DigestRecipientResult
	if recipient == uuid.Nil {
		return result, domain.ErrConflict
	}
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx, _ time.Time) error {
		var id *uuid.UUID
		var status *string
		if err := tx.QueryRow(ctx, `SELECT (SELECT inbox_id FROM digest_recipients WHERE batch_date=$1 AND recipient_id=$2),
 (SELECT CASE WHEN EXISTS(SELECT 1 FROM inbox_items i WHERE i.id=r.inbox_id AND i.batch_date=r.batch_date AND i.digest_recipient=r.recipient_id AND i.recipient_id=r.recipient_id AND i.kind='moderator_digest') THEN r.status ELSE 'pending' END FROM digest_recipients r WHERE r.batch_date=$1 AND r.recipient_id=$2),clock_timestamp()`, s.date, recipient).Scan(&id, &status, &result.ObservedAt); err != nil {
			return err
		}
		var err error
		result, err = digestRecoveredRecipient(s.date, recipient, id, status, result.ObservedAt)
		return err
	})
	return result, err
}

// LoadEvidence recovers frozen source data; unobserved request rows are not fabricated snapshots.
func (s *DigestSession) LoadEvidence(ctx context.Context, kind string) (DigestEvidence, []uuid.UUID, bool, error) {
	var e DigestEvidence
	var members []uuid.UUID
	var found bool
	if !validSource(kind) {
		return e, nil, false, domain.ErrConflict
	}
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx, _ time.Time) error {
		var snapshot *uuid.UUID
		var sealed bool
		var observed, expires *time.Time
		var remainder *int16
		var p, q *int64
		err := tx.QueryRow(ctx, `SELECT request_id,snapshot_id,observed_at,observed_at_submicro,expires_at,problem_count,quiz_count,directory_sealed FROM digest_requests WHERE batch_date=$1 AND source_kind=$2`, s.date, kind).Scan(&e.RequestID, &snapshot, &observed, &remainder, &expires, &p, &q, &sealed)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if snapshot == nil {
			return nil
		}
		if observed == nil || remainder == nil || expires == nil || (kind == "directory" && !sealed) {
			return domain.ErrConflict
		}
		e.SnapshotID = *snapshot
		e.ObservedAt, err = digestObservedExact(*observed, *remainder)
		if err != nil {
			return err
		}
		e.ExpiresAt = *expires
		if kind == "counts" {
			if p == nil || q == nil {
				return domain.ErrConflict
			}
			e.Problems = *p
			e.Quizzes = *q
		}
		if err = s.validateEvidence(kind, e); err != nil {
			return err
		}
		if kind == "directory" {
			rows, err := tx.Query(ctx, `SELECT recipient_id FROM digest_directory_members WHERE batch_date=$1 ORDER BY recipient_id`, s.date)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id uuid.UUID
				if err = rows.Scan(&id); err != nil {
					return err
				}
				members = append(members, id)
			}
			if rows.Err() != nil {
				return rows.Err()
			}
		}
		found = true
		return nil
	})
	return e, members, found, err
}

func digestCandidateError(err error) error {
	for _, known := range []error{domain.ErrConflict, domain.ErrUnavailable, domain.ErrStaleFence, domain.ErrDeadline, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return known
		}
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.Code == "23503" || pg.Code == "23505" || pg.Code == "23514") {
		return domain.ErrConflict
	}
	return domain.ErrUnavailable
}

func digestCandidateErrorOrNil(err error) error {
	if err == nil {
		return nil
	}
	return digestCandidateError(err)
}

// The caller has already serialized on the owning advisory/batch locks. Observation after cutoff is legal:
// this classifies the actual primary result, never substitutes observation time for physical commit time.
func digestRecoveredRecipient(date string, recipient uuid.UUID, id *uuid.UUID, status *string, observed time.Time) (DigestRecipientResult, error) {
	result := DigestRecipientResult{ObservedAt: observed}
	if observed.IsZero() || recipient == uuid.Nil {
		return result, domain.ErrConflict
	}
	if id == nil {
		if status != nil {
			return result, domain.ErrConflict
		}
		return result, nil
	}
	if status == nil || *status != "committed" || *id != DigestTargetID(date, recipient) {
		return result, domain.ErrConflict
	}
	result.TargetID = *id
	result.Exists = true
	return result, nil
}
