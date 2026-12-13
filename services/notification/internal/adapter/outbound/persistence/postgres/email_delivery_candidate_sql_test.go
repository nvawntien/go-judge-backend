package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// TestEmailCandidateSQLPostLockDeadline is compiled with normal unit checks but
// executes only inside a separately authorized, source-pinned owning candidate
// window. No runner, container, DDL, migration or remote resource is started here.
// The existing supervisor must first enroll the candidate table and this exact
// group under its own authorization; no current fixture window includes this test.
func TestEmailCandidateSQLPostLockDeadline(t *testing.T) {
	if os.Getenv("NOTIFICATION_EMAIL_CANDIDATE_ALLOW") != "1" {
		t.Skip("separately authorized email candidate SQL window required")
	}
	ctx, pool := invariantPool(t, true)
	var table *string
	if err := pool.QueryRow(ctx, `SELECT to_regclass('notification_email_candidate_state')::text`).Scan(&table); err != nil || table == nil {
		t.Fatal("owning candidate SQL enrollment is missing")
	}
	for _, operation := range []string{"claim", "launch"} {
		t.Run(operation, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			fence := entity.Fence{DeliveryID: uuid.New(), AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 1}
			recipient, contest, reminder := uuid.New(), uuid.New(), uuid.New()
			var now, expiry time.Time
			if err := pool.QueryRow(ctx, `SELECT clock_timestamp(),clock_timestamp()+interval '5 seconds'`).Scan(&now, &expiry); err != nil {
				t.Fatal("fixture clock unavailable")
			}
			state := "pending"
			var owner *uuid.UUID
			var lease *time.Time
			generation := int64(0)
			if operation == "launch" {
				state = "claimed"
				owner = &fence.OwnerID
				lease = &expiry
				generation = fence.Generation
			}
			if _, err := pool.Exec(ctx, `INSERT INTO recipient_state(recipient_id) VALUES($1)`, recipient); err != nil {
				t.Fatal("fixture recipient seed failed")
			}
			t.Cleanup(func() {
				cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				for _, query := range []string{`DELETE FROM notification_email_candidate_state WHERE attempt_id IN (SELECT id FROM delivery_attempts WHERE delivery_id=$1)`, `DELETE FROM delivery_attempts WHERE delivery_id=$1`, `DELETE FROM channel_deliveries WHERE id=$1`} {
					if _, err := pool.Exec(cleanup, query, fence.DeliveryID); err != nil {
						t.Error("fixture row cleanup failed")
					}
				}
				if _, err := pool.Exec(cleanup, `DELETE FROM recipient_state WHERE recipient_id=$1`, recipient); err != nil {
					t.Error("fixture recipient cleanup failed")
				}
			})
			_, err := pool.Exec(ctx, `INSERT INTO channel_deliveries(id,recipient_id,channel,contest_id,schedule_revision,reminder_id,reminder_kind,
 starts_at,remind_at,expires_at,state,next_eligible_at,retry_budget,fence,owner_id,lease_until)
 VALUES($1,$2,'email',$3,1,$4,'starting_soon_30m',$5,$5::timestamptz-interval '30 minutes',$5,$6,$7,2,$8,$9,$10)`,
				fence.DeliveryID, recipient, contest, reminder, expiry, state, now, generation, owner, lease)
			if err != nil {
				t.Fatal("fixture delivery seed failed")
			}

			if operation == "launch" {
				binding := entity.ReminderBinding{Fence: fence, RecipientID: recipient, ContestID: contest, ReminderID: reminder, ScheduleRevision: 1, Channel: entity.Email, Kind: entity.ThirtyMinute, StartsAt: expiry}
				decision := entity.ReminderDecision{Decision: entity.DecisionGranted, Category: entity.Eligible, Revision: 1, Binding: binding, ObservedAt: now, Grant: &entity.Grant{ID: uuid.New(), AuthorizedAt: now, StartsAt: expiry, NotAfter: expiry}}
				raw, err := json.Marshal(decision)
				if err != nil {
					t.Fatal("fixture decision encoding failed")
				}
				if _, err = pool.Exec(ctx, `INSERT INTO delivery_attempts(id,delivery_id,recipient_id,channel,ordinal,worker_fence,owner_id,decision,decision_revision,authorization_id,authorized_at,starts_at,not_after)
 VALUES($1,$2,$3,'email',1,1,$4,'granted',1,$5,$6,$7,$7)`, fence.AttemptID, fence.DeliveryID, recipient, fence.OwnerID, decision.Grant.ID, now, expiry); err != nil {
					t.Fatal("fixture attempt seed failed")
				}
				if _, err = pool.Exec(ctx, `INSERT INTO notification_email_candidate_state(attempt_id,decision) VALUES($1,$2::jsonb)`, fence.AttemptID, string(raw)); err != nil {
					t.Fatal("fixture evidence seed failed")
				}
			}
			blocker, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal("fixture blocker unavailable")
			}
			defer emailRollback(blocker)
			if _, err = blocker.Exec(ctx, `SELECT id FROM channel_deliveries WHERE id=$1 FOR UPDATE`, fence.DeliveryID); err != nil {
				t.Fatal("fixture owning lock failed")
			}
			cfg := pool.Config().Copy()
			name := "email-candidate-lock-" + uuid.NewString()
			cfg.ConnConfig.RuntimeParams["application_name"] = name
			cfg.MaxConns = 1
			worker, err := pgxpool.NewWithConfig(ctx, cfg)
			if err != nil {
				t.Fatal("fixture worker pool failed")
			}
			defer func() { cancel(); emailRollback(blocker); worker.Close() }()
			store := &EmailDeliveryCandidate{Primary: worker, OwnerID: fence.OwnerID}
			completed := make(chan error, 1)
			go func() {
				if operation == "claim" {
					_, err := store.Claim(ctx, fence.DeliveryID, now)
					completed <- err
				} else {
					completed <- store.BeginLaunchCAS(ctx, fence, now)
				}
			}()
			// Observe actual PostgreSQL lock waiting, rather than guessing with a sleep.
			ticker := time.NewTicker(2 * time.Millisecond)
			defer ticker.Stop()
			for {
				var waiting bool
				if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE application_name=$1 AND wait_event_type='Lock')`, name).Scan(&waiting); err != nil {
					t.Fatal("fixture lock observation failed")
				}
				if waiting {
					break
				}
				select {
				case result := <-completed:
					t.Fatalf("admission did not wait for owning lock: %v", result)
				case <-ctx.Done():
					t.Fatal("fixture lock wait was not observed")
				case <-ticker.C:
				}
			}
			var before time.Time
			if err = pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&before); err != nil || !before.Before(expiry) {
				t.Fatal("fixture did not establish pre-expiry lock wait")
			}
			// Hold the lock until the actual owning database clock reaches the deadline.
			if _, err = blocker.Exec(ctx, `SELECT pg_sleep(GREATEST(EXTRACT(EPOCH FROM ($1::timestamptz-clock_timestamp())),0))`, expiry.Add(time.Millisecond)); err != nil {
				t.Fatal("fixture deadline wait failed")
			}
			if err = blocker.Commit(ctx); err != nil {
				t.Fatal("fixture blocker release failed")
			}
			var result error
			select {
			case result = <-completed:
			case <-ctx.Done():
				t.Fatal("fixture worker did not join")
			}
			expected := domain.ErrDeadline
			if operation == "claim" {
				expected = domain.ErrConflict
			}
			if !errors.Is(result, expected) {
				t.Fatalf("post-lock %s admitted after expiry: %v", operation, result)
			}
			var count int
			query := `SELECT count(*) FROM delivery_attempts WHERE delivery_id=$1`
			if operation == "launch" {
				query = `SELECT count(*) FROM delivery_attempts WHERE delivery_id=$1 AND launch_intent_at IS NOT NULL`
			}
			if err = pool.QueryRow(ctx, query, fence.DeliveryID).Scan(&count); err != nil || count != 0 {
				t.Fatal("expired admission mutated attempt/intent")
			}
		})
	}
}
