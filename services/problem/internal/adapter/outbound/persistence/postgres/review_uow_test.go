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
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

func reviewUnitFixture(t *testing.T) (*ReviewUnitOfWork, sqlmock.Sqlmock, reviewlifecycle.Command, reviewlifecycle.Outcome) {
	t.Helper()
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	u, err := NewReviewUnitOfWork(db)
	if err != nil {
		t.Fatal(err)
	}
	c := reviewlifecycle.Command{ID: "10000000-0000-4000-8000-000000000001", AuthorID: "20000000-0000-4000-8000-000000000001", ActorID: "20000000-0000-4000-8000-000000000001", ContentID: "30000000-0000-4000-8000-000000000001", RevisionID: "40000000-0000-4000-8000-000000000001", Purpose: "submit", PayloadSHA256: strings.Repeat("a", 64)}
	return u, m, c, reviewlifecycle.Outcome{ID: "50000000-0000-4000-8000-000000000001"}
}
func expectReviewLocks(m sqlmock.Sqlmock, c reviewlifecycle.Command) {
	m.ExpectBegin()
	m.ExpectExec(regexp.QuoteMeta(reviewAuthorInsert)).WithArgs(c.AuthorID).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectQuery(regexp.QuoteMeta(reviewAuthorLock)).WithArgs(c.AuthorID).WillReturnRows(sqlmock.NewRows([]string{"author"}).AddRow(c.AuthorID))
	m.ExpectQuery(regexp.QuoteMeta(reviewContentLock)).WithArgs(c.ContentID).WillReturnRows(sqlmock.NewRows([]string{"author"}).AddRow(c.AuthorID))
}
func reviewCommandRows(c reviewlifecycle.Command, o reviewlifecycle.Outcome) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"author", "actor", "content", "revision", "purpose", "hash", "outcome"}).AddRow(c.AuthorID, c.ActorID, c.ContentID, c.RevisionID, c.Purpose, c.PayloadSHA256, o.ID)
}
func expectReviewMissing(m sqlmock.Sqlmock, c reviewlifecycle.Command) {
	m.ExpectQuery(regexp.QuoteMeta(reviewCommandRead)).WithArgs(c.ID).WillReturnError(sql.ErrNoRows)
}
func expectReviewJournal(m sqlmock.Sqlmock, c reviewlifecycle.Command, o reviewlifecycle.Outcome) {
	m.ExpectExec(regexp.QuoteMeta(reviewCommandInsert)).WithArgs(c.ID, c.AuthorID, c.ActorID, c.ContentID, c.RevisionID, c.Purpose, c.PayloadSHA256, o.ID).WillReturnResult(sqlmock.NewResult(0, 1))
}

func TestReviewUnitOfWorkCommitAndReplay(t *testing.T) {
	u, m, c, o := reviewUnitFixture(t)
	expectReviewLocks(m, c)
	expectReviewMissing(m, c)
	expectReviewJournal(m, c, o)
	m.ExpectCommit()
	called := 0
	work := func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
		called++
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > reviewUnitBudget {
			t.Fatal("unbounded transaction context")
		}
		if tx == nil {
			t.Fatal("missing owning transaction")
		}
		return o, nil
	}
	if got, err := u.Execute(context.Background(), c, work); err != nil || got != o {
		t.Fatalf("commit: %v", err)
	}
	expectReviewLocks(m, c)
	m.ExpectQuery(regexp.QuoteMeta(reviewCommandRead)).WithArgs(c.ID).WillReturnRows(reviewCommandRows(c, o))
	m.ExpectRollback()
	if got, err := u.Execute(context.Background(), c, work); err != nil || got != o || called != 1 {
		t.Fatalf("replay reran work: %v", err)
	}
}

