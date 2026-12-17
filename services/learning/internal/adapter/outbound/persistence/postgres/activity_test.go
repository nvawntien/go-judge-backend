package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/learning/internal/domain"
)

func TestActivityLedger(t *testing.T) {
	port := os.Getenv("LEARNING_ACTIVITY_FIXTURE_PORT")
	if port == "" {
		t.Skip("run scripts/test-postgres.py --credit")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		t.Fatal("invalid port")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	connect := func() *sql.DB {
		db, err := sql.Open("pgx", fmt.Sprintf("host=127.0.0.1 port=%d dbname=learning_activity_test user=activity_fixture sslmode=disable", n))
		check(t, err)
		t.Cleanup(func() { db.Close() })
		var safe bool
		check(t, db.QueryRowContext(ctx, `SELECT current_database()='learning_activity_test' AND current_user='activity_fixture'
 AND NOT rolsuper AND shobj_description(d.oid,'pg_database')='disposable activity integration'
 AND NOT has_table_privilege(current_user,'learning_activity_receipts','UPDATE,DELETE')
 FROM pg_roles r, pg_database d WHERE r.rolname=current_user AND d.datname=current_database()`).Scan(&safe))
		if !safe {
			t.Fatal("unsafe fixture")
		}
		return db
	}
	db := connect()
	check(t, VerifyActivityRole(ctx, db))
	l := NewActivityLedger(db)
	now := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	event := domain.Activity{EventID: uuid.New(), UserID: uuid.New(), Digest: [32]byte{1}, Kind: domain.Problem, Owner: "submission", ItemID: "19", At: now, Difficulty: "hard"}
	ch := make(chan error, 12)
	for i := 0; i < cap(ch); i++ {
		go func() { ch <- l.RecordActivity(ctx, event) }()
	}
	for i := 0; i < cap(ch); i++ {
		check(t, <-ch)
	}
	changed := event
	changed.Digest[0]++
	if err := l.RecordActivity(ctx, changed); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("conflicting replay", err)
	}
	early := event
	early.At = now.Add(-time.Second).In(time.FixedZone("east", 7*3600))
	early.EventID = uuid.New()
	early.Difficulty = "medium"
	check(t, l.RecordActivity(ctx, early))
	contest := event
	contest.Owner, contest.Kind, contest.ItemID, contest.Difficulty, contest.EventID, contest.At = "contest", domain.Participation, uuid.NewString(), "", uuid.New(), now.Add(-48*time.Hour)
	check(t, l.RecordActivity(ctx, contest))
	// Force a conflict on the second receipt. There must be no partial XP award.
	solve := event
	solve.EventID = contest.EventID
	solve.ItemID = "8888"
	contradict := contest
	contradict.ItemID = uuid.NewString()
	if err := l.RecordActivity(ctx, solve, contradict); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("partial pair committed", err)
	}
	if found, err := l.RecordedActivity(ctx, solve); found || err != nil {
		t.Fatal("rollback lost", err)
	}
	quiz := event
	quiz.Owner, quiz.Kind, quiz.ItemID, quiz.EventID = "problem", domain.Quiz, uuid.NewString(), uuid.New()
	check(t, l.RecordActivity(ctx, quiz))
	check(t, db.Close())
	restarted := NewActivityLedger(connect())
	check(t, restarted.RecordActivity(ctx, event))
	got, err := restarted.Achievements(ctx, event.UserID, now)
	check(t, err)
	if got != (domain.Achievements{XP: 30, Level: 1, Current: 3, Longest: 3}) {
		t.Fatalf("%+v", got)
	}
	profile, ids, err := NewProfileSnapshot(connect()).ReadSnapshot(ctx, event.UserID, now)
	check(t, err)
	if len(ids) != 1 || profile.Medium != 1 || len(profile.Days) != 3 || profile.Days[0].Contests != 1 || profile.Days[1].Problems != 1 || profile.Days[2].Quizzes != 1 || profile.Days[2].Problems != 1 {
		t.Fatal(profile, ids)
	}
	none, err := restarted.Achievements(ctx, uuid.New(), now)
	check(t, err)
	if none != (domain.Achievements{Level: 1}) {
		t.Fatal(none)
	}
}
