package postgres

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	digest "go-judge-system/services/problem/internal/domain/reviewdigest"
)

type reviewDigestTestClock struct{ at time.Time }

func (c *reviewDigestTestClock) Now() time.Time { return c.at }

func reviewDigestTestBinding() digest.Binding {
	return digest.Binding{RequestID: "11111111-1111-4111-8111-111111111111", Caller: "spiffe://fixture/notification",
		Purpose: digest.CountsPurpose, Due: digest.NewInstant(time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC))}
}

func reviewDigestMock(t *testing.T) (*ReviewDigestRepository, sqlmock.Sqlmock, *reviewDigestTestClock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	clock := &reviewDigestTestClock{at: reviewDigestTestBinding().Due.Time().Add(5 * time.Minute)}
	return NewReviewDigestRepository(db, clock), mock, clock
}

func reviewDigestExpectNow(mock sqlmock.Sqlmock, at time.Time) {
	i := digest.NewInstant(at)
	mock.ExpectQuery(regexp.QuoteMeta(reviewDigestNowSQL)).WillReturnRows(sqlmock.NewRows([]string{"seconds", "nanos"}).AddRow(i.Seconds, i.Nanos))
}

func reviewDigestMockRow(b digest.Binding, state string, s *digest.Snapshot) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"caller", "purpose", "due_seconds", "due_nanos", "state", "snapshot_id", "statement_seconds", "statement_nanos", "observed_seconds", "observed_nanos", "expires_seconds", "expires_nanos", "problem_count", "quiz_count", "mvcc_snapshot"})
	exp := digest.NewInstant(b.Due.Time().Add(15 * time.Minute))
	if s == nil {
		return rows.AddRow(b.Caller, b.Purpose, b.Due.Seconds, b.Due.Nanos, state, nil, nil, nil, nil, nil, exp.Seconds, exp.Nanos, nil, nil, nil)
	}
	return rows.AddRow(b.Caller, b.Purpose, b.Due.Seconds, b.Due.Nanos, state, s.ID, s.ObservedAt.Seconds, s.ObservedAt.Nanos, s.ObservedAt.Seconds, s.ObservedAt.Nanos, exp.Seconds, exp.Nanos, s.ProblemCount, s.QuizCount, "100:101:")
}

func reviewDigestExpectRead(mock sqlmock.Sqlmock, b digest.Binding, state string, s *digest.Snapshot) {
	mock.ExpectQuery(regexp.QuoteMeta(reviewDigestReadSQL)).WithArgs(b.RequestID).WillReturnRows(reviewDigestMockRow(b, state, s))
}

func reviewDigestExpectBind(mock sqlmock.Sqlmock, b digest.Binding, at time.Time, state string, s *digest.Snapshot) {
	mock.ExpectBegin()
	reviewDigestExpectNow(mock, at)
	exp := digest.NewInstant(b.Due.Time().Add(15 * time.Minute))
	mock.ExpectExec(regexp.QuoteMeta(reviewDigestInsertSQL)).WithArgs(b.RequestID, b.Caller, b.Purpose, b.Due.Seconds, b.Due.Nanos, exp.Seconds, exp.Nanos).WillReturnResult(sqlmock.NewResult(0, 1))
	reviewDigestExpectRead(mock, b, state, s)
	mock.ExpectCommit()
}

func TestReviewDigestCoverageUnavailable(t *testing.T) {
	r, m, c := reviewDigestMock(t)
	b := reviewDigestTestBinding()
	reviewDigestExpectBind(m, b, c.at, "prepared", nil)
	m.ExpectBegin()
	reviewDigestExpectRead(m, b, "prepared", nil)
	reviewDigestExpectNow(m, c.at)
	m.ExpectRollback()
	got, err := r.GetOrCreate(context.Background(), b)
	if !errors.Is(err, digest.ErrUnavailable) || got != (digest.Snapshot{}) {
		t.Fatalf("expected unavailable without evidence: %v", err)
	}
}

func TestReviewDigestStorageUnavailable(t *testing.T) {
	r, m, _ := reviewDigestMock(t)
	m.ExpectBegin().WillReturnError(errors.New("private credential and SQL"))
	_, err := r.GetOrCreate(context.Background(), reviewDigestTestBinding())
	if err != digest.ErrUnavailable || strings.Contains(err.Error(), "private") {
		t.Fatalf("unsanitized storage failure: %v", err)
	}
}