func TestReviewUnitOfWorkRejectsChangedCommandAndPrivateError(t *testing.T) {
	for _, test := range []string{"changed-payload", "changed-actor", "private-error", "invalid-outcome"} {
		t.Run(test, func(t *testing.T) {
			u, m, c, o := reviewUnitFixture(t)
			expectReviewLocks(m, c)
			if strings.HasPrefix(test, "changed") {
				stored := c
				if test == "changed-payload" {
					stored.PayloadSHA256 = strings.Repeat("b", 64)
				} else {
					stored.ActorID = o.ID
				}
				m.ExpectQuery(regexp.QuoteMeta(reviewCommandRead)).WithArgs(c.ID).WillReturnRows(reviewCommandRows(stored, o))
			} else {
				expectReviewMissing(m, c)
			}
			m.ExpectRollback()
			called := false
			_, err := u.Execute(context.Background(), c, func(context.Context, outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
				called = true
				if test == "private-error" {
					return o, errors.New("private database/decision text")
				}
				return reviewlifecycle.Outcome{}, nil
			})
			want := reviewlifecycle.ErrConflict
			if test == "private-error" {
				want = reviewlifecycle.ErrUnavailable
			}
			if test == "invalid-outcome" {
				want = reviewlifecycle.ErrInvalid
			}
			if err != want {
				t.Fatalf("unexpected sanitized error: %v", err)
			}
			if strings.HasPrefix(test, "changed") && called {
				t.Fatal("changed binding invoked mutation")
			}
		})
	}
}

func TestReviewUnitOfWorkUncertainCommitPrimaryRecovery(t *testing.T) {
	u, m, c, o := reviewUnitFixture(t)
	expectReviewLocks(m, c)
	expectReviewMissing(m, c)
	expectReviewJournal(m, c, o)
	m.ExpectCommit().WillReturnError(errors.New("private commit transport result"))
	if got, err := u.Execute(context.Background(), c, func(context.Context, outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) { return o, nil }); err != reviewlifecycle.ErrCommitUncertain || got.ID != "" {
		t.Fatalf("uncertain commit: %v", err)
	}
	m.ExpectQuery(regexp.QuoteMeta(reviewCommandRead)).WithArgs(c.ID).WillReturnRows(reviewCommandRows(c, o))
	if got, err := u.Recover(context.Background(), c); err != nil || got != o {
		t.Fatalf("primary recovery: %v", err)
	}
	m.ExpectQuery(regexp.QuoteMeta(reviewCommandRead)).WithArgs(c.ID).WillReturnError(sql.ErrNoRows)
	if got, err := u.Recover(context.Background(), c); err != reviewlifecycle.ErrUnavailable || got.ID != "" {
		t.Fatalf("missing recovery fabricated result: %v", err)
	}
}

func TestReviewUnitOfWorkReservationLimitAndPoisonedTransaction(t *testing.T) {
	for _, test := range []string{"new-slot", "fourth-slot", "changed-inputs", "existing-slot", "foreign-slot"} {
		t.Run(test, func(t *testing.T) {
			u, m, c, o := reviewUnitFixture(t)
			expectReviewLocks(m, c)
			expectReviewMissing(m, c)
			b := reviewlifecycle.FrozenBinding{ReviewID: o.ID, ContentID: c.ContentID, RevisionID: c.RevisionID, Kind: reviewlifecycle.Quiz, ValidatorRevision: reviewlifecycle.QuizValidatorRevision}
			validator := b.ValidatorRevision
			if test == "changed-inputs" {
				validator = "unknown"
			}
			m.ExpectQuery(regexp.QuoteMeta(reviewReserveRead)).WithArgs(b.ReviewID, b.ContentID, b.RevisionID, c.AuthorID).WillReturnRows(sqlmock.NewRows([]string{"kind", "dataset", "solution", "validator", "state"}).AddRow("quiz", nil, nil, validator, "precheck"))
			if test != "changed-inputs" {
				q := m.ExpectQuery(regexp.QuoteMeta(reviewReserveExisting)).WithArgs(b.ReviewID)
				if test == "existing-slot" {
					q.WillReturnRows(sqlmock.NewRows([]string{"author"}).AddRow(c.AuthorID))
				} else if test == "foreign-slot" {
					q.WillReturnRows(sqlmock.NewRows([]string{"author"}).AddRow(o.ID))
				} else {
					q.WillReturnError(sql.ErrNoRows)
					n := int64(1)
					if test == "fourth-slot" {
						n = 0
					}
					m.ExpectExec(regexp.QuoteMeta(reviewReserveInsert)).WithArgs(b.ReviewID, c.AuthorID).WillReturnResult(sqlmock.NewResult(0, n))
				}
			}
			if test == "new-slot" || test == "existing-slot" {
				expectReviewJournal(m, c, o)
				m.ExpectCommit()
			} else {
				m.ExpectRollback()
			}
			_, err := u.Execute(context.Background(), c, func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
				_ = tx.Reserve(ctx, b)
				return o, nil
			}) // Ignored errors MUST still abort the UoW.
			var want error
			if test == "fourth-slot" {
				want = reviewlifecycle.ErrLimit
			}
			if test == "changed-inputs" || test == "foreign-slot" {
				want = reviewlifecycle.ErrConflict
			}
			if err != want {
				t.Fatalf("reservation result: %v", err)
			}
		})
	}
}

