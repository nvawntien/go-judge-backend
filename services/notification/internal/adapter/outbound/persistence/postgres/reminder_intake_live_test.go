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
			Digest: value.Fact.Digest, Category: "completed", SeenAt: start.Add(-time.Minute)}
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
}
