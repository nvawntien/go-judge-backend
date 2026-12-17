package postgres

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

func TestReviewSupersedeAtomicityAndReplay(t *testing.T) {
	for _, kind := range []reviewlifecycle.Kind{reviewlifecycle.Problem, reviewlifecycle.Quiz} {
		t.Run(string(kind), func(t *testing.T) {
			u, m, c, o := reviewUnitFixture(t)
			c.Purpose = "supersede"
			b := reviewlifecycle.FrozenBinding{ReviewID: o.ID, ContentID: c.ContentID, RevisionID: c.RevisionID, Kind: kind}
			var dataset, solution, validator any
			if kind == reviewlifecycle.Problem {
				b.DatasetID, b.ReferenceSolutionRevisionID = c.ID, c.ActorID
				dataset, solution = b.DatasetID, b.ReferenceSolutionRevisionID
			} else {
				b.ValidatorRevision = reviewlifecycle.QuizValidatorRevision
				validator = b.ValidatorRevision
			}
			expectReviewLocks(m, c)
			expectReviewMissing(m, c)
			m.ExpectExec(regexp.QuoteMeta(reviewSupersedeSQL)).WithArgs(b.ReviewID, b.ContentID, b.RevisionID, c.AuthorID, string(kind), dataset, solution, validator).WillReturnResult(sqlmock.NewResult(0, 1))
			m.ExpectExec(regexp.QuoteMeta(reviewReservationReleaseSQL)).WithArgs(b.ReviewID, c.AuthorID).WillReturnResult(sqlmock.NewResult(0, 1))
			expectReviewJournal(m, c, o)
			m.ExpectCommit()
			called := 0
			work := func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
				called++
				return o, tx.Supersede(ctx, b)
			}
			if got, err := u.Execute(context.Background(), c, work); err != nil || got != o {
				t.Fatalf("supersede: %v", err)
			}
			expectReviewLocks(m, c)
			m.ExpectQuery(regexp.QuoteMeta(reviewCommandRead)).WithArgs(c.ID).WillReturnRows(reviewCommandRows(c, o))
			m.ExpectRollback()
			if got, err := u.Execute(context.Background(), c, work); err != nil || got != o || called != 1 {
				t.Fatalf("replay changed the retired cycle: %v", err)
			}
		})
	}
}

func TestReviewSupersedeRollbackEvenWhenIgnored(t *testing.T) {
	for _, scenario := range []string{"stale-cycle", "state-error", "missing-reservation", "release-error", "row-count-error", "wrong-purpose", "wrong-revision", "wrong-outcome", "canceled", "earlier-failure"} {
		t.Run(scenario, func(t *testing.T) {
			u, m, c, o := reviewUnitFixture(t)
			c.Purpose = "supersede"
			if scenario == "wrong-purpose" {
				c.Purpose = "delete"
			}
			b := reviewlifecycle.FrozenBinding{ReviewID: o.ID, ContentID: c.ContentID, RevisionID: c.RevisionID, Kind: reviewlifecycle.Quiz, ValidatorRevision: reviewlifecycle.QuizValidatorRevision}
			if scenario == "wrong-revision" {
				b.RevisionID = c.ID
			}
			expectReviewLocks(m, c)
			expectReviewMissing(m, c)
			if scenario != "wrong-purpose" && scenario != "wrong-revision" && scenario != "canceled" && scenario != "earlier-failure" {
				state := m.ExpectExec(regexp.QuoteMeta(reviewSupersedeSQL)).WithArgs(b.ReviewID, b.ContentID, b.RevisionID, c.AuthorID, "quiz", nil, nil, b.ValidatorRevision)
				switch scenario {
				case "stale-cycle":
					state.WillReturnResult(sqlmock.NewResult(0, 0))
				case "state-error":
					state.WillReturnError(errors.New("private storage detail"))
				case "row-count-error":
					state.WillReturnResult(sqlmock.NewErrorResult(errors.New("private row count detail")))
				default:
					state.WillReturnResult(sqlmock.NewResult(0, 1))
					release := m.ExpectExec(regexp.QuoteMeta(reviewReservationReleaseSQL)).WithArgs(b.ReviewID, c.AuthorID)
					if scenario == "release-error" {
						release.WillReturnError(errors.New("private release detail"))
					} else if scenario == "missing-reservation" {
						release.WillReturnResult(sqlmock.NewResult(0, 0))
					} else {
						release.WillReturnResult(sqlmock.NewResult(0, 1))
					}
				}
			}
			m.ExpectRollback()
			_, err := u.Execute(context.Background(), c, func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
				if scenario == "canceled" {
					child, cancel := context.WithCancel(ctx)
					cancel()
					_ = tx.Supersede(child, b)
				} else if scenario == "earlier-failure" {
					_ = tx.Claim(ctx, b) // Wrong purpose poisons the owning transaction.
					_ = tx.Supersede(ctx, b)
				} else {
					_ = tx.Supersede(ctx, b)
				}
				if scenario == "wrong-outcome" {
					o.ID = c.ID
				}
				return o, nil
			})
			want := reviewlifecycle.ErrConflict
			switch scenario {
			case "state-error", "release-error", "row-count-error":
				want = reviewlifecycle.ErrUnavailable
			case "wrong-purpose", "wrong-revision", "wrong-outcome", "earlier-failure":
				want = reviewlifecycle.ErrInvalid
			case "canceled":
				want = context.Canceled
			}
			if err != want {
				t.Fatalf("supersede error = %v, want %v", err, want)
			}
		})
	}
}