func TestReviewUnitOfWorkCanceledAndInvalidInput(t *testing.T) {
	u, _, c, _ := reviewUnitFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	work := func(context.Context, outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
		t.Fatal("unexpected mutation")
		return reviewlifecycle.Outcome{}, nil
	}
	if _, err := u.Execute(ctx, c, work); err != context.Canceled {
		t.Fatal(err)
	}
	if _, err := u.Execute(context.Background(), reviewlifecycle.Command{}, work); err != reviewlifecycle.ErrInvalid {
		t.Fatal(err)
	}
	if _, err := NewReviewUnitOfWork(nil); err != reviewlifecycle.ErrInvalid {
		t.Fatal(err)
	}
}

func TestReviewUnitOfWorkClaimHasOneWinnerAndRetainsReservation(t *testing.T) {
	for _, affected := range []int64{0, 1} {
		t.Run(string(rune('0'+affected)), func(t *testing.T) {
			u, m, c, o := reviewUnitFixture(t)
			c.Purpose = "claim"
			expectReviewLocks(m, c)
			expectReviewMissing(m, c)
			b := reviewlifecycle.FrozenBinding{ReviewID: o.ID, ContentID: c.ContentID, RevisionID: c.RevisionID, Kind: reviewlifecycle.Quiz, ValidatorRevision: reviewlifecycle.QuizValidatorRevision}
			m.ExpectExec(regexp.QuoteMeta(reviewClaimSQL)).WithArgs(b.ReviewID, b.ContentID, b.RevisionID, c.ActorID, "quiz", nil, nil, b.ValidatorRevision, c.AuthorID).WillReturnResult(sqlmock.NewResult(0, affected))
			if affected == 1 {
				expectReviewJournal(m, c, o)
				m.ExpectCommit()
			} else {
				m.ExpectRollback()
			}
			_, err := u.Execute(context.Background(), c, func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
				_ = tx.Claim(ctx, b)
				return o, nil
			})
			if affected == 1 && err != nil {
				t.Fatal(err)
			}
			if affected == 0 && err != reviewlifecycle.ErrConflict {
				t.Fatalf("losing claim committed: %v", err)
			}
			// No reservation DELETE is expected: claimed-undecided stays waiting.
		})
	}
}

func TestReviewUnitOfWorkIgnoredPublicationFailureRollsBack(t *testing.T) {
	u, m, c, o := reviewUnitFixture(t)
	expectReviewLocks(m, c)
	expectReviewMissing(m, c)
	m.ExpectRollback()
	_, err := u.Execute(context.Background(), c, func(ctx context.Context, _ outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
		tx, e := owningReviewSQLTx(ctx)
		if e != nil || tx == nil {
			t.Fatal("lost owning tx")
		}
		failReviewSQLTx(ctx, errors.New("private publication transport cause"))
		if tx, e := owningReviewSQLTx(ctx); e != reviewlifecycle.ErrUnavailable || tx != nil {
			t.Fatal("poisoned tx remained usable")
		}
		return o, nil
	})
	if err != reviewlifecycle.ErrUnavailable {
		t.Fatalf("ignored publication failure committed: %v", err)
	}
}

