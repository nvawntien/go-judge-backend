package postgres

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"go-judge-system/services/notification/internal/domain"
)

func TestDigestCandidateNativeTimestampPrecision(t *testing.T) {
	codec := pgtype.NewMap()
	for _, year := range []int{1965, 2026, 9999} {
		for _, nanos := range []int{0, 1, 999, 1000, 123456789, 999999999} {
			native := time.Date(year, 1, 2, 3, 4, 5, nanos, time.UTC)
			projected, remainder := digestObservedProjection(native)
			encoded, err := codec.Encode(pgtype.TimestamptzOID, pgtype.BinaryFormatCode, pgtype.Timestamptz{Time: native, Valid: true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var stored time.Time
			if err = codec.Scan(pgtype.TimestamptzOID, pgtype.BinaryFormatCode, encoded, &stored); err != nil {
				t.Fatal(err)
			}
			if !stored.Equal(projected) {
				t.Fatal("projection differs from the actual PostgreSQL driver codec")
			}
			exact, err := digestObservedExact(stored, remainder)
			if err != nil || !exact.Equal(native) {
				t.Fatal("native observation precision lost", err)
			}
		}
	}
	for _, remainder := range []int16{-1, 1000} {
		if _, err := digestObservedExact(time.Unix(0, 0), remainder); !errors.Is(err, domain.ErrConflict) {
			t.Fatal("invalid native remainder accepted")
		}
	}
	if _, err := digestObservedExact(time.Unix(0, 1), 0); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("non-projected database observation accepted")
	}
}

func TestDigestCandidateWindowAndStableIdentity(t *testing.T) {
	due, cutoff, _, err := digestWindow("2026-12-08")
	if err != nil {
		t.Fatal(err)
	}
	if due.UTC().Format(time.RFC3339) != "2026-12-08T02:00:00Z" || cutoff.Sub(due) != 15*time.Minute {
		t.Fatal("local window changed")
	}
	expected := uuid.NewSHA1(uuid.NameSpaceOID, []byte("moderator_daily/2026-12-08/counts"))
	if DigestRequestID("2026-12-08", "counts") != expected || DigestRequestID("2026-12-09", "counts") == expected || DigestRequestID("2026-12-08", "directory") == expected {
		t.Fatal("request identity changed")
	}
	if _, _, _, err = digestWindow("not-a-date"); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
}
func TestDigestCandidateRetryBudgetSurvivesRestart(t *testing.T) {
	start := time.Unix(100, 0)
	// Inputs are durable SQL counters, deliberately passed into a new invocation for every call.
	for _, test := range []struct {
		calls, wc int
		elapsed   time.Duration
		want      int
		failure   error
	}{
		{0, 0, 0, 1, nil}, {1, 1, time.Second, 2, nil}, {2, 2, 2 * time.Second, 3, nil},
		{3, 3, 3 * time.Second, 0, domain.ErrUnavailable}, {3, 3, 5 * time.Second, 1, nil},
		{8, 2, time.Second, 3, nil}, {9, 3, 20 * time.Second, 0, domain.ErrDeadline},
	} {
		previous := start
		if test.calls == 0 {
			previous = time.Time{}
		}
		next, _, err := nextDigestBudget(start.Add(test.elapsed), test.calls, test.wc, previous)
		if next != test.want || !errors.Is(err, test.failure) {
			t.Fatalf("budget %d/%d: %d %v", test.calls, test.wc, next, err)
		}
	}
}
func TestDigestCandidateEvidenceValidation(t *testing.T) {
	due, cutoff, _, _ := digestWindow("2026-12-08")
	s := DigestSession{date: "2026-12-08", due: due, cutoff: cutoff}
	valid := DigestEvidence{RequestID: DigestRequestID(s.date, "counts"), SnapshotID: uuid.New(), ObservedAt: due, ExpiresAt: cutoff, Problems: 1}
	if err := s.validateEvidence("counts", valid); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*DigestEvidence){func(e *DigestEvidence) { e.RequestID = uuid.New() }, func(e *DigestEvidence) { e.SnapshotID = uuid.Nil }, func(e *DigestEvidence) { e.ExpiresAt = cutoff.Add(time.Second) }, func(e *DigestEvidence) { e.ObservedAt = cutoff }, func(e *DigestEvidence) { e.Quizzes = -1 }, func(e *DigestEvidence) { e.Problems = 1 << 53 }} {
		bad := valid
		mutate(&bad)
		if !errors.Is(s.validateEvidence("counts", bad), domain.ErrConflict) {
			t.Fatal("invalid source evidence accepted")
		}
	}
}
func TestDigestCandidateRecoversActualLateEffect(t *testing.T) {
	date := "2026-12-08"
	recipient := uuid.New()
	target := DigestTargetID(date, recipient)
	status := "committed"
	_, cutoff, _, _ := digestWindow(date)
	observed := cutoff.Add(time.Minute)
	actual, err := digestRecoveredRecipient(date, recipient, &target, &status, observed)
	if err != nil || !actual.Exists || actual.TargetID != target || !actual.ObservedAt.Equal(observed) {
		t.Fatal("actual late effect was discarded or observation invented", err)
	}
	absent, err := digestRecoveredRecipient(date, recipient, nil, nil, observed)
	if err != nil || absent.Exists {
		t.Fatal("primary absence fabricated an effect", err)
	}
	wrong := uuid.New()
	if _, err = digestRecoveredRecipient(date, recipient, &wrong, &status, observed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unrelated target accepted")
	}
	pending := "pending"
	if _, err = digestRecoveredRecipient(date, recipient, &target, &pending, observed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("unresolved target treated as absence/commit")
	}
}
func TestDigestCandidateSanitizedErrors(t *testing.T) {
	if got := digestCandidateError(errors.New("private DB detail")); got != domain.ErrUnavailable {
		t.Fatal("raw error escaped")
	}
	if got := digestCandidateError(&pgconn.PgError{Code: "23514", Message: "private constraint data"}); got != domain.ErrConflict {
		t.Fatal("constraint category lost")
	}
}
