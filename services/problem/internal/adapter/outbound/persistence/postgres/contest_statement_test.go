package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/application/usecase"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

func statementAccess(c reservation.Command) reservation.StatementAccess {
	return reservation.StatementAccess{StatementRequest: reservation.StatementRequest{UserID: "10000000-0000-0000-0000-000000000010", ContestID: c.ContestID, ProblemID: 2}, RegistrationID: "10000000-0000-0000-0000-000000000011", ScheduleRevision: c.ExpectedRevision + 1, Policy: reservation.StatementPolicy, StartsAt: c.StartsAt, EndsAt: c.EndsAt, EvaluatedAt: c.StartsAt}
}
func statementProblemRows(c reservation.Command, track string, deleted any) *sqlmock.Rows {
	return sqlmock.NewRows(strings.Split("id,title_slug,title,description,input_format,output_format,difficulty,examples,constraints,hints,time_limit,memory_limit,track,is_hidden,created_at,updated_at,deleted_at", ",")).AddRow(2, "statement-fixture", "Statement", "Public statement", "Input", "Output", "easy", `[{"input":"example input","output":"example output","explanation":"example explanation"}]`, `["constraint"]`, `["hint"]`, 1.5, 128, track, true, c.StartsAt, c.StartsAt, deleted)
}
func expectStatementAnchor(m sqlmock.Sqlmock, a reservation.StatementAccess, revision int64, c reservation.Command) {
	m.ExpectBegin()
	m.ExpectQuery(regexp.QuoteMeta(reservationMetadataAnchor)).WithArgs(a.ContestID).WillReturnRows(sqlmock.NewRows([]string{"revision", "operation"}).AddRow(revision, c.OperationID))
}
func expectStatementTags(m sqlmock.Sqlmock, a reservation.StatementAccess) {
	m.ExpectQuery(regexp.QuoteMeta(contestStatementTags)).WithArgs(a.ProblemID).WillReturnRows(sqlmock.NewRows([]string{"id", "name", "slug", "description", "is_active", "created_at", "updated_at"}).AddRow(7, "Inactive public tag", "inactive", "", false, a.StartsAt, a.StartsAt))
}
func TestContestStatementCurrentBindingAndClock(t *testing.T) {
	for _, mode := range []string{"start inclusive", "during", "end inclusive", "long after end", "before start", "future evaluation", "stale revision", "foreign evidence", "foreign membership", "start drift", "end drift", "foreign claim", "missing claim", "non DSA", "deleted", "missing problem", "corrupt ledger", "commit failure", "tag failure", "row failure"} {
		t.Run(mode, func(t *testing.T) {
			repo, m := reservationMock(t)
			c := reservationCommand()
			a := statementAccess(c)
			now := a.StartsAt
			want := error(reservation.ErrConflict)
			switch mode {
			case "during":
				now = now.Add(time.Minute)
			case "end inclusive":
				now = a.EndsAt
				a.EvaluatedAt = now
			case "long after end":
				now = a.EndsAt.AddDate(10, 0, 0)
				a.EvaluatedAt = now
			case "before start":
				now = now.Add(-time.Nanosecond)
			case "future evaluation":
				a.EvaluatedAt = now.Add(time.Nanosecond)
			case "foreign membership":
				a.ProblemID = 5
			case "start drift":
				a.StartsAt = a.StartsAt.Add(-time.Second)
			case "end drift":
				a.EndsAt = a.EndsAt.Add(time.Second)
			}
			revision := int64(1)
			if mode == "stale revision" {
				revision = 2
			}
			expectStatementAnchor(m, a, revision, c)
			stop := mode == "stale revision"
			if !stop {
				ledger := c
				if mode == "foreign evidence" {
					ledger.ContestID = "10000000-0000-0000-0000-000000000012"
					want = domain.ErrInternalServer
				}
				rows := operationRows(ledger)
				if mode == "corrupt ledger" {
					rows = sqlmock.NewRows([]string{"binding", "evidence"}).AddRow(`{}`, `{}`)
					want = domain.ErrInternalServer
				}
				m.ExpectQuery(regexp.QuoteMeta(reservationRead)).WithArgs(c.OperationID).WillReturnRows(rows)
				stop = mode == "foreign evidence" || mode == "corrupt ledger" || mode == "foreign membership" || mode == "start drift" || mode == "end drift"
			}
			if !stop {
				track := "dsa"
				var deleted any
				if mode == "non DSA" {
					track = "beyond-leetcode"
				}
				if mode == "deleted" {
					deleted = now
				}
				rows := statementProblemRows(c, track, deleted)
				if mode == "missing problem" {
					rows = sqlmock.NewRows([]string{"id"})
				}
				if mode == "row failure" {
					rows.RowError(0, errors.New("OFFICIAL_PRIVATE_SQL"))
					want = domain.ErrInternalServer
				}
				m.ExpectQuery(regexp.QuoteMeta(contestStatementProblem)).WithArgs(a.ProblemID).WillReturnRows(rows)
				stop = mode == "non DSA" || mode == "deleted" || mode == "missing problem" || mode == "row failure"
				if stop && mode != "row failure" {
					want = domain.ErrProblemNotFound
				}
			}
			if !stop {
				owner := a.ContestID
				if mode == "foreign claim" {
					owner = "10000000-0000-0000-0000-000000000012"
				}
				rows := sqlmock.NewRows([]string{"owner"})
				if mode != "missing claim" {
					rows.AddRow(owner)
				}
				m.ExpectQuery(regexp.QuoteMeta(contestStatementClaim)).WithArgs(a.ProblemID).WillReturnRows(rows)
				stop = mode == "foreign claim" || mode == "missing claim"
			}
			if !stop {
				m.ExpectQuery(regexp.QuoteMeta(`SELECT clock_timestamp()`)).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(now))
				stop = mode == "before start" || mode == "future evaluation"
			}
			if !stop {
				if mode == "tag failure" {
					m.ExpectQuery(regexp.QuoteMeta(contestStatementTags)).WithArgs(a.ProblemID).WillReturnError(errors.New("OFFICIAL_PRIVATE_SQL"))
					stop = true
					want = domain.ErrInternalServer
				} else {
					expectStatementTags(m, a)
				}
			}
			if stop {
				m.ExpectRollback()
			} else if mode == "commit failure" {
				m.ExpectCommit().WillReturnError(errors.New("OFFICIAL_PRIVATE_SQL"))
				want = domain.ErrInternalServer
			} else {
				m.ExpectCommit()
				want = nil
			}
			p, err := repo.GetContestStatement(context.Background(), a)
			if !errors.Is(err, want) {
				t.Fatalf("error %v, want %v", err, want)
			}
			if want != nil {
				if p != nil || strings.Contains(err.Error(), "OFFICIAL_PRIVATE_SQL") {
					t.Fatal("failed read exposed data")
				}
				return
			}
			if p == nil || p.ID != 2 || !p.IsHidden || p.AuthorID != "" || len(p.Tags) != 1 || p.Tags[0].IsActive || len(p.Examples) != 1 || p.Examples[0].Output != "example output" || len(p.Hints) != 1 || len(p.Constraints) != 1 {
				t.Fatalf("projection mismatch: %+v", p)
			}
			body, err := json.Marshal(usecase.MapProblemToResponse(p, false))
			if err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{"author_id", "is_hidden", "OFFICIAL_PRIVATE_SQL", "zip_object_key", "reference_solution"} {
				if strings.Contains(string(body), private) {
					t.Fatalf("private payload field %s", private)
				}
			}
		})
	}
}
func TestContestStatementRejectsMalformedAuthorityWithoutSQL(t *testing.T) {
	for _, mode := range []string{"policy", "access expiry", "zero access expiry", "registration", "user", "contest", "problem", "revision", "evaluation before start", "zero time", "invalid window"} {
		t.Run(mode, func(t *testing.T) {
			repo, _ := reservationMock(t)
			a := statementAccess(reservationCommand())
			switch mode {
			case "policy":
				a.Policy = "registered-until-end"
			case "access expiry":
				a.AccessExpiresAt = &a.EndsAt
			case "zero access expiry":
				a.AccessExpiresAt = new(time.Time)
			case "registration":
				a.RegistrationID = ""
			case "user":
				a.UserID = "browser"
			case "contest":
				a.ContestID = "browser"
			case "problem":
				a.ProblemID = 0
			case "revision":
				a.ScheduleRevision = 0
			case "evaluation before start":
				a.EvaluatedAt = a.StartsAt.Add(-time.Second)
			case "zero time":
				a.EvaluatedAt = time.Time{}
			case "invalid window":
				a.EndsAt = a.StartsAt
			}
			if p, err := repo.GetContestStatement(context.Background(), a); p != nil || !errors.Is(err, domain.ErrPermissionDenied) {
				t.Fatalf("%v %v", p, err)
			}
		})
	}
}
func TestContestStatementCanceledAndUnavailable(t *testing.T) {
	a := statementAccess(reservationCommand())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var repo *ContestReservationRepository
	if p, err := repo.GetContestStatement(ctx, a); p != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("%v %v", p, err)
	}
	if p, err := repo.GetContestStatement(context.Background(), a); p != nil || !errors.Is(err, domain.ErrInternalServer) {
		t.Fatalf("%v %v", p, err)
	}
	repo, m := reservationMock(t)
	m.ExpectBegin().WillReturnError(errors.New("PRIVATE connection"))
	if p, err := repo.GetContestStatement(context.Background(), a); p != nil || err != domain.ErrInternalServer {
		t.Fatalf("%v %v", p, err)
	}
}
