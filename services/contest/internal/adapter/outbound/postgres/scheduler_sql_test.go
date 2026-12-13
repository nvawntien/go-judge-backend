//go:build contest_sql

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

// This source is NOT enrolled in the consumed frozen a6f7bc36 campaign. Its
// actual execution needs a separately reviewed source-bound fixture decision.
func schedulerSQLFixture(t *testing.T) (context.Context, *sql.DB, *Publisher, domain.Binding, string) {
	t.Helper()
	ctx, db, binding := newAuthoritySQLFixture(t)
	for _, path := range []string{
		filepath.Join("..", "..", "..", "..", "candidate", "scheduler.sql"),
		filepath.Join("..", "..", "..", "..", "..", "..", "pkg", "outbox", "postgres", "testdata", "schema.sql"),
	} {
		ddl, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(ddl)); err != nil {
			t.Fatalf("install new candidate prerequisite: %v", err)
		}
	}
	publisher, err := NewPublisher(db, func() (string, error) { return uuid.NewString(), nil })
	if err != nil {
		t.Fatal(err)
	}
	user := sqlIDPrefix + "41"
	return ctx, db, publisher, binding, user
}

func TestSchedulerPostgreSQLPublicationRollbackReplayAndUncertainCommit(t *testing.T) {
	ctx, db, publisher, binding, user := schedulerSQLFixture(t)
	store := NewWithPublications(db, publisher.Registration, publisher.Reminder)
	core := application.NewCore(store, func() (string, error) { return uuid.NewString(), nil })
	if _, err := core.Register(ctx, binding.ContestID, user); err != nil {
		t.Fatal(err)
	}
	failed := NewWithPublications(db, publisher.Registration, func(ctx context.Context, tx *sql.Tx, p domain.ReminderPublication) error {
		if err := publisher.Reminder(ctx, tx, p); err != nil {
			return err
		}
		return errors.New("injected failure after owning outbox writes")
	})
	failing := application.NewScheduler(failed, func() (string, error) { return uuid.NewString(), nil })
	if p, err := failing.CatchUp(ctx, binding.ContestID, binding.Revision, user); err != application.ErrUnavailable || p != nil {
		t.Fatal("publication rollback returned evidence", err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_reminders WHERE contest_id=$1 AND user_id=$2`, binding.ContestID, user).Scan(&count); err != nil || count != 0 {
		t.Fatal("business write survived publication failure", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_facts`).Scan(&count); err != nil || count != 1 {
		t.Fatal("partial reminder fact survived rollback", err)
	}

	lost := &discardedCommit{Store: store, next: true}
	scheduler := application.NewScheduler(lost, func() (string, error) { return uuid.NewString(), nil })
	if p, err := scheduler.CatchUp(ctx, binding.ContestID, binding.Revision, user); err != application.ErrUnavailable || p != nil {
		t.Fatal("lost commit reported success", err)
	}
	recovery := application.NewScheduler(store, func() (string, error) { t.Fatal("replay allocated replacement identity"); return "", nil })
	first, err := recovery.CatchUp(ctx, binding.ContestID, binding.Revision, user)
	if err != nil || first == nil {
		t.Fatalf("recover owning publication: %+v %v", first, err)
	}
	second, err := recovery.CatchUp(ctx, binding.ContestID, binding.Revision, user)
	if err != nil || second == nil || !reflect.DeepEqual(*first, *second) {
		t.Fatal("replay changed immutable publication", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_facts`).Scan(&count); err != nil || count != 2 {
		t.Fatal("replay duplicated fact", err)
	}
	var typ, key, lane string
	if err := db.QueryRowContext(ctx, `SELECT full_type,message_key,lane FROM outbox_publications WHERE id=$1`, first.PublicationID).Scan(&typ, &key, &lane); err != nil || typ != reminderType || key != binding.ContestID || lane != publicationLane {
		t.Fatal("incorrect permanent mapping", err)
	}
}

func TestSchedulerPostgreSQLConcurrentNormalCatchUpAndCallerTimeouts(t *testing.T) {
	ctx, db, publisher, binding, user := schedulerSQLFixture(t)
	var settings bool
	store := NewWithPublications(db, publisher.Registration, func(ctx context.Context, tx *sql.Tx, p domain.ReminderPublication) error {
		if err := publisher.Reminder(ctx, tx, p); err != nil {
			return err
		}
		var lock, statement string
		if err := tx.QueryRowContext(ctx, `SELECT current_setting('lock_timeout'),current_setting('statement_timeout')`).Scan(&lock, &statement); err != nil {
			return err
		}
		settings = lock == "2s" && statement == "3s"
		return nil
	})
	core := application.NewCore(store, func() (string, error) { return uuid.NewString(), nil })
	if _, err := core.Register(ctx, binding.ContestID, user); err != nil {
		t.Fatal(err)
	}
	scheduler := application.NewScheduler(store, func() (string, error) { return uuid.NewString(), nil })
	var wg sync.WaitGroup
	results := make(chan domain.ReminderPublication, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(normal bool) {
			defer wg.Done()
			var p *domain.ReminderPublication
			var err error
			if normal {
				var page application.ReminderPage
				page, err = scheduler.ProcessPage(ctx, binding.ContestID, binding.Revision, sqlIDPrefix+"40", 1)
				if len(page.Reminders) == 1 {
					p = &page.Reminders[0]
				}
			} else {
				p, err = scheduler.CatchUp(ctx, binding.ContestID, binding.Revision, user)
			}
			if err != nil || p == nil {
				t.Errorf("concurrent catchup: %v", err)
				return
			}
			results <- *p
		}(i == 0)
	}
	wg.Wait()
	close(results)
	var first *domain.ReminderPublication
	for p := range results {
		if first == nil {
			copy := p
			first = &copy
		} else if !reflect.DeepEqual(*first, p) {
			t.Fatal("concurrent obligations diverged")
		}
	}
	if first == nil || !settings {
		t.Fatal("missing publication or transaction-local timeout evidence")
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_reminder_publications`).Scan(&count); err != nil || count != 1 {
		t.Fatal("concurrent duplicate", err)
	}
	deadline, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Nanosecond))
	defer cancel()
	if _, err := scheduler.CatchUp(deadline, binding.ContestID, binding.Revision, user); err != application.ErrUnavailable {
		t.Fatal("expired caller succeeded")
	}
}

