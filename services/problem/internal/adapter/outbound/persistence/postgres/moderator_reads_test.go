package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

const moderatorReviewID = "81000000-0000-4000-8000-000000000001"
const moderatorSecondID = "81000000-0000-4000-8000-000000000002"
const moderatorContentID = "82000000-0000-4000-8000-000000000001"
const moderatorRevisionID = "83000000-0000-4000-8000-000000000001"
const moderatorQuizID = "84000000-0000-4000-8000-000000000001"
const moderatorActorID = "85000000-0000-4000-8000-000000000001"
const moderatorDecisionID = "86000000-0000-4000-8000-000000000001"

var moderatorPendingAt = time.Date(2026, 12, 13, 1, 2, 3, 123456000, time.UTC)
var moderatorColumns = []string{"review", "content", "revision", "quiz", "kind", "state", "track", "pending", "claimed", "decision", "consistent"}

func moderatorValues(state string) []driver.Value {
	v := []driver.Value{moderatorReviewID, moderatorContentID, moderatorRevisionID, moderatorQuizID,
		"quiz", state, "dsa", moderatorPendingAt, nil, nil, true}
	if state == "claimed" || state == "decided" {
		v[8] = moderatorActorID
	}
	if state == "decided" {
		v[9] = moderatorDecisionID
	}
	return v
}

func moderatorDetailColumns() []string {
	return append(append([]string{}, moderatorColumns...), "number", "question", "options", "correct", "explanation")
}

func moderatorDetailValues(state string) []driver.Value {
	v := moderatorValues(state)
	if state == "decided" {
		return append(v, nil, nil, nil, nil, nil)
	}
	return append(v, int64(7), "Submitted question", `["A","B","C","D"]`, int64(2), "Private explanation")
}

func moderatorMock(t *testing.T) (*ModeratorReadStore, sqlmock.Sqlmock) {
	t.Helper()
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return NewModeratorReadStore(db), m
}

func TestModeratorReadQueuePagingAndMetadata(t *testing.T) {
	s, m := moderatorMock(t)
	first := moderatorValues("pending")
	second := moderatorValues("claimed")
	second[6] = "beyond-leetcode"
	second[0] = moderatorSecondID
	m.ExpectQuery(regexp.QuoteMeta(moderatorQueueSQL)).WithArgs(nil, nil, 2).
		WillReturnRows(sqlmock.NewRows(moderatorColumns).AddRow(first...).AddRow(second...)).RowsWillBeClosed()
	rows, err := s.Queue(context.Background(), nil, 2)
	if err != nil || len(rows) != 2 || rows[0].Quiz != nil || rows[1].Quiz != nil ||
		rows[0].ReviewID != moderatorReviewID || rows[1].Track != "beyond-leetcode" || rows[1].ClaimedBy != moderatorActorID || !rows[0].Consistent {
		t.Fatalf("queue failed: %v", err)
	}
	cursor := &community.ReviewCursor{PendingAt: moderatorPendingAt, ReviewID: moderatorReviewID}
	m.ExpectQuery(regexp.QuoteMeta(moderatorQueueSQL)).WithArgs(cursor.PendingAt, cursor.ReviewID, 101).
		WillReturnRows(sqlmock.NewRows(moderatorColumns).AddRow(second...)).RowsWillBeClosed()
	rows, err = s.Queue(context.Background(), cursor, 101)
	if err != nil || len(rows) != 1 || rows[0].ReviewID != moderatorSecondID {
		t.Fatalf("exclusive cursor failed: %v", err)
	}
	m.ExpectQuery(regexp.QuoteMeta(moderatorQueueSQL)).WithArgs(nil, nil, 1).
		WillReturnRows(sqlmock.NewRows(moderatorColumns))
	if rows, err = s.Queue(context.Background(), nil, 1); err != nil || rows == nil || len(rows) != 0 {
		t.Fatalf("empty queue failed: %v", err)
	}
}

