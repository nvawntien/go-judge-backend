package container

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/adapter/outbound/stream"
	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/application/usecase/user"
	"go-judge-system/services/submission/internal/domain"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Run in an isolated PostgreSQL container. Only a transaction-local table is used.
func TestPracticeStreamCompositionPostgres(t *testing.T) {
	if os.Getenv("ASTRA_TEST_PRACTICE_STREAM") != "1" {
		t.Skip("requires isolated PostgreSQL Unix socket")
	}
	db, err := gorm.Open(postgres.Open("host=/var/run/postgresql user=postgres dbname=postgres sslmode=disable"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	for _, sql := range []string{
		"CREATE TEMP TABLE submissions(id bigint primary key, user_id text, current_attempt_id text, status text, updated_at timestamptz) ON COMMIT DROP",
		"INSERT INTO pg_temp.submissions VALUES (1,'learner','attempt','JUDGING',now())",
	} {
		if err := tx.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	t.Setenv("LEARNING_PRACTICE_TLS_DIR", "")
	old, err := ProvideSubmissionStreamSnapshotRepository(tx).GetStreamSnapshot(ctx, 1)
	if err != nil || old.PracticeTrack != nil {
		t.Fatalf("legacy schema: %v", err)
	}
	if err := tx.Exec("ALTER TABLE pg_temp.submissions ADD COLUMN practice_track text DEFAULT 'beyond-leetcode'").Error; err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEARNING_PRACTICE_TLS_DIR", "fixture")
	repo := ProvideSubmissionStreamSnapshotRepository(tx)
	tickets := stream.NewHMACSubmissionStreamTicketService(config.SSEConfig{TicketSecret: "isolated-test-only", TicketTTL: time.Minute})
	issue := user.NewIssueSubmissionStreamTicketUseCase(repo, tickets)
	actor := auth.Claims{UserID: "learner", Role: rbac.RoleUser, PremiumUntil: time.Now().Add(-time.Second)}
	request := dto.IssueSubmissionStreamTicketRequest{SubmissionID: 1}
	if result, err := issue.Execute(ctx, actor, request); !errors.Is(err, domain.ErrSubmissionNotFound) || result.Ticket != "" {
		t.Fatal("expired actor received paid stream access")
	}
	actor.PremiumUntil = time.Now().Add(30 * time.Second).Truncate(time.Second)
	result, err := issue.Execute(ctx, actor, request)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tickets.Verify(result.Ticket)
	if err != nil || claims.AccessUntil != actor.PremiumUntil.Unix() || !result.ExpiresAt.Equal(actor.PremiumUntil) {
		t.Fatal("ticket not bound to premium expiry")
	}
}