func TestReviewDigestStorageReplayPrecision(t *testing.T) {
	r, m, c := reviewDigestMock(t)
	b := reviewDigestTestBinding()
	want := digest.Snapshot{ID: "22222222-2222-4222-8222-222222222222", ObservedAt: digest.NewInstant(c.at.Add(-time.Minute + 123456789*time.Nanosecond)), ExpiresAt: digest.NewInstant(b.Due.Time().Add(15 * time.Minute)), ProblemCount: 9007199254740991, QuizCount: 7}
	r.observe = func(context.Context, *sql.Tx, digest.Binding) (reviewDigestObservation, error) {
		t.Error("replay must not observe queues")
		return reviewDigestObservation{}, digest.ErrUnavailable
	}
	reviewDigestExpectBind(m, b, c.at, "ready", &want)
	m.ExpectBegin()
	reviewDigestExpectRead(m, b, "ready", &want)
	reviewDigestExpectNow(m, c.at)
	reviewDigestExpectNow(m, c.at)
	m.ExpectCommit()
	reviewDigestExpectNow(m, c.at)
	got, err := r.GetOrCreate(context.Background(), b)
	if err != nil || got != want {
		t.Fatalf("exact replay differs: got=%+v err=%v", got, err)
	}
}

func TestReviewDigestStorageBindingConflict(t *testing.T) {
	for _, field := range []string{"caller", "purpose", "day"} {
		t.Run(field, func(t *testing.T) {
			r, m, c := reviewDigestMock(t)
			b := reviewDigestTestBinding()
			stored := b
			switch field {
			case "caller":
				stored.Caller = "spiffe://fixture/other"
			case "purpose":
				stored.Purpose = "other-purpose"
			case "day":
				stored.Due.Seconds -= 86400
			}
			m.ExpectBegin()
			reviewDigestExpectNow(m, c.at)
			m.ExpectExec(regexp.QuoteMeta(reviewDigestInsertSQL)).WillReturnResult(sqlmock.NewResult(0, 0))
			m.ExpectQuery(regexp.QuoteMeta(reviewDigestReadSQL)).WithArgs(b.RequestID).WillReturnRows(reviewDigestMockRow(stored, "prepared", nil))
			m.ExpectRollback()
			_, err := r.GetOrCreate(context.Background(), b)
			if err != digest.ErrFailedPrecondition {
				t.Fatalf("binding conflict=%v", err)
			}
		})
	}
}

func TestReviewDigestDatabaseClockDisagreement(t *testing.T) {
	for _, at := range []time.Time{reviewDigestTestBinding().Due.Time().Add(-time.Nanosecond), reviewDigestTestBinding().Due.Time().Add(15 * time.Minute), reviewDigestTestBinding().Due.Time().Add(24 * time.Hour)} {
		t.Run(at.Format(time.RFC3339Nano), func(t *testing.T) {
			r, m, _ := reviewDigestMock(t)
			m.ExpectBegin()
			reviewDigestExpectNow(m, at)
			m.ExpectRollback()
			_, err := r.GetOrCreate(context.Background(), reviewDigestTestBinding())
			if err != digest.ErrFailedPrecondition {
				t.Fatalf("clock disagreement=%v", err)
			}
		})
	}
}

func TestReviewDigestStatementTiming(t *testing.T) {
	b := reviewDigestTestBinding()
	expiry := digest.NewInstant(b.Due.Time().Add(15 * time.Minute))
	valid := reviewDigestObservation{StatementStarted: b.Due, ObservedAt: digest.NewInstant(b.Due.Time().Add(time.Second)), MVCCSnapshot: "100:101:"}
	for _, tc := range []struct {
		name   string
		change func(*reviewDigestObservation)
		want   error
	}{
		{"valid", func(*reviewDigestObservation) {}, nil},
		{"prewindow snapshot later relabeled", func(o *reviewDigestObservation) {
			o.StatementStarted = digest.NewInstant(b.Due.Time().Add(-time.Nanosecond))
		}, digest.ErrFailedPrecondition},
		{"exclusive cutoff", func(o *reviewDigestObservation) { o.ObservedAt = expiry }, digest.ErrFailedPrecondition},
		{"clock moved backward", func(o *reviewDigestObservation) {
			o.StatementStarted = digest.NewInstant(o.ObservedAt.Time().Add(time.Second))
		}, digest.ErrFailedPrecondition},
		{"max exact", func(o *reviewDigestObservation) { o.ProblemCount = digest.MaxCount; o.QuizCount = digest.MaxCount }, nil},
		{"overflow", func(o *reviewDigestObservation) { o.QuizCount = digest.MaxCount + 1 }, digest.ErrOutOfRange},
		{"negative", func(o *reviewDigestObservation) { o.ProblemCount = -1 }, digest.ErrOutOfRange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := valid
			tc.change(&o)
			if err := validateReviewDigestObservation(b, expiry, o); err != tc.want {
				t.Fatalf("observation=%v want %v", err, tc.want)
			}
		})
	}
}