func TestReviewDecisionRequiresClaimAndAtomicPublication(t *testing.T) {
	for _, mode := range []string{"missing-publication", "complete", "lost-claim", "coding-approval-unavailable"} {
		t.Run(mode, func(t *testing.T) {
			u, m, c, o := reviewUnitFixture(t)
			c.Purpose = "decide"
			expectReviewLocks(m, c)
			expectReviewMissing(m, c)
			comment := "private feedback"
			d := reviewlifecycle.Decision{ID: "60000000-0000-4000-8000-000000000001", Type: "changes_requested", Comment: &comment}
			b := reviewlifecycle.FrozenBinding{ReviewID: o.ID, ContentID: c.ContentID, RevisionID: c.RevisionID, Kind: reviewlifecycle.Quiz, ValidatorRevision: reviewlifecycle.QuizValidatorRevision}
			at := time.Date(2026, 12, 10, 0, 0, 0, 123000, time.UTC)
			if mode == "coding-approval-unavailable" {
				d.Type = "approved"
				b.Kind, b.ValidatorRevision = reviewlifecycle.Problem, ""
				b.DatasetID, b.ReferenceSolutionRevisionID = c.ContentID, c.RevisionID
			} else {
				q := m.ExpectQuery(regexp.QuoteMeta(reviewDecisionInsertSQL)).WithArgs(d.ID, b.ReviewID, b.ContentID, b.RevisionID, c.ActorID, d.Type, nil, nil, comment, c.AuthorID, "quiz", nil, nil, b.ValidatorRevision)
				if mode == "lost-claim" {
					q.WillReturnError(sql.ErrNoRows)
				} else {
					q.WillReturnRows(sqlmock.NewRows([]string{"decided_at"}).AddRow(at))
					m.ExpectExec(regexp.QuoteMeta(reviewDecisionStateSQL)).WithArgs(b.ReviewID, c.ActorID).WillReturnResult(sqlmock.NewResult(0, 1))
					m.ExpectExec(regexp.QuoteMeta(reviewReservationReleaseSQL)).WithArgs(b.ReviewID, c.AuthorID).WillReturnResult(sqlmock.NewResult(0, 1))
					m.ExpectExec(regexp.QuoteMeta(reviewChangesDraftSQL)).WithArgs(b.ContentID, b.RevisionID, b.ReviewID).WillReturnResult(sqlmock.NewResult(0, 1))
					m.ExpectQuery(regexp.QuoteMeta(reviewDecisionPublicationSQL)).WithArgs(b.ReviewID, d.ID).WillReturnRows(sqlmock.NewRows([]string{"complete", "durable_category", "event_category"}).AddRow(mode == "complete", nil, nil))
				}
			}
			if mode == "complete" {
				expectReviewJournal(m, c, reviewlifecycle.Outcome{ID: d.ID})
				m.ExpectCommit()
			} else {
				m.ExpectRollback()
			}
			_, err := u.Execute(context.Background(), c, func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
				receipt, e := tx.Decide(ctx, b, d)
				if e == nil && (receipt.ID != d.ID || !receipt.DecidedAt.Equal(at)) {
					t.Fatal("event lost authoritative decision time")
				}
				return reviewlifecycle.Outcome{ID: d.ID}, e
			})
			var want error
			switch mode {
			case "missing-publication", "coding-approval-unavailable":
				want = reviewlifecycle.ErrUnavailable
			case "lost-claim":
				want = reviewlifecycle.ErrConflict
			}
			if err != want {
				t.Fatalf("decision boundary: %v", err)
			}
		})
	}
}

