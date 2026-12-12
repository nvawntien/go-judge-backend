package kafka_test

import (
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