func TestSchedulerPostgreSQLRegistrationRollbackAndCrossTypeBarrier(t *testing.T) {
	ctx, db, publisher, binding, user := schedulerSQLFixture(t)
	failed := NewWithPublications(db, func(ctx context.Context, tx *sql.Tx, p domain.RegistrationPublication) error {
		if err := publisher.Registration(ctx, tx, p); err != nil {
			return err
		}
		return application.ErrUnavailable
	}, publisher.Reminder)
	core := application.NewCore(failed, func() (string, error) { return uuid.NewString(), nil })
	if _, err := core.Register(ctx, binding.ContestID, user); err != application.ErrUnavailable {
		t.Fatal("injected registration failure succeeded")
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_registrations WHERE contest_id=$1 AND user_id=$2`, binding.ContestID, user).Scan(&count); err != nil || count != 0 {
		t.Fatal("registration survived failure", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_facts`).Scan(&count); err != nil || count != 0 {
		t.Fatal("orphan registration fact", err)
	}
	store := NewWithPublications(db, publisher.Registration, publisher.Reminder)
	core = application.NewCore(store, func() (string, error) { return uuid.NewString(), nil })
	registration, err := core.Register(ctx, binding.ContestID, user)
	if err != nil {
		t.Fatal(err)
	}
	scheduler := application.NewScheduler(store, func() (string, error) { return uuid.NewString(), nil })
	reminder, err := scheduler.CatchUp(ctx, binding.ContestID, binding.Revision, user)
	if err != nil || reminder == nil {
		t.Fatal(err)
	}
	// A failed registration head blocks the later reminder type in the same lane.
	if _, err := db.ExecContext(ctx, `UPDATE outbox_publications SET state='FAILED' WHERE fact_id=$1`, registration.ID); err != nil {
		t.Fatal(err)
	}
	claims, err := publisher.store.ClaimHeads(ctx, 10, "fixture-relay", time.Second)
	if err != nil || len(claims) != 0 {
		t.Fatal("cross-type failed head was bypassed", err)
	}
}

func TestSchedulerPostgreSQLDueSweepRecoversLateRegistration(t *testing.T) {
	ctx, db, publisher, binding, user := schedulerSQLFixture(t)
	store := NewWithPublications(db, publisher.Registration, publisher.Reminder)
	newID := func() (string, error) { return uuid.NewString(), nil }
	core := application.NewCore(store, newID)
	scheduler := application.NewScheduler(store, newID)
	if _, err := core.Register(ctx, binding.ContestID, user); err != nil {
		t.Fatal(err)
	}
	due, err := store.DueReminders(ctx, application.ReminderCandidate{})
	if err != nil || len(due) != 1 || due[0].UserID != user {
		t.Fatalf("due registrations %v %v", due, err)
	}
	for range 2 {
		if _, err := scheduler.Sweep(ctx, store, application.ReminderCandidate{}); err != nil {
			t.Fatal(err)
		}
	}
	due, err = store.DueReminders(ctx, application.ReminderCandidate{})
	if err != nil || len(due) != 0 {
		t.Fatal("published reminder remained due", err)
	}
}
