package postgres

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// Actual owning PostgreSQL tests. No SMTP or production endpoint is used. The
// existing bounded supervisor enrolls the frozen candidate table and restricted
// runtime role. This is candidate-only acceptance, never migration promotion.
func TestEmailCandidateSQLDurableInvariants(t *testing.T) {
	if os.Getenv("NOTIFICATION_EMAIL_CANDIDATE_ALLOW") != "1" {
		t.Skip("separately authorized email candidate SQL window required")
	}
	ctx, owner := invariantPool(t, true)
	_, runtime := invariantPool(t, false)
	var version int
	if err := owner.QueryRow(ctx, `SELECT version_id FROM goose_db_version ORDER BY id DESC LIMIT 1`).Scan(&version); err != nil || version != SchemaVersion {
		t.Fatal("owning schema must exactly match the integrated runtime version")
	}
	if err := VerifySchema(ctx, runtime); err != nil {
		t.Fatal("owning runtime schema and role verification failed")
	}
	t.Run("runtime_privileges", func(t *testing.T) {
		var safe bool
		err := runtime.QueryRow(ctx, `SELECT current_user='notification_app'
 AND NOT has_schema_privilege(current_user,'public','CREATE')
 AND NOT has_database_privilege(current_user,current_database(),'CREATE')
 AND NOT has_table_privilege(current_user,'goose_db_version','INSERT')
 AND NOT has_table_privilege(current_user,'goose_db_version','UPDATE')
 AND NOT has_table_privilege(current_user,'goose_db_version','DELETE')
 AND NOT has_table_privilege(current_user,'notification_email_candidate_state','DELETE')
 AND NOT has_table_privilege(current_user,'notification_email_candidate_state','TRUNCATE')
 AND has_table_privilege(current_user,'notification_email_candidate_state','SELECT')
 AND has_table_privilege(current_user,'notification_email_candidate_state','INSERT')
 AND has_table_privilege(current_user,'notification_email_candidate_state','UPDATE')`).Scan(&safe)
		if err != nil || !safe {
			t.Fatal("candidate runtime privileges exceed fixture boundary")
		}
	})
	t.Run("concurrent_claim_and_stale_owner", func(t *testing.T) {
		seeded := emailSQLSeed(t, ctx, owner)
		first := &EmailDeliveryCandidate{Primary: runtime, OwnerID: uuid.New()}
		second := &EmailDeliveryCandidate{Primary: runtime, OwnerID: uuid.New()}
		type result struct {
			f   entity.Fence
			err error
		}
		results := make(chan result, 2)
		var wg sync.WaitGroup
		for _, store := range []*EmailDeliveryCandidate{first, second} {
			wg.Add(1)
			go func(s *EmailDeliveryCandidate) {
				defer wg.Done()
				f, err := s.Claim(ctx, seeded.Binding.Fence.DeliveryID, seeded.Grant.AuthorizedAt)
				results <- result{f, err}
			}(store)
		}
		wg.Wait()
		close(results)
		wins := 0
		var winning entity.Fence
		for r := range results {
			if r.err == nil {
				wins++
				winning = r.f
			} else if !errors.Is(r.err, domain.ErrConflict) {
				t.Fatalf("claim returned unexpected error: %v", r.err)
			}
		}
		var attempts, budget int
		if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM delivery_attempts WHERE delivery_id=$1),retry_budget FROM channel_deliveries WHERE id=$1`, seeded.Binding.Fence.DeliveryID).Scan(&attempts, &budget); err != nil || wins != 1 || attempts != 1 || budget != 1 {
			t.Fatal("claim allocation/budget was not atomic")
		}
		stale := winning
		stale.Generation++
		if err := first.RenewCAS(ctx, stale, seeded.Grant.AuthorizedAt.Add(10*time.Second)); !errors.Is(err, domain.ErrStaleFence) {
			t.Fatalf("stale fence changed delivery: %v", err)
		}
	})
	for _, value := range []entity.Outcome{entity.RelayAccepted, entity.Indeterminate, entity.TransientNotAccepted} {
		t.Run(string(value), func(t *testing.T) {
			decision := emailSQLSeed(t, ctx, owner)
			store := &EmailDeliveryCandidate{Primary: runtime, OwnerID: decision.Binding.Fence.OwnerID}
			fence, err := store.Claim(ctx, decision.Binding.Fence.DeliveryID, decision.Grant.AuthorizedAt)
			if err != nil {
				t.Fatalf("claim: %v", err)
			}
			decision.Binding.Fence = fence
			if err = store.StoreDecisionCAS(ctx, fence, decision); err != nil {
				t.Fatalf("decision: %v", err)
			}
			if err = store.BeginLaunchCAS(ctx, fence, decision.Grant.AuthorizedAt); err != nil {
				t.Fatalf("launch: %v", err)
			}
			if err = store.BeginLaunchCAS(ctx, fence, decision.Grant.AuthorizedAt); !errors.Is(err, domain.ErrConflict) {
				t.Fatalf("second launch permission: %v", err)
			}
			evidence := entity.OutcomeEvidence{ID: uuid.New(), Binding: decision.Binding, GrantID: decision.Grant.ID, Outcome: value, RecordedAt: decision.Grant.AuthorizedAt.Add(time.Nanosecond)}
			if err = store.RecordOutcomeCAS(ctx, fence, evidence); err != nil {
				t.Fatalf("outcome: %v", err)
			}
			// Idempotent same evidence and primary recovery survive process/pool replacement.
			if err = store.RecordOutcomeCAS(ctx, fence, evidence); err != nil {
				t.Fatalf("identical replay: %v", err)
			}
			freshConfig := runtime.Config().Copy()
			freshConfig.MaxConns = 1
			freshConfig.MinConns = 0
			freshPool, err := pgxpool.NewWithConfig(ctx, freshConfig)
			if err != nil {
				t.Fatal("fresh primary recovery pool unavailable")
			}
			defer freshPool.Close()
			recoveredStore := &EmailDeliveryCandidate{Primary: freshPool, OwnerID: fence.OwnerID}
			state, err := recoveredStore.RecoverPrimary(ctx, fence)
			if err != nil || state.Outcome == nil || state.Outcome.ID != evidence.ID || !state.Outcome.RecordedAt.Equal(evidence.RecordedAt) || !state.Decision.Binding.StartsAt.Equal(decision.Binding.StartsAt) {
				t.Fatalf("exact primary evidence recovery: %v", err)
			}
			var scalar string
			var rows int
			if err = owner.QueryRow(ctx, `SELECT state,(SELECT count(*) FROM attempt_evidence WHERE attempt_id=$2) FROM channel_deliveries WHERE id=$1`, fence.DeliveryID, fence.AttemptID).Scan(&scalar, &rows); err != nil || scalar != string(value) || rows != 1 {
				t.Fatal("outcome/evidence/channel projection not committed together")
			}
			changed := evidence
			changed.ID = uuid.New()
			if err = store.RecordOutcomeCAS(ctx, fence, changed); !errors.Is(err, domain.ErrConflict) {
				t.Fatalf("immutable outcome replaced: %v", err)
			}
			var dbNow time.Time
			if err = owner.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&dbNow); err != nil {
				t.Fatal("owning database time unavailable")
			}
			retryAt := dbNow.Add(time.Second)
			err = store.ScheduleKnownSafeRetry(ctx, fence, retryAt)
			if value != entity.TransientNotAccepted {
				if !errors.Is(err, domain.ErrConflict) {
					t.Fatalf("unsafe automatic retry: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("safe retry coordination: %v", err)
			}
			if _, err = owner.Exec(ctx, `SELECT pg_sleep(GREATEST(EXTRACT(EPOCH FROM ($1::timestamptz-clock_timestamp())),0))`, retryAt.Add(time.Millisecond)); err != nil {
				t.Fatal("bounded fixture delay failed")
			}
			next, err := store.Claim(ctx, fence.DeliveryID, dbNow)
			if err != nil || next.AttemptID == fence.AttemptID || next.Generation != fence.Generation+1 {
				t.Fatalf("safe retry reused old intent: %v", err)
			}
			var predecessor uuid.UUID
			if err = owner.QueryRow(ctx, `SELECT predecessor_id FROM delivery_attempts WHERE id=$1`, next.AttemptID).Scan(&predecessor); err != nil || predecessor != fence.AttemptID {
				t.Fatal("retry lost exact predecessor")
			}
		})
	}
}

// Owning setup is separate from runtime operations; fixture-only owner cleanup
// removes rows after assertions. Nothing touches the active migration catalog.
func emailSQLSeed(t *testing.T, ctx context.Context, owner *pgxpool.Pool) entity.ReminderDecision {
	t.Helper()
	delivery, recipient, contest, reminder := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	var observed time.Time
	if err := owner.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&observed); err != nil {
		t.Fatal("fixture clock unavailable")
	}
	start := observed.Add(time.Minute)
	if _, err := owner.Exec(ctx, `INSERT INTO recipient_state(recipient_id) VALUES($1)`, recipient); err != nil {
		t.Fatal("fixture recipient seed failed")
	}
	if _, err := owner.Exec(ctx, `INSERT INTO channel_deliveries(id,recipient_id,channel,contest_id,schedule_revision,reminder_id,reminder_kind,starts_at,remind_at,expires_at,state,next_eligible_at,retry_budget)
 VALUES($1,$2,'email',$3,1,$4,'starting_soon_30m',$5,$5::timestamptz-interval '30 minutes',$5,'pending',$6,2)`, delivery, recipient, contest, reminder, start, observed); err != nil {
		t.Fatal("fixture delivery seed failed")
	}
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		for _, query := range []string{`DELETE FROM attempt_evidence WHERE attempt_id IN (SELECT id FROM delivery_attempts WHERE delivery_id=$1)`, `DELETE FROM notification_email_candidate_state WHERE attempt_id IN (SELECT id FROM delivery_attempts WHERE delivery_id=$1)`, `DELETE FROM delivery_attempts WHERE delivery_id=$1`, `DELETE FROM channel_deliveries WHERE id=$1`} {
			if _, err := owner.Exec(c, query, delivery); err != nil {
				t.Error("candidate fixture row cleanup failed")
			}
		}
		if _, err := owner.Exec(c, `DELETE FROM recipient_state WHERE recipient_id=$1`, recipient); err != nil {
			t.Error("candidate fixture recipient cleanup failed")
		}
	})
	binding := entity.ReminderBinding{Fence: entity.Fence{DeliveryID: delivery, OwnerID: uuid.New()}, ContestID: contest, ReminderID: reminder, RecipientID: recipient, ScheduleRevision: 1, Channel: entity.Email, Kind: entity.ThirtyMinute, StartsAt: start}
	return entity.ReminderDecision{Decision: entity.DecisionGranted, Category: entity.Eligible, Revision: 1, Binding: binding, ObservedAt: observed, Grant: &entity.Grant{ID: uuid.New(), AuthorizedAt: observed, StartsAt: start, NotAfter: observed.Add(30 * time.Second)}}
}
