package postgres

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestContestActivityOwnerHistory(t *testing.T) {
	port := os.Getenv("CONTEST_ACTIVITY_FIXTURE_PORT")
	if port == "" {
		t.Skip("requires isolated committed Contest fixture")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		t.Fatal("invalid port")
	}
	db, err := gorm.Open(postgres.Open(fmt.Sprintf("host=127.0.0.1 port=%d user=activity_fixture dbname=submission_activity_test sslmode=disable connect_timeout=5", n)), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("fixture unavailable")
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var expected int
	if err = conn.QueryRowContext(ctx, `SELECT count(*) FROM outbox_publications p JOIN contest_submission_operations o ON p.message_key=o.submission_id::text WHERE p.full_type=$1 AND o.state='COMMITTED' AND current_setting('transaction_read_only')='on'`, ContestJudgedType).Scan(&expected); err != nil || expected < 1 {
		t.Fatal("missing read-only judged fixture")
	}
	history := NewPracticeHistory(db)
	var cursor int64
	for i := 0; i < expected; i++ {
		rows, err := history.ReadContestActivity(ctx, cursor, 1)
		if err != nil || len(rows) != 1 || rows[0].Position <= cursor || len(rows[0].Digest) != 32 || sha256.Sum256(rows[0].Value) != [32]byte(rows[0].Digest) {
			t.Fatal("invalid owner row", i, err)
		}
		cursor = rows[0].Position
	}
	if rows, err := history.ReadContestActivity(ctx, cursor, 100); err != nil || len(rows) != 0 {
		t.Fatal("wrong tail")
	}
	t.Log("verified judged facts", expected)
}
