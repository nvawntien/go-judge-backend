package grpc

import (
	"errors"
	"strings"
	"testing"
	"time"

	contestv1 "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestReminderBindingFenceRoundTripAndValidation(t *testing.T) {
	wire := testBinding()
	predecessor := "a0000000-0000-4000-8000-000000000010"
	wire.PredecessorAttemptId = &predecessor
	b, err := decodeBinding(wire)
	if err != nil || b.WorkerFence != wire.WorkerFence.OwnerId+":9223372036854775807" || b.PredecessorAttemptID != predecessor {
		t.Fatalf("binding mapping: %v / %v", b, err)
	}
	encoded, err := encodeBinding(b)
	if err != nil || !proto.Equal(encoded, wire) {
		t.Fatalf("binding round trip: %v / %v", encoded, err)
	}
	for _, fence := range []string{
		wire.WorkerFence.OwnerId + ":01", wire.WorkerFence.OwnerId + ":+1",
		wire.WorkerFence.OwnerId + ":9223372036854775808", wire.WorkerFence.OwnerId + ":1:2",
	} {
		bad := b
		bad.WorkerFence = fence
		if _, err := encodeBinding(bad); !errors.Is(err, application.ErrUnavailable) {
			t.Errorf("noncanonical stored fence accepted: %q / %v", fence, err)
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*contestv1.ReminderBinding)
	}{
		{"uppercase UUID", func(w *contestv1.ReminderBinding) { w.ContestId = strings.ToUpper(w.ContestId) }},
		{"zero UUID", func(w *contestv1.ReminderBinding) { w.UserId = "00000000-0000-0000-0000-000000000000" }},
		{"zero revision", func(w *contestv1.ReminderBinding) { w.ScheduleRevision = 0 }},
		{"unknown channel", func(w *contestv1.ReminderBinding) { w.Channel = 99 }},
		{"unknown kind", func(w *contestv1.ReminderBinding) { w.ReminderKind = 99 }},
		{"absent fence", func(w *contestv1.ReminderBinding) { w.WorkerFence = nil }},
		{"invalid owner", func(w *contestv1.ReminderBinding) { w.WorkerFence.OwnerId += ":1" }},
		{"negative generation", func(w *contestv1.ReminderBinding) { w.WorkerFence.Generation = -1 }},
		{"absent start", func(w *contestv1.ReminderBinding) { w.StartsAt = nil }},
		{"invalid seconds", func(w *contestv1.ReminderBinding) { w.StartsAt.Seconds = 253402300800 }},
		{"invalid nanos", func(w *contestv1.ReminderBinding) { w.StartsAt.Nanos = 1_000_000_000 }},
		{"zero time", func(w *contestv1.ReminderBinding) { w.StartsAt = timestamppb.New(time.Time{}) }},
		{"empty predecessor", func(w *contestv1.ReminderBinding) { w.PredecessorAttemptId = new(string) }},
		{"self predecessor", func(w *contestv1.ReminderBinding) { w.PredecessorAttemptId = &w.AttemptId }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := proto.CloneOf(wire)
			tc.change(invalid)
			if _, err := decodeBinding(invalid); !errors.Is(err, application.ErrInvalid) {
				t.Fatalf("malformed request accepted: %v", err)
			}
		})
	}
}

func TestReminderRetryHintsAndCommittedEvidence(t *testing.T) {
	b, err := decodeBinding(testBinding())
	if err != nil {
		t.Fatal(err)
	}
	observed := b.StartsAt.Add(-3 * time.Nanosecond)
	for _, tc := range []struct {
		delay time.Duration
		want  *timestamppb.Timestamp
	}{
		{0, nil},
		{time.Nanosecond, timestamppb.New(observed.Add(time.Nanosecond))},
		{3 * time.Nanosecond, nil},
		{4 * time.Nanosecond, nil},
	} {
		state, err := encodeAttempt(domain.Attempt{Binding: b, Decision: domain.Decision{
			Class: domain.DeferredNoGrant, Reason: domain.TriggerPending, Revision: 1, ObservedAt: observed, RetryAfter: tc.delay,
		}})
		if err != nil || !proto.Equal(state.GetDecision().GetRetryAfter(), tc.want) {
			t.Fatalf("retry delay %v: %v / %v", tc.delay, state, err)
		}
	}
	state, err := encodeAttempt(domain.Attempt{Binding: b, Decision: domain.Decision{
		Class: domain.ClosedNoGrant, Reason: domain.ExplicitSeal, Revision: 2, ObservedAt: observed, RetryAfter: 1,
	}})
	if err != nil || state.Decision.Category != contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_SEALED || state.Decision.RetryAfter != nil {
		t.Fatalf("seal evidence: %v / %v", state, err)
	}
	if _, err := encodeAttempt(domain.Attempt{Binding: b, Decision: domain.Decision{
		Class: domain.Unknown, ObservedAt: observed,
	}}); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("committed time leaked into unknown state: %v", err)
	}
}

func TestReminderOutcomeReportRejectsInvalidEvidence(t *testing.T) {
	w := testBinding()
	report := &contestv1.RecordReminderAttemptOutcomeRequest{
		Binding: w, AuthorizationId: w.DeliveryId, EvidenceId: w.AttemptId,
		Outcome: contestv1.ReminderOutcome_REMINDER_OUTCOME_EFFECT_COMMITTED, RecordedAt: w.StartsAt,
	}
	if _, err := decodeOutcomeReport(report, domain.Email); !errors.Is(err, application.ErrInvalid) {
		t.Fatalf("in-app outcome accepted for email: %v", err)
	}
	report.Outcome = 99
	if _, err := decodeOutcomeReport(report, domain.InApp); !errors.Is(err, application.ErrInvalid) {
		t.Fatalf("unknown outcome accepted: %v", err)
	}
	report.Outcome = contestv1.ReminderOutcome_REMINDER_OUTCOME_EFFECT_COMMITTED
	report.RecordedAt = nil
	if _, err := decodeOutcomeReport(report, domain.InApp); !errors.Is(err, application.ErrInvalid) {
		t.Fatalf("missing outcome time accepted: %v", err)
	}
}
