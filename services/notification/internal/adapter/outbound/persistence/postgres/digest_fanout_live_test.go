package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type digestSQLAuthorities struct {
	counts, directory uuid.UUID
	recipient         uuid.UUID
	problems, quizzes int64
	countsErr         error
	directoryErr      error
	countsCalls       int
	directoryCalls    int
}

func (s *digestSQLAuthorities) Snapshot(_ context.Context, request uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
	s.countsCalls++
	if s.countsErr != nil {
		return digest.CountsEvidence{}, s.countsErr
	}
	window, err := digest.SourceWindow(due)
	if err != nil {
		return digest.CountsEvidence{}, err
	}
	return digest.CountsEvidence{
		CountsSnapshot: entity.CountsSnapshot{
			ID: s.counts, RequestID: request, DueAt: due, ExpiresAt: window.CutoffAt,
			Problems: s.problems, Quizzes: s.quizzes,
		},
		ObservedAt: due.Add(time.Minute + 123*time.Nanosecond),
	}, nil
}

func (s *digestSQLAuthorities) ListSnapshot(_ context.Context, request, _ uuid.UUID, due time.Time, _ string) (digest.DirectoryPage, error) {
	s.directoryCalls++
	if s.directoryErr != nil {
		return digest.DirectoryPage{}, s.directoryErr
	}
	window, err := digest.SourceWindow(due)
	if err != nil {
		return digest.DirectoryPage{}, err
	}
	return digest.DirectoryPage{
		RecipientPage: entity.RecipientPage{
			SnapshotID: s.directory, RequestID: request, DueAt: due, ExpiresAt: window.CutoffAt,
			Recipients: []uuid.UUID{s.recipient}, Complete: true,
		},
		ObservedAt: due.Add(time.Minute + 987*time.Nanosecond),
	}, nil
}

type digestSQLFailingStore struct {
	*DigestBatchStore
}

func (s digestSQLFailingStore) CommitRecipient(run digest.Run, effect entity.Effect) (digest.RecipientResult, error) {
	session, err := s.session(run)
	if err != nil {
		return digest.RecipientResult{}, err
	}
	_, err = session.CommitRecipient(run.Context(), effect.RecipientID, digestSQLFailingWriter{
		digestInboxWriter{effect: effect},
	})
	return digest.RecipientResult{}, err
}

type digestSQLFailingWriter struct {
	digestInboxWriter
}

func (w digestSQLFailingWriter) InsertDigestSQL(ctx context.Context, tx pgx.Tx, date string, recipient, target uuid.UUID, problems, quizzes int64) error {
	if err := w.digestInboxWriter.InsertDigestSQL(ctx, tx, date, recipient, target, problems, quizzes); err != nil {
		return err
	}
	return domain.ErrUnavailable
}

func TestCoordinationRuntimePrivilegesSQL(t *testing.T) {
	ctx, pool := invariantPool(t, false)
	if err := VerifySchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "SELECT public.notification_lock_position($1,$2,$3)", "fixture.coordination.acl", 0, int64(0)); err != nil {
		t.Fatalf("restricted runtime cannot use the reviewed position guard: %v", err)
	}
	for _, statement := range []string{
		"SELECT offset_value FROM public.notification_position_guards WHERE false",
		"INSERT INTO public.notification_position_guards VALUES ('fixture.denied',0,0)",
		"UPDATE public.notification_position_guards SET offset_value=offset_value WHERE false",
		"DELETE FROM public.notification_position_guards WHERE false",
		"INSERT INTO public.event_conflict_recoveries DEFAULT VALUES",
		"UPDATE public.event_conflict_recoveries SET review_reference=review_reference WHERE false",
		"DELETE FROM public.event_conflict_recoveries WHERE false",
		"UPDATE public.digest_requests SET request_id=request_id WHERE false",
		"UPDATE public.digest_directory_members SET recipient_id=recipient_id WHERE false",
	} {
		_, err := pool.Exec(ctx, statement)
		expectSQL(t, err, "42501")
	}
}