func TestReviewDigestStorageCommitUncertain(t *testing.T) {
	r, m, c := reviewDigestMock(t)
	b := reviewDigestTestBinding()
	reviewDigestExpectBind(m, b, c.at, "prepared", nil)
	m.ExpectBegin()
	reviewDigestExpectRead(m, b, "prepared", nil)
	reviewDigestExpectNow(m, c.at)
	r.observe = func(context.Context, *sql.Tx, digest.Binding) (reviewDigestObservation, error) {
		return reviewDigestObservation{StatementStarted: digest.NewInstant(c.at), ObservedAt: digest.NewInstant(c.at), ProblemCount: 3, QuizCount: 4, MVCCSnapshot: "100:101:"}, nil
	}
	m.ExpectExec(regexp.QuoteMeta(reviewDigestSaveSQL)).WithArgs(b.RequestID, sqlmock.AnyArg(), c.at.Unix(), int32(0), c.at.Unix(), int32(0), int64(3), int64(4), "100:101:").WillReturnResult(sqlmock.NewResult(0, 1))
	reviewDigestExpectNow(m, c.at)
	m.ExpectCommit().WillReturnError(errors.New("connection lost after COMMIT"))
	got, err := r.GetOrCreate(context.Background(), b)
	if err != digest.ErrUnavailable || got != (digest.Snapshot{}) {
		t.Fatalf("uncertain result must not be successful: %v", err)
	}
}

func TestReviewDigestStorageCutoffRace(t *testing.T) {
	r, m, c := reviewDigestMock(t)
	b := reviewDigestTestBinding()
	reviewDigestExpectBind(m, b, c.at, "prepared", nil)
	m.ExpectBegin()
	reviewDigestExpectRead(m, b, "prepared", nil)
	reviewDigestExpectNow(m, c.at)
	r.observe = func(context.Context, *sql.Tx, digest.Binding) (reviewDigestObservation, error) {
		return reviewDigestObservation{StatementStarted: digest.NewInstant(c.at), ObservedAt: digest.NewInstant(c.at), MVCCSnapshot: "100:101:"}, nil
	}
	m.ExpectExec(regexp.QuoteMeta(reviewDigestSaveSQL)).WillReturnResult(sqlmock.NewResult(0, 1))
	reviewDigestExpectNow(m, b.Due.Time().Add(15*time.Minute))
	m.ExpectRollback()
	_, err := r.GetOrCreate(context.Background(), b)
	if err != digest.ErrFailedPrecondition {
		t.Fatalf("late materialization=%v", err)
	}
}

func TestReviewDigestStorageTombstone(t *testing.T) {
	r, m, c := reviewDigestMock(t)
	b := reviewDigestTestBinding()
	reviewDigestExpectBind(m, b, c.at, "evicted", nil)
	m.ExpectBegin()
	reviewDigestExpectRead(m, b, "evicted", nil)
	reviewDigestExpectNow(m, c.at)
	m.ExpectRollback()
	_, err := r.GetOrCreate(context.Background(), b)
	if err != digest.ErrFailedPrecondition {
		t.Fatalf("tombstone recreated: %v", err)
	}
}

func TestReviewDigestStorageCancellation(t *testing.T) {
	r, _, _ := reviewDigestMock(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := r.GetOrCreate(ctx, reviewDigestTestBinding())
	if err != context.Canceled {
		t.Fatalf("cancellation=%v", err)
	}
}

func TestReviewDigestStorageErrorsSanitized(t *testing.T) {
	for _, underlying := range []error{context.Canceled, context.DeadlineExceeded, errors.New("SQL failure")} {
		err := reviewDigestStorageError(context.Background(), errors.Join(errors.New("private SQL and identity"), underlying))
		if strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "SQL") {
			t.Fatal("storage diagnostic escaped its boundary")
		}
	}
}