func TestReviewDecisionCategoryWitnessMismatchRollsBack(t *testing.T) {
	for _, test := range []struct {
		name             string
		durable, emitted any
		commit           bool
	}{
		{"matching-rejection", "quality", "quality", true},
		{"changed-rejection", "quality", "policy", false},
		{"category-free", nil, nil, true},
		{"spurious-category", nil, "policy", false},
		{"absent-rejection", "quality", nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			u, m, c, o := reviewUnitFixture(t)
			c.Purpose = "decide"
			expectReviewLocks(m, c)
			expectReviewMissing(m, c)
			// Exercise the commit validator with actual independent nullable witnesses,
			// even if the storage validity flag is true. Private decision text is absent.
			m.ExpectQuery(regexp.QuoteMeta(reviewDecisionPublicationSQL)).WithArgs(c.ContentID, o.ID).WillReturnRows(sqlmock.NewRows([]string{"valid", "durable", "emitted"}).AddRow(true, test.durable, test.emitted))
			if test.commit {
				expectReviewJournal(m, c, o)
				m.ExpectCommit()
			} else {
				m.ExpectRollback()
			}
			_, err := u.Execute(context.Background(), c, func(_ context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
				unit := tx.(*reviewTransaction)
				unit.reviewID = c.ContentID
				unit.decisionID = o.ID
				return o, nil
			})
			if test.commit && err != nil {
				t.Fatal(err)
			}
			if !test.commit && err != reviewlifecycle.ErrUnavailable {
				t.Fatalf("contradictory category committed: %v", err)
			}
		})
	}
}

func TestQuizApprovalRequiresExactStructuralWitness(t *testing.T) {
	for _, mode := range []string{"missing", "wrong-revision", "duplicate-options", "failed-pointer-update"} {
		t.Run(mode, func(t *testing.T) {
			u, m, c, o := reviewUnitFixture(t)
			c.Purpose = "decide"
			c.ActorID = "70000000-0000-4000-8000-000000000001"
			expectReviewLocks(m, c)
			expectReviewMissing(m, c)
			b := reviewlifecycle.FrozenBinding{ReviewID: o.ID, ContentID: c.ContentID, RevisionID: c.RevisionID, Kind: reviewlifecycle.Quiz, ValidatorRevision: reviewlifecycle.QuizValidatorRevision}
			d := reviewlifecycle.Decision{ID: "60000000-0000-4000-8000-000000000001", Type: "approved"}
			q := m.ExpectQuery(regexp.QuoteMeta(reviewQuizApprovalSQL)).WithArgs(b.ContentID, c.AuthorID, b.ReviewID, c.ActorID, b.RevisionID, b.ValidatorRevision)
			want := reviewlifecycle.ErrConflict
			if mode == "missing" {
				q.WillReturnError(sql.ErrNoRows)
			} else {
				id, options := b.RevisionID, `["one","two","three","four"]`
				if mode == "wrong-revision" {
					id = d.ID
				}
				if mode == "duplicate-options" {
					options = `["one","one","three","four"]`
					want = reviewlifecycle.ErrUnavailable
				}
				q.WillReturnRows(sqlmock.NewRows([]string{"track", "id", "content", "number", "validator", "question", "options", "correct", "explanation"}).AddRow("dsa", id, b.ContentID, 1, b.ValidatorRevision, "Question", []byte(options), 1, "Explanation"))
			}
			if mode == "failed-pointer-update" {
				m.ExpectQuery(regexp.QuoteMeta(reviewDecisionInsertSQL)).WillReturnRows(sqlmock.NewRows([]string{"at"}).AddRow(time.Now()))
				m.ExpectExec(regexp.QuoteMeta(reviewDecisionStateSQL)).WillReturnResult(sqlmock.NewResult(0, 1))
				m.ExpectExec(regexp.QuoteMeta(reviewReservationReleaseSQL)).WillReturnResult(sqlmock.NewResult(0, 1))
				m.ExpectExec(regexp.QuoteMeta(reviewPublishQuizSQL)).WithArgs(b.ContentID, b.RevisionID, b.ReviewID).WillReturnResult(sqlmock.NewResult(0, 0))
			}
			m.ExpectRollback()
			_, err := u.Execute(context.Background(), c, func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
				_, _ = tx.Decide(ctx, b, d) // A swallowed approval failure must still poison this transaction.
				return reviewlifecycle.Outcome{ID: d.ID}, nil
			})
			if err != want {
				t.Fatalf("got %v, want %v", err, want)
			}
		})
	}
}
