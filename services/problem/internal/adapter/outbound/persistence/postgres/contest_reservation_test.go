package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

func reservationCommand() reservation.Command {
	start := time.Date(2030, 1, 2, 3, 4, 5, 123456789, time.UTC)
	return reservation.Command{Kind: reservation.Reserve, OperationID: "10000000-0000-0000-0000-000000000001", ContestID: "10000000-0000-0000-0000-000000000002", ProblemIDs: []int64{4, 2, 3, 1}, StartsAt: start, EndsAt: start.Add(90 * time.Minute)}
}
func reservationMock(t *testing.T) (*ContestReservationRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return NewContestReservationRepository(db), mock
}
func expectOperationLock(m sqlmock.Sqlmock, c reservation.Command) {
	m.ExpectBegin()
	m.ExpectExec(regexp.QuoteMeta(`INSERT INTO problem_contest_reservation_operation_keys (operation_id) VALUES ($1) ON CONFLICT DO NOTHING`)).WithArgs(c.OperationID).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectQuery(regexp.QuoteMeta(`SELECT operation_id::text FROM problem_contest_reservation_operation_keys WHERE operation_id = $1 FOR UPDATE`)).WithArgs(c.OperationID).WillReturnRows(sqlmock.NewRows([]string{"operation_id"}).AddRow(c.OperationID))
}
func operationRows(c reservation.Command) *sqlmock.Rows {
	binding, _ := json.Marshal(c)
	evidence, _ := json.Marshal(c.Evidence())
	return sqlmock.NewRows([]string{"binding", "evidence"}).AddRow(binding, evidence)
}
func expectNewOperation(m sqlmock.Sqlmock, c reservation.Command, current *reservation.Command) {
	expectOperationLock(m, c)
	m.ExpectQuery(regexp.QuoteMeta(reservationRead)).WithArgs(c.OperationID).WillReturnRows(sqlmock.NewRows([]string{"binding", "evidence"}))
	m.ExpectExec("INSERT INTO problem_contest_reservations").WithArgs(c.ContestID).WillReturnResult(sqlmock.NewResult(0, 1))
	revision := int64(0)
	op := ""
	if current != nil {
		revision = current.ExpectedRevision + 1
		op = current.OperationID
	}
	m.ExpectQuery("SELECT revision, COALESCE").WithArgs(c.ContestID).WillReturnRows(sqlmock.NewRows([]string{"revision", "operation"}).AddRow(revision, op))
	if current != nil {
		m.ExpectQuery(regexp.QuoteMeta(reservationRead)).WithArgs(op).WillReturnRows(operationRows(*current))
	}
}
func problemRows(n int, track string, deleted any) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"id", "track", "deleted_at"})
	for i := 1; i <= n; i++ {
		rows.AddRow(i, track, deleted)
	}
	return rows
}
func expectProblemLocks(m sqlmock.Sqlmock, rows *sqlmock.Rows) {
	m.ExpectQuery(regexp.QuoteMeta(reservationLockProblems)).WithArgs(int64(1), int64(2), int64(3), int64(4)).WillReturnRows(rows)
}
func expectClaims(m sqlmock.Sqlmock, c reservation.Command) {
	for i := 1; i <= 4; i++ {
		rows := sqlmock.NewRows([]string{"contest_id"})
		if c.ExpectedRevision > 0 {
			rows.AddRow(c.ContestID)
		}
		m.ExpectQuery("SELECT contest_id::text FROM problem_contest_reservation_claims").WithArgs(int64(i)).WillReturnRows(rows)
	}
	m.ExpectQuery(regexp.QuoteMeta(`SELECT clock_timestamp()`)).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(c.StartsAt.Add(-24 * time.Hour)))
}
func expectReservationWrites(m sqlmock.Sqlmock, c reservation.Command, fail string) {
	binding, _ := json.Marshal(c.Canonical())
	evidence, _ := json.Marshal(c.Evidence())
	ledger := m.ExpectExec("INSERT INTO problem_contest_reservation_operations").WithArgs(c.OperationID, c.ContestID, c.ExpectedRevision+1, string(binding), string(evidence))
	if fail == "ledger" {
		ledger.WillReturnError(errors.New("ledger failure"))
		return
	}
	ledger.WillReturnResult(sqlmock.NewResult(0, 1))
	if c.ExpectedRevision == 0 {
		claims := m.ExpectExec("INSERT INTO problem_contest_reservation_claims").WithArgs(int64(1), int64(2), int64(3), int64(4), c.ContestID)
		if fail == "claims" {
			claims.WillReturnError(errors.New("fourth claim failure"))
			return
		}
		claims.WillReturnResult(sqlmock.NewResult(0, 4))
	}
	pointer := m.ExpectExec("UPDATE problem_contest_reservations SET revision").WithArgs(c.ContestID, c.ExpectedRevision+1, c.OperationID, c.ExpectedRevision)
	if fail == "pointer" {
		pointer.WillReturnError(errors.New("pointer failure"))
		return
	}
	pointer.WillReturnResult(sqlmock.NewResult(0, 1))
}