func digestSQLFanout(t *testing.T, pool *pgxpool.Pool, date string, authorities *digestSQLAuthorities, failInsert bool) *digest.Fanout {
	t.Helper()
	due, _, _, err := digestWindow(date)
	if err != nil {
		t.Fatal(err)
	}
	now := due.Add(2 * time.Minute)
	store := NewDigestBatchStore(pool)
	// The official SQL and runtime role remain in effect. Only the fixture's
	// clock is fixed so scheduled-window cases can run at any time of day.
	store.acquire = func(ctx context.Context, date string) (digestSession, error) {
		return acquireDigestSession(ctx, pool, date, digestFixtureTiming(&now))
	}
	scheduler, err := digest.NewScheduler(bridgeClock{now: now}, store)
	if err != nil {
		t.Fatal(err)
	}
	var batchStore digest.BatchStore = store
	if failInsert {
		batchStore = digestSQLFailingStore{store}
	}
	return digest.NewFanout(scheduler, authorities, authorities, batchStore)
}

func digestFixtureTiming(now *time.Time) digestTiming {
	return digestTiming{
		now: func(context.Context, pgx.Tx) (time.Time, error) { return *now, nil },
		bound: func(ctx context.Context, _ time.Time) (context.Context, context.CancelFunc) {
			return context.WithCancel(ctx)
		},
	}
}

type digestCutoffWriter struct {
	digestInboxWriter
	now    *time.Time
	cutoff time.Time
}

func (w digestCutoffWriter) InsertDigestSQL(ctx context.Context, tx pgx.Tx, date string, recipient, target uuid.UUID, problems, quizzes int64) error {
	if err := w.digestInboxWriter.InsertDigestSQL(ctx, tx, date, recipient, target, problems, quizzes); err != nil {
		return err
	}
	// Advance only the admission clock after the real insert and before COMMIT.
	*w.now = w.cutoff
	return nil
}

func changeDigestFixtureLock(t *testing.T, ctx context.Context, owner *DigestSession, query string) {
	t.Helper()
	owner.mu.Lock()
	defer owner.mu.Unlock()
	var ok bool
	if err := owner.conn.QueryRow(ctx, query, digestLockNamespace, owner.lockDay).Scan(&ok); err != nil || !ok {
		t.Fatalf("lock change: ok=%t err=%v", ok, err)
	}
}

