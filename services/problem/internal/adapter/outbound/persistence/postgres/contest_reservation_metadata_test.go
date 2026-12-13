package postgres

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

func metadataAdmission(c reservation.Command) reservation.Admission {
	return reservation.Admission{OperationID: "10000000-0000-0000-0000-000000000003", ContestID: c.ContestID, UserID: "10000000-0000-0000-0000-000000000004", RegistrationID: "10000000-0000-0000-0000-000000000006", SubmissionID: 42, ProblemID: 2, ScheduleRevision: 1, AdmittedAt: c.StartsAt}
}
func TestContestReservationMetadataBoundAdmission(t *testing.T) {
	for _, mode := range []string{"hidden at start", "after closure recovery", "revision drift", "unselected", "before start", "exact end", "deleted", "premium", "foreign owner", "future admission", "invalid limits", "commit failure"} {
		t.Run(mode, func(t *testing.T) {
			repo, m := reservationMock(t)
			c := reservationCommand()
			a := metadataAdmission(c)
			switch mode {
			case "revision drift":
				a.ScheduleRevision = 2
			case "unselected":
				a.ProblemID = 9
			case "before start":
				a.AdmittedAt = c.StartsAt.Add(-time.Nanosecond)
			case "exact end":
				a.AdmittedAt = c.EndsAt
			}
			m.ExpectBegin()
			m.ExpectQuery(regexp.QuoteMeta(reservationMetadataAnchor)).WithArgs(c.ContestID).WillReturnRows(sqlmock.NewRows([]string{"revision", "operation"}).AddRow(1, c.OperationID))
			early := mode == "revision drift" || mode == "unselected" || mode == "before start" || mode == "exact end"
			if mode != "revision drift" {
				m.ExpectQuery(regexp.QuoteMeta(reservationRead)).WithArgs(c.OperationID).WillReturnRows(operationRows(c))
			}
			if !early {
				var deleted any
				track := "dsa"
				limit := 1.0
				if mode == "deleted" {
					deleted = time.Now()
				}
				if mode == "premium" {
					track = "beyond-leetcode"
				}
				if mode == "invalid limits" {
					limit = 0
				}
				m.ExpectQuery(regexp.QuoteMeta(reservationMetadataProblem)).WithArgs(a.ProblemID).WillReturnRows(sqlmock.NewRows([]string{"id", "title", "slug", "track", "time_limit", "memory_limit", "deleted_at"}).AddRow(a.ProblemID, "Hidden title", "hidden-title", track, limit, 128, deleted))
				if mode != "deleted" && mode != "premium" {
					owner := c.ContestID
					if mode == "foreign owner" {
						owner = "10000000-0000-0000-0000-000000000005"
					}
					m.ExpectQuery("SELECT contest_id::text FROM problem_contest_reservation_claims").WithArgs(a.ProblemID).WillReturnRows(sqlmock.NewRows([]string{"contest_id"}).AddRow(owner))
					if mode != "foreign owner" {
						now := c.StartsAt
						if mode == "after closure recovery" {
							now = c.EndsAt.Add(time.Hour)
						}
						if mode == "future admission" {
							now = c.StartsAt.Add(-time.Nanosecond)
						}
						m.ExpectQuery(regexp.QuoteMeta(`SELECT clock_timestamp()`)).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(now))
					}
				}
			}
			success := mode == "hidden at start" || mode == "after closure recovery"
			if success {
				m.ExpectCommit()
			} else if mode == "commit failure" {
				m.ExpectCommit().WillReturnError(errors.New("lost reply"))
			} else {
				m.ExpectRollback()
			}
			got, err := repo.GetSubmissionMetadata(context.Background(), a)
			if success {
				if err != nil || got.ID != a.ProblemID || got.TimeLimit != 1 || got.MemoryLimit != 128 || got.Title != "Hidden title" {
					t.Fatalf("%+v %v", got, err)
				}
			} else if err == nil || got.ID != 0 {
				t.Fatalf("unauthorized metadata: %+v %v", got, err)
			}
			if (mode == "premium" || mode == "deleted") && !errors.Is(err, domain.ErrProblemNotFound) {
				t.Fatalf("%v", err)
			}
		})
	}
}