func TestContestReservationFourProblemAtomicityAndRollback(t *testing.T) {
	for _, failure := range []string{"", "ledger", "claims", "pointer", "commit"} {
		t.Run(failure, func(t *testing.T) {
			repo, m := reservationMock(t)
			c := reservationCommand()
			expectNewOperation(m, c, nil)
			expectProblemLocks(m, problemRows(4, "dsa", nil))
			expectClaims(m, c)
			expectReservationWrites(m, c, failure)
			if failure == "" {
				m.ExpectCommit()
			} else if failure == "commit" {
				m.ExpectCommit().WillReturnError(errors.New("lost commit reply"))
			} else {
				m.ExpectRollback()
			}
			got, err := repo.Apply(context.Background(), c)
			if failure == "" {
				if err != nil || !got.Matches(c) {
					t.Fatalf("got %v, %v", got, err)
				}
			} else if err == nil || got.OperationID != "" {
				t.Fatalf("returned evidence from failed commit: %v %v", got, err)
			}
		})
	}
}
func TestContestReservationRefusesMissingDeletedAndNonDSA(t *testing.T) {
	for _, test := range []struct {
		name    string
		n       int
		track   string
		deleted any
	}{{"fourth missing", 3, "dsa", nil}, {"deleted", 4, "dsa", time.Now()}, {"premium", 4, "beyond-leetcode", nil}, {"unknown", 4, "unknown", nil}} {
		t.Run(test.name, func(t *testing.T) {
			repo, m := reservationMock(t)
			c := reservationCommand()
			expectNewOperation(m, c, nil)
			expectProblemLocks(m, problemRows(test.n, test.track, test.deleted))
			m.ExpectRollback()
			if _, err := repo.Apply(context.Background(), c); !errors.Is(err, domain.ErrProblemNotFound) {
				t.Fatalf("got %v", err)
			}
		})
	}
}
func TestContestReservationForeignOwnerAndRevisionDrift(t *testing.T) {
	t.Run("foreign owner", func(t *testing.T) {
		repo, m := reservationMock(t)
		c := reservationCommand()
		expectNewOperation(m, c, nil)
		expectProblemLocks(m, problemRows(4, "dsa", nil))
		m.ExpectQuery("SELECT contest_id::text FROM problem_contest_reservation_claims").WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"contest_id"}).AddRow("10000000-0000-0000-0000-000000000003"))
		m.ExpectRollback()
		if _, err := repo.Apply(context.Background(), c); !errors.Is(err, reservation.ErrConflict) {
			t.Fatal(err)
		}
	})
	t.Run("revision drift", func(t *testing.T) {
		repo, m := reservationMock(t)
		c := reservationCommand()
		old := c
		old.OperationID = "10000000-0000-0000-0000-000000000003"
		expectNewOperationDrift(m, c, old)
		m.ExpectRollback()
		if _, err := repo.Apply(context.Background(), c); !errors.Is(err, reservation.ErrConflict) {
			t.Fatal(err)
		}
	})
}
func expectNewOperationDrift(m sqlmock.Sqlmock, c, old reservation.Command) {
	expectOperationLock(m, c)
	m.ExpectQuery(regexp.QuoteMeta(reservationRead)).WithArgs(c.OperationID).WillReturnRows(sqlmock.NewRows([]string{"binding", "evidence"}))
	m.ExpectExec("INSERT INTO problem_contest_reservations").WithArgs(c.ContestID).WillReturnResult(sqlmock.NewResult(0, 0))
	m.ExpectQuery("SELECT revision, COALESCE").WithArgs(c.ContestID).WillReturnRows(sqlmock.NewRows([]string{"revision", "operation"}).AddRow(1, old.OperationID))
}
func TestContestReservationReplayAndCompleteBindingDrift(t *testing.T) {
	mutations := []struct {
		name   string
		change func(*reservation.Command)
	}{
		{"same", func(*reservation.Command) {}}, {"contest", func(c *reservation.Command) { c.ContestID = "10000000-0000-0000-0000-000000000003" }},
		{"revision and kind", func(c *reservation.Command) { c.ExpectedRevision = 1; c.Kind = reservation.Reschedule }},
		{"problem", func(c *reservation.Command) { c.ProblemIDs[0] = 5 }}, {"order", func(c *reservation.Command) { c.ProblemIDs[0], c.ProblemIDs[1] = c.ProblemIDs[1], c.ProblemIDs[0] }},
		{"window", func(c *reservation.Command) {
			c.StartsAt = c.StartsAt.Add(time.Nanosecond)
			c.EndsAt = c.EndsAt.Add(time.Nanosecond)
		}},
	}
	for _, test := range mutations {
		t.Run(test.name, func(t *testing.T) {
			repo, m := reservationMock(t)
			old := reservationCommand()
			c := old.Canonical()
			test.change(&c)
			expectOperationLock(m, c)
			m.ExpectQuery(regexp.QuoteMeta(reservationRead)).WithArgs(c.OperationID).WillReturnRows(operationRows(old))
			if test.name == "same" {
				m.ExpectCommit()
			} else {
				m.ExpectRollback()
			}
			got, err := repo.Apply(context.Background(), c)
			if test.name == "same" {
				if err != nil || !got.Matches(old) {
					t.Fatalf("%v %v", got, err)
				}
			} else if !errors.Is(err, reservation.ErrConflict) {
				t.Fatalf("%v", err)
			}
		})
	}
}
func TestContestReservationRescheduleAndLockWaitCrossingStart(t *testing.T) {
	for _, crossing := range []bool{false, true} {
		t.Run(map[bool]string{false: "reschedule", true: "post-lock cutoff"}[crossing], func(t *testing.T) {
			repo, m := reservationMock(t)
			old := reservationCommand()
			c := old.Canonical()
			c.Kind = reservation.Reschedule
			c.ExpectedRevision = 1
			c.OperationID = "10000000-0000-0000-0000-000000000003"
			c.StartsAt = c.StartsAt.Add(time.Hour)
			c.EndsAt = c.EndsAt.Add(time.Hour)
			expectNewOperation(m, c, &old)
			expectProblemLocks(m, problemRows(4, "dsa", nil))
			for i := 1; i <= 4; i++ {
				m.ExpectQuery("SELECT contest_id::text FROM problem_contest_reservation_claims").WithArgs(int64(i)).WillReturnRows(sqlmock.NewRows([]string{"contest_id"}).AddRow(c.ContestID))
			}
			now := old.StartsAt.Add(-time.Second)
			if crossing {
				now = old.StartsAt
			}
			m.ExpectQuery(regexp.QuoteMeta(`SELECT clock_timestamp()`)).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(now))
			if crossing {
				m.ExpectRollback()
			} else {
				expectReservationWrites(m, c, "")
				m.ExpectCommit()
			}
			got, err := repo.Apply(context.Background(), c)
			if crossing {
				if !errors.Is(err, reservation.ErrConflict) {
					t.Fatal(err)
				}
			} else if err != nil || !got.Matches(c) {
				t.Fatalf("%v %v", got, err)
			}
		})
	}
}
func TestContestReservationResolveUnknownReplayAndConflict(t *testing.T) {
	for _, mode := range []string{"unknown", "replay", "conflict", "corrupt"} {
		t.Run(mode, func(t *testing.T) {
			repo, m := reservationMock(t)
			old := reservationCommand()
			c := old.Canonical()
			if mode == "conflict" {
				c.ProblemIDs[0] = 5
			}
			m.ExpectBegin()
			rows := sqlmock.NewRows([]string{"binding", "evidence"})
			if mode != "unknown" {
				rows = operationRows(old)
			}
			if mode == "corrupt" {
				rows = sqlmock.NewRows([]string{"binding", "evidence"}).AddRow([]byte(`{}`), []byte(`{}`))
			}
			m.ExpectQuery(regexp.QuoteMeta(reservationRead)).WithArgs(c.OperationID).WillReturnRows(rows)
			if mode == "conflict" || mode == "corrupt" {
				m.ExpectRollback()
			} else {
				m.ExpectCommit()
			}
			got, err := repo.Resolve(context.Background(), c)
			switch mode {
			case "unknown":
				if err != nil || got != nil {
					t.Fatalf("%v %v", got, err)
				}
			case "replay":
				if err != nil || got == nil || !got.Matches(old) {
					t.Fatalf("%v %v", got, err)
				}
			default:
				if err == nil || got != nil {
					t.Fatalf("%v %v", got, err)
				}
			}
		})
	}
}

func TestContestReservationExcludesComponentBeforeClaim(t *testing.T) {
	for _, name := range []string{"LEARNING_PRACTICE_TLS_DIR", "PREMIUM_PRACTICE_ENABLED", "QUIZ_DIFFICULTY_ENABLED", "CODING_REFERENCE_ENABLED", "CPP_TEMPLATE_ENABLED"} {
		t.Setenv(name, "true")
	}
	repo, m := reservationMock(t)
	c := reservationCommand()
	expectNewOperation(m, c, nil)
	m.ExpectQuery("FROM problems WHERE id IN .* AND judge_mode = '' ORDER BY id FOR UPDATE").WithArgs(1, 2, 3, 4).WillReturnRows(problemRows(3, "dsa", nil))
	m.ExpectRollback()
	if _, err := repo.Apply(context.Background(), c); !errors.Is(err, domain.ErrProblemNotFound) {
		t.Fatalf("component reservation: %v", err)
	}
}