func TestReviewDigestBindingCommitUncertain(t *testing.T) {
	r, m, c := reviewDigestMock(t)
	b := reviewDigestTestBinding()
	m.ExpectBegin()
	reviewDigestExpectNow(m, c.at)
	m.ExpectExec(regexp.QuoteMeta(reviewDigestInsertSQL)).WillReturnResult(sqlmock.NewResult(0, 1))
	reviewDigestExpectRead(m, b, "prepared", nil)
	m.ExpectCommit().WillReturnError(errors.New("connection lost after binding commit"))
	r.observe = func(context.Context, *sql.Tx, digest.Binding) (reviewDigestObservation, error) {
		t.Fatal("uncertain binding must not enter materialization")
		return reviewDigestObservation{}, nil
	}
	_, err := r.GetOrCreate(context.Background(), b)
	if err != digest.ErrUnavailable {
		t.Fatalf("uncertain binding = %v", err)
	}
}

func TestReviewDigestPostCommitCutoff(t *testing.T) {
	r, m, c := reviewDigestMock(t)
	b := reviewDigestTestBinding()
	snapshot := digest.Snapshot{ID: "22222222-2222-4222-8222-222222222222", ObservedAt: digest.NewInstant(c.at), ExpiresAt: digest.NewInstant(b.Due.Time().Add(15 * time.Minute))}
	reviewDigestExpectBind(m, b, c.at, "ready", &snapshot)
	m.ExpectBegin()
	reviewDigestExpectRead(m, b, "ready", &snapshot)
	reviewDigestExpectNow(m, c.at)
	reviewDigestExpectNow(m, c.at)
	m.ExpectCommit()
	reviewDigestExpectNow(m, snapshot.ExpiresAt.Time())
	got, err := r.GetOrCreate(context.Background(), b)
	if err != digest.ErrFailedPrecondition || got != (digest.Snapshot{}) {
		t.Fatalf("post-commit cutoff returned success: %v", err)
	}
}

// This verifies repository query selection and policy only. The real SQL
// retention tests separately exercise the trigger's database wall-clock guard.
func TestReviewDigestEvictionUsesTrustedDatabaseClock(t *testing.T) {
	r, m, c := reviewDigestMock(t)
	b := reviewDigestTestBinding()
	expiry := digest.NewInstant(b.Due.Time().Add(15 * time.Minute))
	r.nowQuery = `SELECT caller_controlled_seconds, caller_controlled_nanos`
	c.at = expiry.Time().Add(24 * time.Hour)
	m.ExpectBegin()
	m.ExpectQuery(regexp.QuoteMeta(`SELECT expires_seconds, expires_nanos, state FROM public.review_digest_requests WHERE request_id=$1 FOR UPDATE`)).
		WithArgs(b.RequestID).WillReturnRows(sqlmock.NewRows([]string{"expires_seconds", "expires_nanos", "state"}).AddRow(expiry.Seconds, expiry.Nanos, "ready"))
	reviewDigestExpectNow(m, b.Due.Time().Add(5*time.Minute))
	m.ExpectRollback()
	if err := r.EvictExpired(context.Background(), b.RequestID); err != digest.ErrFailedPrecondition {
		t.Fatalf("window/app clock override authorized early eviction: %v", err)
	}
}

func TestReviewDigestEvictionAtCutoffAndCommitUncertainty(t *testing.T) {
	for _, uncertain := range []bool{false, true} {
		t.Run(map[bool]string{false: "exclusive cutoff reached", true: "uncertain commit"}[uncertain], func(t *testing.T) {
			r, m, _ := reviewDigestMock(t)
			b := reviewDigestTestBinding()
			expiry := digest.NewInstant(b.Due.Time().Add(15 * time.Minute))
			m.ExpectBegin()
			m.ExpectQuery(regexp.QuoteMeta(`SELECT expires_seconds, expires_nanos, state FROM public.review_digest_requests WHERE request_id=$1 FOR UPDATE`)).
				WithArgs(b.RequestID).WillReturnRows(sqlmock.NewRows([]string{"expires_seconds", "expires_nanos", "state"}).AddRow(expiry.Seconds, expiry.Nanos, "ready"))
			reviewDigestExpectNow(m, expiry.Time())
			m.ExpectExec(regexp.QuoteMeta(`UPDATE public.review_digest_requests SET state='evicted', problem_count=NULL, quiz_count=NULL WHERE request_id=$1`)).
				WithArgs(b.RequestID).WillReturnResult(sqlmock.NewResult(0, 1))
			commit := m.ExpectCommit()
			var want error
			if uncertain {
				commit.WillReturnError(errors.New("response lost after retention COMMIT"))
				want = digest.ErrUnavailable
			}
			if err := r.EvictExpired(context.Background(), b.RequestID); err != want {
				t.Fatalf("retention outcome = %v, want %v", err, want)
			}
		})
	}
}
