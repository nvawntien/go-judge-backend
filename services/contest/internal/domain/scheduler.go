package domain

import "time"

// ReminderPublication is the immutable owning record for one normal or catch-up
// obligation. FactID is also its permanent CloudEvent ID; the publication ID is
// independently allocated. Replay preserves every field, including occurrence.
type ReminderPublication struct {
	Reminder      Reminder
	StartsAt      time.Time
	RemindAt      time.Time
	ExpiresAt     time.Time
	OccurredAt    time.Time
	PublicationID string
}