func TestDigestNumberedPrefixFanoutSQL(t *testing.T) {
	ctx, pool := invariantPool(t, false)
	if err := VerifySchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := pool.QueryRow(ctx, "SELECT version_id FROM goose_db_version ORDER BY id DESC LIMIT 1").Scan(&version); err != nil || version != 4 {
		t.Fatalf("requires the official Notification 00004 prefix: version=%d, err=%v", version, err)
	}

	for _, tc := range []struct {
		name, date, wantState       string
		authorities                 digestSQLAuthorities
		wantCounts                  pgtype.Int8
		countsCalls, directoryCalls int
		wantErr                     error
	}{
		{"authoritative_zero", "2026-12-07", "zero", digestSQLAuthorities{counts: uuid.New()}, pgtype.Int8{Valid: true}, 1, 0, nil},
		{"counts_unavailable", "2026-12-08", "pending", digestSQLAuthorities{countsErr: domain.ErrUnavailable}, pgtype.Int8{}, 3, 0, domain.ErrUnavailable},
		{"directory_unavailable", "2026-12-09", "pending", digestSQLAuthorities{counts: uuid.New(), problems: 2, directoryErr: domain.ErrUnavailable}, pgtype.Int8{Int64: 2, Valid: true}, 1, 3, domain.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.authorities
			started, err := digestSQLFanout(t, pool, tc.date, &s, false).RunDue(ctx)
			if !started || !errors.Is(err, tc.wantErr) {
				t.Fatalf("started=%v err=%v", started, err)
			}
			var state string
			var problemCount pgtype.Int8
			var recipients int
			err = pool.QueryRow(ctx, `SELECT status,problem_count,
 (SELECT count(*) FROM digest_recipients r WHERE r.batch_date=b.batch_date)
 FROM digest_batches b WHERE b.batch_date=$1`, tc.date).Scan(&state, &problemCount, &recipients)
			if err != nil || state != tc.wantState || problemCount != tc.wantCounts || recipients != 0 {
				t.Fatalf("state=%s count=%+v recipients=%d err=%v", state, problemCount, recipients, err)
			}
			if s.countsCalls != tc.countsCalls || s.directoryCalls != tc.directoryCalls {
				t.Fatalf("authority calls: counts=%d directory=%d", s.countsCalls, s.directoryCalls)
			}
		})
	}

	t.Run("dedicated_lock_and_generation_takeover", func(t *testing.T) {
		const date = "2026-12-01"
		due, _, _, err := digestWindow(date)
		if err != nil {
			t.Fatal(err)
		}
		timing := digestFixtureTiming(&due)
		first, err := acquireDigestSession(ctx, pool, date, timing)
		if err != nil {
			t.Fatal(err)
		}
		defer first.Close()
		if contender, err := acquireDigestSession(ctx, pool, date, timing); !errors.Is(err, domain.ErrStaleFence) {
			if contender != nil {
				contender.Close()
			}
			t.Fatalf("competing lease: %v", err)
		}
		id, err := first.PrepareRequest(ctx, "counts")
		if err != nil {
			t.Fatal(err)
		}
		if call, err := first.ReserveCall(ctx, "counts", ""); err != nil || call.Ordinal != 1 || call.RequestID != id {
			t.Fatalf("initial reservation: ordinal=%d err=%v", call.Ordinal, err)
		}
		// Keep the original connection alive so each independent fence is exercised.
		changeDigestFixtureLock(t, ctx, first, "SELECT pg_advisory_unlock($1,$2)")
		if _, err := first.ReserveCall(ctx, "counts", ""); !errors.Is(err, domain.ErrStaleFence) {
			t.Fatalf("unlocked predecessor: %v", err)
		}
		next, err := acquireDigestSession(ctx, pool, date, timing)
		if err != nil {
			t.Fatal(err)
		}
		defer next.Close()
		_, oldGen, oldRun := first.Binding()
		_, newGen, newRun := next.Binding()
		if newGen != oldGen+1 || oldRun == newRun {
			t.Fatal("takeover reused generation or run")
		}
		if call, err := next.ReserveCall(ctx, "counts", ""); err != nil || call.Ordinal != 2 || call.RequestID != id {
			t.Fatalf("takeover reservation: ordinal=%d err=%v", call.Ordinal, err)
		}
		changeDigestFixtureLock(t, ctx, next, "SELECT pg_advisory_unlock($1,$2)")
		changeDigestFixtureLock(t, ctx, first, "SELECT pg_try_advisory_lock($1,$2)")
		if _, err := first.ReserveCall(ctx, "counts", ""); !errors.Is(err, domain.ErrStaleFence) {
			t.Fatalf("stale generation reacquired the key: %v", err)
		}
	})

	t.Run("admitted_before_cutoff_recovered_on_primary", func(t *testing.T) {
		const date = "2020-12-02"
		s := digestSQLAuthorities{counts: uuid.New(), directory: uuid.New(), recipient: uuid.New(), problems: 2, quizzes: 3}
		if started, err := digestSQLFanout(t, pool, date, &s, true).RunDue(ctx); !started || !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("freeze before effect: started=%t err=%v", started, err)
		}
		_, cutoff, _, err := digestWindow(date)
		if err != nil {
			t.Fatal(err)
		}
		now := cutoff.Add(-time.Microsecond)
		lease, err := acquireDigestSession(ctx, pool, date, digestFixtureTiming(&now))
		if err != nil {
			t.Fatal(err)
		}
		defer lease.Close()
		target := DigestTargetID(date, s.recipient)
		writer := digestCutoffWriter{now: &now, cutoff: cutoff, digestInboxWriter: digestInboxWriter{effect: entity.Effect{
			RecipientID: s.recipient, TargetID: target, Channel: string(entity.InApp), Kind: entity.ModeratorDigest,
			Reference:  entity.Reference{BatchDate: date, ProblemCount: s.problems, QuizCount: s.quizzes},
			LogicalKey: "digest:" + target.String(),
		}}}
		if _, err := lease.CommitRecipient(ctx, s.recipient, writer); err != nil || !now.Equal(cutoff) {
			t.Fatalf("pre-cutoff admission: %v", err)
		}
		if _, err := lease.CommitRecipient(ctx, s.recipient, writer); !errors.Is(err, domain.ErrDeadline) {
			t.Fatalf("cutoff admitted a retry: %v", err)
		}
		if _, err := ResolveDigestRecipient(ctx, pool, date, s.recipient); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("recovery bypassed owner: %v", err)
		}
		changeDigestFixtureLock(t, ctx, lease, "SELECT pg_advisory_unlock($1,$2)")
		if err := lease.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := ResolveDigestRecipient(ctx, pool, date, s.recipient)
		if err != nil || !got.Exists || got.TargetID != target || got.ObservedAt.Before(cutoff) {
			t.Fatalf("primary failed to recover committed effect: %v", err)
		}
		var version, attempts int
		err = pool.QueryRow(ctx, `SELECT version,(SELECT count(*) FROM digest_effect_attempts WHERE recipient_id=$1)
 FROM recipient_state WHERE recipient_id=$1`, s.recipient).Scan(&version, &attempts)
		if err != nil || version != 1 || attempts != 1 {
			t.Fatalf("version=%d attempts=%d err=%v", version, attempts, err)
		}
	})

	t.Run("atomic_effect_and_immutable_replay", func(t *testing.T) {
		const date = "2026-12-10"
		s := digestSQLAuthorities{counts: uuid.New(), directory: uuid.New(), recipient: uuid.New(), problems: 2, quizzes: 3}
		started, err := digestSQLFanout(t, pool, date, &s, true).RunDue(ctx)
		if !started || !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("injected post-insert failure: started=%v err=%v", started, err)
		}
		var partial int
		err = pool.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM inbox_items WHERE recipient_id=$1) +
 (SELECT count(*) FROM digest_recipients WHERE recipient_id=$1) +
 (SELECT count(*) FROM digest_effect_attempts WHERE recipient_id=$1) +
 (SELECT count(*) FROM recipient_state WHERE recipient_id=$1)`, s.recipient).Scan(&partial)
		if err != nil || partial != 0 {
			t.Fatalf("partial recipient transaction: rows=%d err=%v", partial, err)
		}
		for range 2 {
			started, err = digestSQLFanout(t, pool, date, &s, false).RunDue(ctx)
			if err != nil || !started {
				t.Fatalf("resume/replay: started=%v err=%v", started, err)
			}
		}
		if s.countsCalls != 1 || s.directoryCalls != 1 {
			t.Fatalf("replay fetched new authority evidence: counts=%d directory=%d", s.countsCalls, s.directoryCalls)
		}

		target := DigestTargetID(date, s.recipient)
		var recipientVersion, problems, quizzes int64
		var effects int
		var countSnapshot, directorySnapshot uuid.UUID
		var countSubmicro, directorySubmicro int16
		err = pool.QueryRow(ctx, `SELECT v.version,i.problem_count,i.quiz_count,c.snapshot_id,d.snapshot_id,
 c.observed_at_submicro,d.observed_at_submicro,
 (SELECT count(*) FROM digest_effect_attempts a WHERE a.batch_date=r.batch_date AND a.recipient_id=r.recipient_id)
 FROM digest_recipients r JOIN inbox_items i ON i.id=r.inbox_id AND i.recipient_id=r.recipient_id
 JOIN recipient_state v ON v.recipient_id=r.recipient_id
 JOIN digest_requests c ON c.batch_date=r.batch_date AND c.source_kind='counts'
 JOIN digest_requests d ON d.batch_date=r.batch_date AND d.source_kind='directory' AND d.directory_sealed
 WHERE i.id=$1 AND r.recipient_id=$2 AND r.status='committed'`, target, s.recipient).
			Scan(&recipientVersion, &problems, &quizzes, &countSnapshot, &directorySnapshot, &countSubmicro, &directorySubmicro, &effects)
		if err != nil || recipientVersion != 1 || problems != 2 || quizzes != 3 || countSnapshot != s.counts ||
			directorySnapshot != s.directory || countSubmicro != 123 || directorySubmicro != 987 || effects != 1 {
			t.Fatalf("durable evidence/effect differs: version=%d effects=%d err=%v", recipientVersion, effects, err)
		}

		_, err = pool.Exec(ctx, `UPDATE digest_requests SET problem_count=problem_count+1 WHERE request_id=$1`, DigestRequestID(date, "counts"))
		expectSQL(t, err, "23514")
		_, err = pool.Exec(ctx, `INSERT INTO digest_directory_members(batch_date,snapshot_id,recipient_id) VALUES($1,$2,$3)`,
			date, s.directory, uuid.New())
		expectSQL(t, err, "23514")
	})
}
