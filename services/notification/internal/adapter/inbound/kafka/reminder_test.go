package kafka_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

func reminderDecoder(t *testing.T) *base.Decoder {
	t.Helper()
	d, err := base.NewDecoder(os.DirFS(testkit.EventAssets()))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func withReminderPayload(t *testing.T, record base.Record, update func(map[string]any, map[string]any)) base.Record {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal(record.Value, &envelope); err != nil {
		t.Fatal(err)
	}
	update(envelope, envelope["data"].(map[string]any))
	value, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	record.Value = value
	return record
}

func TestReminderProjectionPreservesAliasesAndExactIdentity(t *testing.T) {
	decoder := reminderDecoder(t)
	record := testkit.EventRecord(t, "reminder-first")
	normal := withReminderPayload(t, record, func(event, data map[string]any) {
		event["time"] = "2026-12-06T01:30:00.123456789Z"
		data["starts_at"] = "2026-12-06T02:00:00.123456789Z"
		data["remind_at"] = event["time"]
		data["expires_at"] = data["starts_at"]
		data["schedule_revision"] = "9223372036854775807"
	})
	aliasID := uuid.MustParse("f2d21377-ba9a-4ce3-b295-7ff46ecfc716")
	catchUp := withReminderPayload(t, normal, func(event, _ map[string]any) {
		event["id"] = aliasID.String()
		event["time"] = "2026-12-06T01:55:00.123456789Z"
	})
	decode := func(record base.Record) reminder.LogicalReminder {
		t.Helper()
		decoded := decoder.Decode(record)
		r, err := kafka.ProjectContestReminder(decoded)
		if err != nil {
			t.Fatalf("projection of %s record: %v", decoded.Category, err)
		}
		if !reflect.DeepEqual(r.Fact, *decoded.Fact) {
			t.Fatal("projection changed original fact evidence")
		}
		return r
	}
	first, replay := decode(normal), decode(catchUp)
	if replay.Fact.ID != aliasID || replay.ReminderID != first.ReminderID || replay.ReminderID == replay.Fact.ID {
		t.Fatal("projection lost producer reminder ID or source event identity")
	}
	if replay.StartsAt.Nanosecond() != 123456789 || replay.ScheduleRevision != math.MaxInt64 ||
		!replay.ExpiresAt.Equal(first.StartsAt) || !replay.RemindAt.Equal(first.RemindAt) {
		t.Fatal("projection lost exact revision or immutable time")
	}

	firstPlan, err := reminder.PlanLogicalReminder(first, first.Fact.OccurredAt)
	if err != nil {
		t.Fatal(err)
	}
	secondPlan, err := reminder.PlanLogicalReminder(replay, replay.Fact.OccurredAt)
	if err != nil {
		t.Fatal(err)
	}
	if len(firstPlan.Effects) != 2 || !reflect.DeepEqual(firstPlan.Effects, secondPlan.Effects) {
		t.Fatal("catch-up produced new channel identities")
	}

	older := decode(withReminderPayload(t, normal, func(_, data map[string]any) {
		data["schedule_revision"] = "9223372036854775806"
		data["reminder_id"] = "ce6188a5-0c7d-4201-8a3b-c6ecb255f385"
	}))
	olderPlan, err := reminder.PlanLogicalReminder(older, replay.Fact.OccurredAt)
	if err != nil || len(olderPlan.Effects) != 2 || olderPlan.Effects[0].TargetID == firstPlan.Effects[0].TargetID {
		t.Fatalf("old revision arriving later must keep its own identity for authorization: %v", err)
	}

	expired, err := reminder.PlanLogicalReminder(replay, replay.ExpiresAt)
	if err != nil || len(expired.Effects) != 0 {
		t.Fatalf("alias observed at the cutoff created obligations: %v", err)
	}
}

func TestReminderProjectionRejectsNonReminderOrIncompleteDecode(t *testing.T) {
	decoder := reminderDecoder(t)
	for _, name := range []string{"pre-check-completed", "reminder-first"} {
		t.Run(name, func(t *testing.T) {
			decoded := decoder.Decode(testkit.EventRecord(t, name))
			if name == "reminder-first" {
				// A partial projection must not infer reminder_id from the event ID.
				delete(decoded.Data, "reminder_id")
			}
			if _, err := kafka.ProjectContestReminder(decoded); !errors.Is(err, domain.ErrConflict) {
				t.Fatalf("expected projection to fail closed, got %v", err)
			}
		})
	}
}

func TestReminderClaimAcknowledgesOnlyAfterOwningCommit(t *testing.T) {
	record := testkit.EventRecord(t, "reminder-first")
	session := newSession(context.Background(), 1)
	decoder := reminderDecoder(t)
	original := decoder.Decode(record)
	released := false
	commits := 0
	consumer := kafka.NewReminderConsumer(decoder, testkit.NewClock(original.Fact.OccurredAt),
		func(context.Context, entity.Disposition) error {
			t.Fatal("reminder used disposition-only storage")
			return nil
		},
		func(_ context.Context, fact reminder.LogicalReminder, disposition entity.Disposition) error {
			if len(session.marks) != 0 || fact.Fact != *original.Fact || disposition.Digest != original.Digest ||
				disposition.Position != record.Position || disposition.Category != "completed" {
				t.Fatal("offset was marked early or immutable intake evidence was changed")
			}
			commits++
			if !released {
				return domain.ErrUnavailable
			}
			return nil
		})
	consume := func() error {
		records := make(chan base.Record, 1)
		records <- record
		close(records)
		return consumer.ConsumeClaim(session, record.Topic, record.Partition, records)
	}

	if err := consume(); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("unconfirmed commit advanced intake: %v", err)
	}
	assertMarks(t, session, record.Position)
	session = newSession(context.Background(), 2)
	released = true
	if err := consume(); err != nil || commits != 2 {
		t.Fatalf("replay did not use the same owning intake: %v, commits=%d", err, commits)
	}
	assertMarks(t, session, record.Position, record.Offset+1)
}

