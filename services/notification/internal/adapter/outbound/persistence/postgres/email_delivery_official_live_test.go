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

func TestOfficialEmailDeliverySQL(t *testing.T) {
	ctx, runtime := invariantPool(t, false)
	if err := verifySchemaVersion(ctx, runtime, 5); err != nil {
		t.Fatal(err)
	}
	store, err := NewEmailDeliveryStore(runtime, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	t.Run("abandoned_launch_report_only", func(t *testing.T) {
		var now time.Time
		if err := runtime.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			t.Fatal(err)
		}
		start := now.Add(3*time.Second + 789*time.Nanosecond).UTC()
		contest := uuid.New()
		input := reminder.LogicalReminder{
			Fact: entity.Fact{Source: "astracode/contest-service", ID: uuid.New(), Type: "astracode.contest.starting-soon.v1",
				Subject: contest.String(), Digest: [32]byte{3}, OccurredAt: now},
			ReminderID: uuid.New(), ContestID: contest, RecipientID: uuid.New(), ScheduleRevision: 1,
			StartsAt: start, ExpiresAt: start, RemindAt: start.Add(-30 * time.Minute),
		}
		disposition := entity.Disposition{Position: entity.Position{Topic: "astracode.contest.events", Partition: 13}, Digest: [32]byte{4}, SeenAt: now, Category: "completed"}
		if _, err := store.IntakeEmailReminder(ctx, input, now, disposition); err != nil {
			t.Fatal(err)
		}
		ids, err := store.DueEmailIDs(ctx, 10)
		if err != nil || len(ids) != 1 {
			t.Fatalf("new delivery count=%d err=%v", len(ids), err)
		}
		fence, err := store.Claim(ctx, ids[0], now)
		if err != nil {
			t.Fatal(err)
		}
		binding, err := store.ClaimedEmailBinding(ctx, fence)
		if err != nil {
			t.Fatal(err)
		}
		d := entity.ReminderDecision{Binding: binding, Decision: entity.DecisionGranted, Category: entity.Eligible, Revision: 1, ObservedAt: now,
			Grant: &entity.Grant{ID: uuid.New(), AuthorizedAt: now, StartsAt: start, NotAfter: start}}
		if err := store.StoreDecisionCAS(ctx, fence, d); err != nil {
			t.Fatal(err)
		}
		if err := store.BeginLaunchCAS(ctx, fence, now); err != nil {
			t.Fatal(err)
		}
		restarted, err := NewEmailDeliveryStore(runtime, uuid.New())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := restarted.ClaimedEmailBinding(ctx, fence); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("active launch reentered: %v", err)
		}
		deadline := time.NewTimer(5 * time.Second)
		defer deadline.Stop()
		for {
			fences, err := restarted.RecoverableEmailFences(ctx, 10)
			if err != nil {
				t.Fatal(err)
			}
			if len(fences) == 1 && fences[0] == fence {
				break
			}
			select {
			case <-deadline.C:
				t.Fatal("abandoned launch not selected")
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(100 * time.Millisecond):
			}
		}
		var evidence entity.OutcomeEvidence
		for range 2 {
			if _, err := restarted.ClaimedEmailBinding(ctx, fence); err != nil {
				t.Fatal(err)
			}
			state, err := restarted.ReadClaimedAttempt(ctx, binding)
			if err != nil || state.Outcome == nil || state.Outcome.Outcome != entity.Indeterminate ||
				state.Outcome.RecordedAt.Before(start) || (evidence.ID != uuid.Nil && state.Outcome.ID != evidence.ID) {
				t.Fatalf("missing or changed indeterminate evidence: %v", err)
			}
			evidence = *state.Outcome
		}
		if err := restarted.BeginLaunchCAS(ctx, fence, start); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("relaunch: %v", err)
		}
		evidence.ContestCommittedAt, evidence.OutcomeRevision = evidence.RecordedAt.Add(time.Second), 1
		if err := restarted.AcknowledgeEmailReport(ctx, evidence); err != nil {
			t.Fatal(err)
		}
		if found, err := restarted.RecoverableEmailFences(ctx, 10); err != nil || len(found) != 0 {
			t.Fatalf("terminal work remained due: %v", err)
		}
	})
	var now time.Time
	if err := runtime.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		t.Fatal(err)
	}
	start := now.Add(time.Minute + 789*time.Nanosecond).UTC()
	contest := uuid.New()
	input := reminder.LogicalReminder{
		Fact: entity.Fact{Source: "astracode/contest-service", ID: uuid.New(), Type: "astracode.contest.starting-soon.v1",
			Subject: contest.String(), Digest: [32]byte{1}, OccurredAt: now},
		ReminderID: uuid.New(), ContestID: contest, RecipientID: uuid.New(), ScheduleRevision: 1,
		StartsAt: start, ExpiresAt: start, RemindAt: start.Add(-30 * time.Minute),
	}
	disposition := entity.Disposition{Position: entity.Position{Topic: "astracode.contest.events"}, Digest: [32]byte{2}, SeenAt: now, Category: "completed"}
	if _, err := store.IntakeEmailReminder(ctx, input, now, disposition); err != nil {
		t.Fatalf("atomic intake: %v", err)
	}
	disposition.Position.Offset++
	if result, err := store.IntakeEmailReminder(ctx, input, now, disposition); err != nil || !result.Existing {
		t.Fatalf("duplicate intake: existing=%t, err=%v", result.Existing, err)
	}
	ids, err := store.DueEmailIDs(ctx, 10)
	if err != nil || len(ids) != 1 {
		t.Fatalf("due obligations: %d, err=%v", len(ids), err)
	}
	fence, err := store.Claim(ctx, ids[0], now)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	restarted, err := NewEmailDeliveryStore(runtime, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	fences, err := restarted.RecoverableEmailFences(ctx, 10)
	if err != nil || len(fences) != 1 || fences[0] != fence {
		t.Fatalf("claim recovery: %d, err=%v", len(fences), err)
	}
	binding, err := restarted.ClaimedEmailBinding(ctx, fence)
	if err != nil || !binding.StartsAt.Equal(start) || binding.ReminderID != input.ReminderID {
		t.Fatalf("exact binding lost: %v", err)
	}
	decision := entity.ReminderDecision{Binding: binding, Decision: entity.DecisionGranted,
		Category: entity.Eligible, Revision: 1, ObservedAt: now,
		Grant: &entity.Grant{ID: uuid.New(), AuthorizedAt: now, StartsAt: start, NotAfter: now.Add(30 * time.Second)}}
	if err := restarted.StoreDecisionCAS(ctx, fence, decision); err != nil {
		t.Fatalf("store decision: %v", err)
	}
	if err := restarted.BeginLaunchCAS(ctx, fence, now); err != nil {
		t.Fatalf("begin launch: %v", err)
	}
	if err := restarted.BeginLaunchCAS(ctx, fence, now); err == nil {
		t.Fatal("duplicate launch succeeded")
	}
	if found, err := restarted.RecoverableEmailFences(ctx, 10); err != nil || len(found) != 0 {
		t.Fatalf("unresolved launch selected: %d, err=%v", len(found), err)
	}

	evidence := entity.OutcomeEvidence{ID: uuid.New(), Binding: binding, GrantID: decision.Grant.ID,
		Outcome: entity.TransientNotAccepted, RecordedAt: now}
	if err := restarted.RecordOutcomeCAS(ctx, fence, evidence); err != nil {
		t.Fatalf("record outcome: %v", err)
	}
	fences, err = restarted.RecoverableEmailFences(ctx, 10)
	if err != nil || len(fences) != 1 || fences[0] != fence {
		t.Fatalf("pending report recovery: %d, err=%v", len(fences), err)
	}
	next := now.Add(20 * time.Second)
	if err := restarted.ScheduleKnownSafeRetry(ctx, fence, next); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("retry before durable acknowledgement: %v", err)
	}
	evidence.ContestCommittedAt, evidence.OutcomeRevision = now, 7
	if err := restarted.AcknowledgeEmailReport(ctx, evidence); err != nil {
		t.Fatalf("report acknowledgement: %v", err)
	}
	fences, err = restarted.RecoverableEmailFences(ctx, 10)
	if err != nil || len(fences) != 1 || fences[0] != fence {
		t.Fatalf("acknowledged transient retry not recoverable: %v", err)
	}
	ack, found, err := restarted.AcknowledgedEmailOutcome(ctx, binding)
	if err != nil || !found || ack.Outcome == nil || ack.Outcome.OutcomeRevision != 7 {
		t.Fatalf("durable acknowledgement recovery: %v", err)
	}
	if err := restarted.ScheduleKnownSafeRetry(ctx, fence, next); err != nil {
		t.Fatalf("retry after durable acknowledgement: %v", err)
	}
	if _, err := runtime.Exec(ctx, `UPDATE notification_email_candidate_state SET outcome=NULL WHERE attempt_id=$1`, fence.AttemptID); err == nil {
		t.Fatal("runtime erased immutable outcome")
	}
}

