package postgres

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

func TestReminderIntakeExactAliasesSQL(t *testing.T) {
	ctx, pool := invariantPool(t, false)
	if err := verifySchemaVersion(ctx, pool, 5); err != nil {
		t.Fatal("official Delivery schema 5 and its fixture role are required", err)
	}
	start := time.Date(2000, 6, 1, 12, 0, 0, 123456789, time.UTC)
	contest, recipient := uuid.New(), uuid.New()
	makeReminder := func(event uuid.UUID, starts time.Time) reminder.LogicalReminder {
		return reminder.LogicalReminder{
			Fact: entity.Fact{ID: event, Source: "astracode/contest-service", Subject: contest.String(),
				Type: "astracode.contest.starting-soon.v1", Digest: [32]byte{1}, OccurredAt: starts.Add(-time.Minute)},
			ReminderID: uuid.NewSHA1(contest, []byte("reminder")), ContestID: contest, RecipientID: recipient,
			ScheduleRevision: 9, StartsAt: starts, RemindAt: starts.Add(-30 * time.Minute), ExpiresAt: starts,
		}
	}
	first, alias, conflict := makeReminder(uuid.New(), start), makeReminder(uuid.New(), start), makeReminder(uuid.New(), start.Add(time.Nanosecond))
	commit := func(value reminder.LogicalReminder, offset int64) (entity.CommitResult, error) {
		d := entity.Disposition{Position: entity.Position{Topic: "astracode.contest.events", Partition: 17, Offset: offset},
			Digest: value.Fact.Digest, Category: "completed", SeenAt: value.Fact.OccurredAt}
		return CommitReminderIntake(ctx, pool, value, d.SeenAt, d, 2)
	}
	for _, trial := range []struct {
		fact     reminder.LogicalReminder
		offset   int64
		existing bool
	}{{first, 1, false}, {first, 1, true}, {alias, 2, false}} {
		got, err := commit(trial.fact, trial.offset)
		if err != nil || got.Existing != trial.existing {
			t.Fatalf("intake offset %d: existing=%v error=%v", trial.offset, got.Existing, err)
		}
	}
	if _, err := commit(conflict, 3); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("different nanosecond binding did not conflict: %v", err)
	}
	var deliveries, exact, aliases, inbox, receipts, revision int
	err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM channel_deliveries WHERE contest_id=$1 AND recipient_id=$2),
		(SELECT count(*) FROM channel_deliveries WHERE contest_id=$1 AND recipient_id=$2
		 AND starts_at=$3 AND remind_at=$4 AND expires_at=$3 AND starts_at_submicro_ns=789
		 AND state='pending' AND retry_budget=2 AND fence=0),
		(SELECT count(*) FROM reminder_fact_aliases WHERE recipient_id=$2),
		(SELECT count(*) FROM inbox_items WHERE recipient_id=$2),
		(SELECT count(*) FROM event_receipts WHERE source='astracode/contest-service' AND subject=$1::uuid::text),
		(SELECT version FROM recipient_state WHERE recipient_id=$2)`,
		contest, recipient, start.Truncate(time.Microsecond), first.RemindAt.Truncate(time.Microsecond)).
		Scan(&deliveries, &exact, &aliases, &inbox, &receipts, &revision)
	if err != nil || deliveries != 2 || exact != 2 || aliases != 4 || inbox != 0 || receipts != 2 || revision != 0 {
		t.Fatalf("intake state deliveries/precise/aliases/inbox/receipts/revision=%d/%d/%d/%d/%d/%d: %v", deliveries, exact, aliases, inbox, receipts, revision, err)
	}

	t.Run("first_in_app_admission", func(t *testing.T) {
		store := InAppAdmission{Pool: pool}
		if _, _, err := store.AdmitFirst(ctx, first, uuid.New()); err != domain.ErrStaleFence {
			t.Fatalf("expired obligation: %v", err)
		}
		var now time.Time
		if err := pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			t.Fatal(err)
		}
		due := now.UTC().Truncate(time.Second).Add(45*time.Second + 789*time.Nanosecond)
		normal, catchup := makeReminder(uuid.New(), due), makeReminder(uuid.New(), due)
		normal.ScheduleRevision++
		catchup.ScheduleRevision++
		for i, v := range []reminder.LogicalReminder{normal, catchup} {
			if _, err := commit(v, int64(4+i)); err != nil {
				t.Fatal(err)
			}
		}
		mutated := normal
		mutated.Fact.Digest[1]++
		if _, _, err := store.AdmitFirst(ctx, mutated, uuid.New()); err != domain.ErrStaleFence {
			t.Fatalf("changed digest: %v", err)
		}
		type result struct {
			f       entity.Fence
			created bool
			err     error
		}
		results := make(chan result, 2)
		for _, v := range []reminder.LogicalReminder{normal, catchup} {
			go func() { f, c, err := store.AdmitFirst(ctx, v, uuid.New()); results <- result{f, c, err} }()
		}
		a, b := <-results, <-results
		if a.err != nil || b.err != nil || a.created == b.created || a.f != b.f || a.f.Generation != 1 {
			t.Fatalf("competing aliases: %v %v created=%t/%t", a.err, b.err, a.created, b.created)
		}
		if _, err := pool.Exec(ctx, "UPDATE channel_deliveries SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1", a.f.DeliveryID); err != nil {
			t.Fatal(err)
		}
		f, created, err := store.AdmitFirst(ctx, catchup, uuid.New())
		if err != nil || created || f != a.f {
			t.Fatalf("lease expiry replaced binding: %v", err)
		}
		var attempts, spent, effects int
		err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM delivery_attempts WHERE recipient_id=$1),
 (SELECT sum(2-retry_budget) FROM channel_deliveries WHERE recipient_id=$1),
 (SELECT count(*) FROM inbox_items WHERE recipient_id=$1)`, recipient).Scan(&attempts, &spent, &effects)
		if err != nil || attempts != 1 || spent != 1 || effects != 0 {
			t.Fatalf("attempts=%d spent=%d effects=%d err=%v", attempts, spent, effects, err)
		}

		// The next registered group scans all due email obligations in this
		// database. Prove the sibling is untouched, then defer only this fixture's
		// email row beyond selection without changing its identity or history.
		tag, err := pool.Exec(ctx, `UPDATE channel_deliveries SET next_eligible_at=expires_at
 WHERE contest_id=$1 AND recipient_id=$2 AND schedule_revision=$3 AND channel='email'
 AND state='pending' AND fence=0 AND retry_budget=2 AND owner_id IS NULL
 AND next_eligible_at=remind_at`, contest, recipient, normal.ScheduleRevision)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("expected one untouched email sibling: %v", err)
		}
	})
}
