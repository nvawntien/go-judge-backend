package main

import (
	"slices"
	"testing"
)

func TestSnapshotTablesBySchema(t *testing.T) {
	historical := []string{
		"event_receipts", "effect_receipts", "recipient_state", "inbox_items",
		"channel_deliveries", "reminder_fact_aliases", "delivery_attempts",
		"attempt_evidence", "digest_batches", "digest_recipients", "transport_dispositions",
	}
	delivery := append(slices.Clone(historical), "notification_email_candidate_state")
	if got := snapshotTables(5); !slices.Equal(got, delivery) {
		t.Errorf("schema 5 inventory = %v, want %v", got, delivery)
	}
	for _, version := range []int{2, 3, 4} {
		if got := snapshotTables(version); !slices.Equal(got, historical) {
			t.Errorf("schema %d inventory = %v, want %v", version, got, historical)
		}
	}
}