func TestModeratorReadDetailSubmittedRevisionAndFinalDecision(t *testing.T) {
	for _, state := range []string{"pending", "claimed", "decided"} {
		t.Run(state, func(t *testing.T) {
			s, m := moderatorMock(t)
			m.ExpectQuery(regexp.QuoteMeta(moderatorDetailSQL)).WithArgs(moderatorReviewID).
				WillReturnRows(sqlmock.NewRows(moderatorDetailColumns()).AddRow(moderatorDetailValues(state)...)).RowsWillBeClosed()
			r, err := s.Detail(context.Background(), moderatorReviewID)
			if err != nil || r.RevisionID != moderatorRevisionID || r.QuizID != moderatorQuizID {
				t.Fatalf("detail failed: %v", err)
			}
			if state == "decided" {
				if r.Quiz != nil || r.DecisionID != moderatorDecisionID {
					t.Fatal("final decision lost or Quiz disclosed")
				}
			} else if r.Quiz == nil || r.Quiz.ID() != r.RevisionID || r.Quiz.ContentID() != r.ContentID ||
				r.Quiz.Number() != 7 || r.Quiz.CorrectOption() != 2 || r.Quiz.Explanation() != "Private explanation" {
				t.Fatal("exact submitted Quiz not retained")
			}
		})
	}
}

func TestModeratorReadQueueRejectsCorruptionWithoutPartialPage(t *testing.T) {
	for _, scenario := range []string{"false-witness", "missing-witness", "foreign-kind", "track", "null-pending", "claim", "decision", "malformed-id", "decided", "duplicate", "reversed", "over-limit", "iteration", "scan"} {
		t.Run(scenario, func(t *testing.T) {
			s, m := moderatorMock(t)
			good := moderatorValues("pending")
			bad := moderatorValues("pending")
			bad[0] = moderatorSecondID
			limit := 2
			switch scenario {
			case "false-witness":
				bad[10] = false
			case "missing-witness":
				bad[10] = nil
			case "foreign-kind":
				bad[4] = "problem"
			case "track":
				bad[6] = "reserved"
			case "null-pending":
				bad[7] = nil
			case "claim":
				bad[8] = moderatorActorID
			case "decision":
				bad[9] = moderatorDecisionID
			case "malformed-id":
				bad[2] = "bad"
			case "decided":
				bad = moderatorValues("decided")
			case "duplicate":
				bad[0] = moderatorReviewID
			case "reversed":
				bad[7] = moderatorPendingAt.Add(-time.Second)
			case "over-limit":
				limit = 1
			}
			result := sqlmock.NewRows(moderatorColumns).AddRow(good...).AddRow(bad...)
			if scenario == "iteration" {
				result.RowError(1, errors.New("private iteration diagnostic"))
			}
			if scenario == "scan" {
				result = sqlmock.NewRows([]string{"bad"}).AddRow("private")
			}
			m.ExpectQuery(regexp.QuoteMeta(moderatorQueueSQL)).WithArgs(nil, nil, limit).WillReturnRows(result).RowsWillBeClosed()
			rows, err := s.Queue(context.Background(), nil, limit)
			if err != reviewlifecycle.ErrUnavailable || rows != nil {
				t.Fatalf("partial/corrupt queue escaped: %v", err)
			}
		})
	}
	s, m := moderatorMock(t)
	cursor := &community.ReviewCursor{PendingAt: moderatorPendingAt, ReviewID: moderatorReviewID}
	m.ExpectQuery(regexp.QuoteMeta(moderatorQueueSQL)).WithArgs(cursor.PendingAt, cursor.ReviewID, 1).
		WillReturnRows(sqlmock.NewRows(moderatorColumns).AddRow(moderatorValues("pending")...))
	if rows, err := s.Queue(context.Background(), cursor, 1); err != reviewlifecycle.ErrUnavailable || rows != nil {
		t.Fatal("cursor equality accepted")
	}
}

func TestModeratorReadDetailRejectsCorruptOrPrivateFinalPayload(t *testing.T) {
	for _, scenario := range []string{"witness", "null-witness", "review-id", "duplicate-option", "trim-question", "trim-option", "trim-explanation", "malformed-options", "missing-payload", "correct-range", "zero-number", "final-payload", "final-missing-decision", "claim-missing"} {
		t.Run(scenario, func(t *testing.T) {
			s, m := moderatorMock(t)
			v := moderatorDetailValues("claimed")
			switch scenario {
			case "witness":
				v[10] = false
			case "null-witness":
				v[10] = nil
			case "review-id":
				v[0] = moderatorSecondID
			case "duplicate-option":
				v[13] = `["A","A","C","D"]`
			case "trim-question":
				v[12] = " Submitted question"
			case "trim-option":
				v[13] = `["A ","B","C","D"]`
			case "trim-explanation":
				v[15] = "Private explanation "
			case "malformed-options":
				v[13] = `{"answer":"B"}`
			case "missing-payload":
				v[12] = nil
			case "correct-range":
				v[14] = int64(4294967298)
			case "zero-number":
				v[11] = int64(0)
			case "final-payload":
				v = moderatorDetailValues("decided")
				v[12] = "Private question"
			case "final-missing-decision":
				v = moderatorDetailValues("decided")
				v[9] = nil
			case "claim-missing":
				v[8] = nil
			}
			m.ExpectQuery(regexp.QuoteMeta(moderatorDetailSQL)).WithArgs(moderatorReviewID).
				WillReturnRows(sqlmock.NewRows(moderatorDetailColumns()).AddRow(v...))
			got, err := s.Detail(context.Background(), moderatorReviewID)
			if err != reviewlifecycle.ErrUnavailable || got != (community.ModeratorRecord{}) {
				t.Fatalf("corrupt or private detail escaped: %v", err)
			}
		})
	}
}

