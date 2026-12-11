package postgres

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/database"
	"go-judge-system/pkg/schema"
	observation "go-judge-system/services/submission/internal/application/usecase/revieweligibility"
	"go-judge-system/services/submission/internal/domain/entity"
)

// Reuses the existing data-empty, marked, restricted Submission fixture. The
// owning Goose migration is applied by the parent, never runtime/test startup.
func TestReviewSolveObservationPostgres(t *testing.T) {
	portText := os.Getenv("ASTRACODE_REVIEW_SOLVE_TEST_PGPORT")
	if portText == "" {
		t.Skip("requires existing disposable PostgreSQL15.6 Submission fixture")
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port < 1024 {
		t.Fatal("explicit unprivileged fixture port required")
	}
	t.Setenv("PGSERVICE", "")
	db, err := database.ConnectDatabase(config.DatabaseConfig{Host: "127.0.0.1", Port: int(port), User: "detail_fixture", Password: "detail_fixture", DBName: "submission_detail_test", SSLMode: "disable", MaxOpenConns: 4, MaxIdleConns: 4})
	if err != nil {
		t.Fatal("fixture connection unavailable")
	}
	primary, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = primary.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := schema.VerifyFixture(ctx, primary, "submission"); err != nil {
		t.Fatal(err)
	}
	req := solveRequest()
	reader := observation.New(NewReviewSolveObserver(primary))
	read := func(want int64) {
		t.Helper()
		got, err := reader.Execute(ctx, req)
		if err != nil || got.Request != req || got.DistinctAccepted != want || got.ObservedAt.IsZero() {
			t.Fatalf("wrong owning current distinct count: %v", err)
		}
	}
	read(0)
	repository := NewSubmissionRepository(db)
	seed := func(problem int64, author string, status entity.Status) *entity.Submission {
		t.Helper()
		s := entity.NewSubmission(problem, "Synthetic solve fixture", author, "synthetic-fixture", entity.LanguageGo, "package main", uuid.NewString())
		s.Status = status
		if err := repository.Create(ctx, s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := seed(1, req.AuthorID, entity.StatusAccepted)
	for id := int64(2); id <= 5; id++ {
		seed(id, req.AuthorID, entity.StatusAccepted)
	}
	duplicate := seed(1, req.AuthorID, entity.StatusAccepted)
	seed(6, req.AuthorID, entity.StatusWrongAnswer)
	seed(99, uuid.NewString(), entity.StatusAccepted)
	read(5) // Duplicate Accepted submissions count once; other actors/statuses do not.
	first.ResetForRejudge()
	first.CurrentAttemptID = uuid.NewString()
	if err := repository.Update(ctx, first); err != nil {
		t.Fatal(err)
	}
	read(5) // Another current Accepted for the same Problem still exists.
	attempts := NewSubmissionAttemptRepository(db)
	old := entity.NewSubmissionAttempt(duplicate.ID, duplicate.CurrentAttemptID, entity.AttemptTriggerSubmission, req.AuthorID)
	old.Status = entity.StatusAccepted
	if err := attempts.Create(ctx, old); err != nil {
		t.Fatal(err)
	}
	if err := NewTransactionManager(db).ExecuteInTx(ctx, func(txCtx context.Context) error {
		s, err := repository.GetByIDForUpdate(txCtx, duplicate.ID)
		if err != nil {
			return err
		}
		s.ResetForRejudge()
		s.CurrentAttemptID = uuid.NewString()
		if err := repository.Update(txCtx, s); err != nil {
			return err
		}
		read(5) // An uncommitted rejudge never leaks into another statement snapshot.
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	read(4) // Historical Accepted attempt is not current-state solve authority.
	// Corrupt positive-ID invariants are unavailable, never a fabricated fifth solve.
	seed(0, req.AuthorID, entity.StatusAccepted)
	if got, err := reader.Execute(ctx, req); err != observation.ErrUnavailable || got != (observation.Observation{}) {
		t.Fatal("invalid resource identity became eligibility evidence")
	}
}
