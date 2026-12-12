package kafka

import (
	"strconv"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
)

// ProjectContestReminder maps the known fields of a Foundation-decoded
// starting-soon record. Keep the original fact and its producer reminder ID
// distinct so the owning transaction can bind aliases to the same delivery.
func ProjectContestReminder(decoded base.Result) (reminder.LogicalReminder, error) {
	if decoded.Category != "accepted" || decoded.Fact == nil || decoded.Fact.Type != "astracode.contest.starting-soon.v1" {
		return reminder.LogicalReminder{}, domain.ErrConflict
	}
	r := reminder.LogicalReminder{Fact: *decoded.Fact}
	revision, err := strconv.ParseInt(reminderField(decoded, "schedule_revision"), 10, 64)
	if err != nil || revision <= 0 {
		return reminder.LogicalReminder{}, domain.ErrConflict
	}
	r.ScheduleRevision = revision
	for _, field := range []struct {
		name string
		dest *uuid.UUID
	}{
		{"reminder_id", &r.ReminderID},
		{"contest_id", &r.ContestID},
		{"user_id", &r.RecipientID},
	} {
		id, err := uuid.Parse(reminderField(decoded, field.name))
		if err != nil || id == uuid.Nil {
			return reminder.LogicalReminder{}, domain.ErrConflict
		}
		*field.dest = id
	}
	for _, field := range []struct {
		name string
		dest *time.Time
	}{
		{"starts_at", &r.StartsAt},
		{"remind_at", &r.RemindAt},
		{"expires_at", &r.ExpiresAt},
	} {
		value, err := time.Parse(time.RFC3339Nano, reminderField(decoded, field.name))
		if err != nil {
			return reminder.LogicalReminder{}, domain.ErrConflict
		}
		*field.dest = value
	}
	return r, nil
}

func reminderField(decoded base.Result, name string) string {
	value, _ := decoded.Data[name].(string)
	return value
}
