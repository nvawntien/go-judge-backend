package postgres

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/database"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"gorm.io/gorm"
)

// Reuses the existing marked Submission fixture. The operator installs owning
// migrations externally. These witnesses establish aggregate MVCC behavior,
// not Auth eligibility, a complete submission/rejudge pipeline or deployment.
func TestProfileStatsPostgresSnapshot(t *testing.T) {
	portText := os.Getenv("ASTRACODE_DETAIL_TEST_PGPORT")
	if portText == "" {
		t.Skip("requires existing authorized disposable Submission fixture")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1024 || port > 65535 {
		t.Fatal("explicit unprivileged local fixture port required")
	}
	t.Setenv("PGSERVICE", "")
	db, err := database.ConnectDatabase(config.DatabaseConfig{
		Host: "127.0.0.1", Port: port, User: "detail_fixture", Password: "detail_fixture",
		DBName: "submission_detail_test", SSLMode: "disable", MaxOpenConns: 4, MaxIdleConns: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := schema.VerifyFixture(ctx, sqlDB, "submission"); err != nil {
		t.Fatal(err)
	}

	// The callback is a deterministic barrier after the real summary SELECT has
	// started its snapshot and before the remaining aggregate SELECTs. The writer
	// uses a different pool connection and commits before the reader continues.
	var betweenReads func() error
	const callback = "profile_stats_fixture:between_aggregate_reads"
	if err := db.Callback().Row().After("gorm:row").Register(callback, func(query *gorm.DB) {
		if betweenReads != nil && strings.Contains(query.Statement.SQL.String(), "AS total_submissions") {
			write := betweenReads
			betweenReads = nil
			query.AddError(write())
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Callback().Row().Remove(callback) })
	repo := NewProfileStatsRepository(db)
	since := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	seed := func(actor string, problem int64, status, language string, created time.Time) SubmissionDAO {
		t.Helper()
		row := SubmissionDAO{ProblemID: problem, ProblemName: "Synthetic statistics fixture", UserID: actor,
			Username: "synthetic", Language: language, SourceCode: "synthetic", CurrentAttemptID: uuid.NewString(),
			Status: status, CreatedAt: created, UpdatedAt: created}
		if err := db.WithContext(ctx).Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	read := func(actor string) outbound.UserProfileStats {
		t.Helper()
		stats, err := repo.GetUserProfileStats(ctx, actor, since)
		if err != nil {
			t.Fatal(err)
		}
		return stats
	}

	t.Run("concurrent rejudge retains one current status observation", func(t *testing.T) {
		actor := uuid.NewString()
		row := seed(actor, 501, "ACCEPTED", "GO", since)
		before := read(actor)
		fired := false
		betweenReads = func() error {
			fired = true
			// Synthetic current-attempt replacement through one owning write. No
			// old attempt/result join can reinterpret the statistics authority.
			return db.WithContext(ctx).Transaction(func(writer *gorm.DB) error {
				return writer.Model(&SubmissionDAO{}).Where("id = ? AND user_id = ?", row.ID, actor).
					Updates(map[string]any{"status": "PENDING", "current_attempt_id": uuid.NewString(), "updated_at": since.Add(time.Hour)}).Error
			})
		}
		if got := read(actor); !fired || !reflect.DeepEqual(got, before) {
			t.Fatalf("mixed rejudge observation: fired=%v got=%+v before=%+v", fired, got, before)
		}
		after := read(actor)
		if after.TotalSubmissions != 1 || after.AttemptedProblems != 1 || after.AcceptedSubmissions != 0 || after.SolvedProblems != 0 || len(after.Verdicts) != 0 {
			t.Fatalf("subsequent read did not observe rejudge: %+v", after)
		}
	})

	t.Run("concurrent insert retains totals languages and UTC activity", func(t *testing.T) {
		actor := uuid.NewString()
		seed(actor, 502, "ACCEPTED", "GO", since)
		before := read(actor)
		fired := false
		betweenReads = func() error {
			fired = true
			row := SubmissionDAO{ProblemID: 503, ProblemName: "Synthetic inserted fixture", UserID: actor,
				Username: "synthetic", Language: "CPP", SourceCode: "synthetic", CurrentAttemptID: uuid.NewString(),
				Status: "WRONG_ANSWER", CreatedAt: since.Add(24 * time.Hour), UpdatedAt: since.Add(24 * time.Hour)}
			return db.WithContext(ctx).Create(&row).Error
		}
		if got := read(actor); !fired || !reflect.DeepEqual(got, before) {
			t.Fatalf("mixed insert observation: fired=%v got=%+v before=%+v", fired, got, before)
		}
		after := read(actor)
		if after.TotalSubmissions != 2 || after.AttemptedProblems != 2 || after.AcceptedSubmissions != 1 || len(after.Languages) != 2 || len(after.Activity) != 2 {
			t.Fatalf("subsequent read missed committed insert: %+v", after)
		}
	})

	t.Run("empty distinct current status and UTC boundary semantics", func(t *testing.T) {
		empty := read(uuid.NewString())
		if empty.TotalSubmissions != 0 || empty.SolvedProblems != 0 || len(empty.Verdicts) != 0 || len(empty.Languages) != 0 || len(empty.Activity) != 0 {
			t.Fatalf("empty statistics changed: %+v", empty)
		}
		actor := uuid.NewString()
		seed(actor, 504, "ACCEPTED", "GO", since)
		seed(actor, 504, "WRONG_ANSWER", "CPP", since.Add(-time.Microsecond))
		seed(actor, 505, "JUDGING", "GO", since.Add(time.Hour))
		seed(uuid.NewString(), 506, "ACCEPTED", "GO", since)
		want := outbound.UserProfileStats{TotalSubmissions: 3, AttemptedProblems: 2, AcceptedSubmissions: 1, SolvedProblems: 1,
			Verdicts:  []outbound.ProfileStatsVerdict{{Verdict: "ACCEPTED", Count: 1}, {Verdict: "WRONG_ANSWER", Count: 1}},
			Languages: []outbound.ProfileStatsLanguage{{Language: "GO", Count: 2}, {Language: "CPP", Count: 1}},
			Activity:  []outbound.ProfileStatsActivity{{Date: "2026-01-02", Count: 2}}}
		if got := read(actor); !reflect.DeepEqual(got, want) {
			t.Fatalf("aggregate semantics drifted: got=%+v want=%+v", got, want)
		}
	})

	t.Run("cancellation after first real aggregate returns no partial counts", func(t *testing.T) {
		actor := uuid.NewString()
		seed(actor, 507, "ACCEPTED", "GO", since)
		readCtx, stop := context.WithCancel(ctx)
		defer stop()
		betweenReads = func() error { stop(); return nil }
		stats, err := repo.GetUserProfileStats(readCtx, actor, since)
		if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(stats, outbound.UserProfileStats{}) {
			t.Fatalf("canceled read returned counts: stats=%+v err=%v", stats, err)
		}
	})
}