func TestDeliveryReleaseSchemaPin(t *testing.T) {
	for input, want := range map[string]int{"": 5, "4": 4, "5": 5} {
		if got, err := ExpectedSchemaVersion(input); err != nil || got != want {
			t.Fatalf("schema %q got %d, %v", input, got, err)
		}
	}
}

func TestManagedDeliveryRoleSQL(t *testing.T) {
	ctx, pool := invariantPool(t, true)
	for _, tc := range []struct{ name, change string }{
		{"reviewed_grants", ""},
		{"missing_read", "REVOKE SELECT ON notification_email_candidate_state FROM notification_runtime"},
		{"missing_report", "REVOKE UPDATE(report_pending) ON attempt_evidence FROM notification_runtime"},
		{"broad_insert", "GRANT INSERT ON notification_email_candidate_state TO notification_runtime"},
		{"mutable_binding", "GRANT UPDATE(attempt_id) ON notification_email_candidate_state TO notification_runtime"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if tc.change != "" {
				if _, err = tx.Exec(ctx, tc.change); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = tx.Exec(ctx, "SET LOCAL ROLE notification_service"); err != nil {
				t.Fatal(err)
			}
			err = verifySchemaVersion(ctx, tx, DeliverySchemaVersion)
			var unavailable schemaEvidenceUnavailable
			if errors.As(err, &unavailable) || (err == nil) != (tc.change == "") {
				t.Fatalf("unexpected managed delivery privilege result %v", err)
			}
		})
	}
}