func TestModeratorReadInputAbsenceAndSanitizedErrors(t *testing.T) {
	s, m := moderatorMock(t)
	for _, limit := range []int{-1, 0, 102} {
		if _, err := s.Queue(context.Background(), nil, limit); err != reviewlifecycle.ErrInvalid {
			t.Fatal(err)
		}
	}
	for _, cursor := range []*community.ReviewCursor{{}, {PendingAt: moderatorPendingAt, ReviewID: "bad"}} {
		if _, err := s.Queue(context.Background(), cursor, 1); err != reviewlifecycle.ErrInvalid {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"", "bad", "00000000-0000-0000-0000-000000000000"} {
		if _, err := s.Detail(context.Background(), id); err != domain.ErrProblemNotFound {
			t.Fatal(err)
		}
	}
	m.ExpectQuery(regexp.QuoteMeta(moderatorDetailSQL)).WithArgs(moderatorReviewID).
		WillReturnRows(sqlmock.NewRows(moderatorDetailColumns()))
	if _, err := s.Detail(context.Background(), moderatorReviewID); err != domain.ErrProblemNotFound {
		t.Fatal(err)
	}
	m.ExpectQuery(regexp.QuoteMeta(moderatorDetailSQL)).WithArgs(moderatorReviewID).
		WillReturnError(errors.New("private source and driver diagnostics"))
	if r, err := s.Detail(context.Background(), moderatorReviewID); err != reviewlifecycle.ErrUnavailable || r != (community.ModeratorRecord{}) {
		t.Fatal(err)
	}
	m.ExpectQuery(regexp.QuoteMeta(moderatorQueueSQL)).WithArgs(nil, nil, 1).
		WillReturnError(errors.New("private answer and driver diagnostics"))
	if rows, err := s.Queue(context.Background(), nil, 1); err != reviewlifecycle.ErrUnavailable || rows != nil {
		t.Fatal(err)
	}
	for _, store := range []*ModeratorReadStore{nil, NewModeratorReadStore(nil)} {
		if _, err := store.Queue(context.Background(), nil, 1); err != reviewlifecycle.ErrUnavailable {
			t.Fatal(err)
		}
		if _, err := store.Detail(context.Background(), moderatorReviewID); err != reviewlifecycle.ErrUnavailable {
			t.Fatal(err)
		}
	}
}

func TestModeratorReadSQLPrivacyAndMembership(t *testing.T) {
	for _, private := range []string{"question", "options", "correct_option", "explanation", "reason", "comment", "receipt", "source", "object_key"} {
		if strings.Contains(moderatorQueueSQL, private) {
			t.Fatalf("queue SQL references private field %s", private)
		}
	}
	for _, query := range []string{moderatorQueueSQL, moderatorDetailSQL} {
		for _, required := range []string{
			"LEFT JOIN public.review_admissions", "LEFT JOIN public.review_prechecks", "LEFT JOIN public.review_reservations",
			"c.current_review_id=r.id", "q.deleted_at IS NULL AND NOT q.is_hidden AND q.track IN ('dsa','beyond-leetcode')", "c.track=q.track AND c.track IN ('dsa','beyond-leetcode')",
			"v.id=r.revision_id AND v.content_id=c.id AND v.kind='quiz'", "qr.validator_revision=r.validator_revision",
			"a.review_id=r.id AND a.content_id=c.id", "a.revision_id=v.id AND a.author_id=c.author_id",
			"a.observed_at<=r.submitted_at AND r.submitted_at<a.valid_until",
			"pc.revision_id=v.id AND pc.outcome='passed'", "pc.completed_at BETWEEN r.submitted_at AND r.pending_at",
			"held.author_id=c.author_id AND held.slot BETWEEN 1 AND 3", "held.review_id IS NULL AND d.id IS NOT NULL",
			"d.decided_by=r.claimed_by AND d.decided_at>=r.claimed_at",
		} {
			if !strings.Contains(query, required) {
				t.Fatalf("missing owning predicate: %s", required)
			}
		}
		for _, forbidden := range []string{"FOR UPDATE", "clock_timestamp", "CURRENT_TIMESTAMP", "now()", "c.public_revision_id", "OFFSET"} {
			if strings.Contains(query, forbidden) {
				t.Fatalf("unexpected read predicate: %s", forbidden)
			}
		}
	}
	if !strings.Contains(moderatorQueueSQL, "(r.pending_at,r.id)>($1::timestamptz,$2::uuid)") ||
		!strings.Contains(moderatorQueueSQL, "ORDER BY r.pending_at ASC NULLS FIRST,r.id ASC LIMIT $3") {
		t.Fatal("bounded exclusive keyset missing")
	}
	for _, field := range []string{"v.revision_number", "qr.question", "to_json(qr.options)::text", "qr.correct_option", "qr.explanation"} {
		if !strings.Contains(moderatorDetailSQL, "CASE WHEN r.state<>'decided' THEN "+field+" END") {
			t.Fatal("final detail can select private payload")
		}
	}
}

// Cancel at successful row close to exercise the final guard deterministically,
// including Queue's EOF path. No timer race or two-second sleep is necessary.
type moderatorCancelConnector struct {
	cancel        context.CancelFunc
	deadline      time.Time
	queriedAt     time.Time
	queue, closed bool
}
type moderatorCancelDriver struct{}
type moderatorCancelConn struct{ owner *moderatorCancelConnector }
type moderatorCancelRows struct {
	owner *moderatorCancelConnector
	read  bool
}

func (c *moderatorCancelConnector) Connect(context.Context) (driver.Conn, error) {
	return &moderatorCancelConn{c}, nil
}
func (*moderatorCancelConnector) Driver() driver.Driver { return moderatorCancelDriver{} }
func (moderatorCancelDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("connector only")
}
func (*moderatorCancelConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (*moderatorCancelConn) Close() error { return nil }
func (*moderatorCancelConn) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected transaction")
}
func (c *moderatorCancelConn) QueryContext(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	c.owner.deadline, _ = ctx.Deadline()
	c.owner.queriedAt = time.Now()
	return &moderatorCancelRows{owner: c.owner}, nil
}
func (r *moderatorCancelRows) Columns() []string {
	if r.owner.queue {
		return moderatorColumns
	}
	return moderatorDetailColumns()
}
func (r *moderatorCancelRows) Close() error { r.owner.closed = true; r.owner.cancel(); return nil }
func (r *moderatorCancelRows) Next(dest []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read = true
	if r.owner.queue {
		copy(dest, moderatorValues("pending"))
	} else {
		copy(dest, moderatorDetailValues("claimed"))
	}
	return nil
}

func TestModeratorReadCancellationAndDeadline(t *testing.T) {
	for _, queue := range []bool{false, true} {
		for _, budget := range []time.Duration{time.Minute, time.Second} {
			ctx, cancel := context.WithTimeout(context.Background(), budget)
			callerDeadline, _ := ctx.Deadline()
			connector := &moderatorCancelConnector{cancel: cancel, queue: queue}
			db := sql.OpenDB(connector)
			store := NewModeratorReadStore(db)
			before := time.Now()
			if queue {
				if rows, err := store.Queue(ctx, nil, 1); !errors.Is(err, context.Canceled) || rows != nil {
					t.Fatalf("queue cancellation: %v", err)
				}
			} else {
				if r, err := store.Detail(ctx, moderatorReviewID); !errors.Is(err, context.Canceled) || r != (community.ModeratorRecord{}) {
					t.Fatalf("detail cancellation: %v", err)
				}
			}
			cancel()
			db.Close()
			if !connector.closed || connector.deadline.Before(before) || connector.deadline.After(connector.queriedAt.Add(2*time.Second)) || connector.deadline.After(callerDeadline) {
				t.Fatal("primary read budget/closure violated")
			}
			if budget == time.Second && !connector.deadline.Equal(callerDeadline) {
				t.Fatal("earlier caller deadline changed")
			}
		}
	}
	s, _ := moderatorMock(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Queue(ctx, nil, 1); err != context.Canceled {
		t.Fatal(err)
	}
	if _, err := s.Detail(ctx, moderatorReviewID); err != context.Canceled {
		t.Fatal(err)
	}
}