func TestReminderClaimRefusesAnotherTopic(t *testing.T) {
	consumer := kafka.NewReminderConsumer(reminderDecoder(t), nil, nil, nil)
	session := newSession(context.Background(), 1)
	err := consumer.ConsumeClaim(session, kafka.ModerationTopic, 0, nil)
	if !errors.Is(err, domain.ErrConflict) || len(session.marks) != 0 {
		t.Fatalf("foreign topic was not refused: %v", err)
	}
}

func TestReminderClaimRebalanceAfterCommitReplaysWithoutDuplicateChannels(t *testing.T) {
	record := testkit.EventRecord(t, "reminder-first")
	later := record
	later.Offset++
	later.Value = []byte("{")
	decoder := reminderDecoder(t)
	clock := testkit.NewClock(decoder.Decode(record).Fact.OccurredAt)
	tx := testkit.NewTransactions()
	revoked, revoke := context.WithCancel(t.Context())
	defer revoke()
	consumer := kafka.NewReminderConsumer(decoder, clock, tx.RecordDisposition,
		func(ctx context.Context, fact reminder.LogicalReminder, d entity.Disposition) error {
			result, err := reminder.CommitLogicalReminder(ctx, tx, fact, d.SeenAt, d)
			if err == nil && !result.Existing {
				revoke()
			}
			return err
		})
	run := func(session *brokerSession) error {
		stream := make(chan base.Record, 2)
		stream <- record
		stream <- later
		close(stream)
		return consumer.ConsumeClaim(session, record.Topic, record.Partition, stream)
	}
	old := newSession(revoked, 1)
	if err := run(old); !errors.Is(err, context.Canceled) {
		t.Fatalf("revoked session: %v", err)
	}
	assertMarks(t, old, record.Position)
	assertCounts(t, tx, 1, 2, 1)
	next := newSession(t.Context(), 2)
	if err := run(next); err != nil {
		t.Fatal(err)
	}
	assertMarks(t, next, record.Position, record.Offset+1, later.Offset+1)
	assertCounts(t, tx, 1, 2, 2)
}
