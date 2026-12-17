package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func invariantPool(t *testing.T, owner bool) (context.Context, *pgxpool.Pool) {
	t.Helper()
	if os.Getenv("NOTIFICATION_TEST_PORT") == "" {
		t.Skip("separate owning fixture authorization required")
	}
	port, err := strconv.Atoi(os.Getenv("NOTIFICATION_TEST_PORT"))
	if err != nil || port < 1 || port > 65535 || os.Getenv("NOTIFICATION_FIXTURE_ALLOW") != "1" || os.Getenv("NOTIFICATION_TEST_SOURCE") == "" {
		t.Fatal("invalid fixture enrollment")
	}
	user, pw := "notification_app", os.Getenv("NOTIFICATION_TEST_PASSWORD")
	if owner {
		user = "postgres"
		pw = os.Getenv("NOTIFICATION_TEST_OWNER_PASSWORD")
	}
	if pw == "" {
		t.Fatal("fixture-only credentials missing")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, fmt.Sprintf("host=127.0.0.1 port=%d user=%s password=%s dbname=notification_db sslmode=disable", port, user, pw))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var marker string
	err = pool.QueryRow(ctx, `SELECT shobj_description(oid,'pg_database') FROM pg_database WHERE datname=current_database()`).Scan(&marker)
	if err != nil || marker != "AstraCode disposable Notification fixture:"+os.Getenv("NOTIFICATION_TEST_SOURCE") {
		t.Fatal("not an enrolled owning fixture")
	}
	return ctx, pool
}

type bindingFixture struct {
	delivery, user, contest, reminder, attempt, auth uuid.UUID
	start, authorized, until                         time.Time
}

func newBindingFixture(ctx context.Context, t *testing.T, tx pgx.Tx, channel string) bindingFixture {
	t.Helper()
	b := bindingFixture{delivery: uuid.New(), user: uuid.New(), contest: uuid.New(), reminder: uuid.New(), attempt: uuid.New(), auth: uuid.New()}
	b.authorized = time.Now().UTC().Truncate(time.Microsecond)
	b.start = b.authorized.Add(time.Hour)
	b.until = b.authorized.Add(30 * time.Second)
	_, err := tx.Exec(ctx, `INSERT INTO recipient_state(recipient_id) VALUES($1);`, b.user.String())
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO channel_deliveries(id,recipient_id,channel,contest_id,schedule_revision,reminder_id,reminder_kind,starts_at,remind_at,expires_at,state,next_eligible_at,retry_budget) VALUES($1,$2,$3,$4,1,$5,'starting_soon_30m',$6,$7,$6,'pending',$8,3)`, b.delivery.String(), b.user.String(), channel, b.contest.String(), b.reminder.String(), b.start, b.start.Add(-30*time.Minute), b.authorized)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func insertAttempt(ctx context.Context, tx pgx.Tx, b bindingFixture, channel string, decision, revision, authID, authorized, until, launch any) error {
	_, err := tx.Exec(ctx, `INSERT INTO delivery_attempts(id,delivery_id,recipient_id,channel,ordinal,worker_fence,owner_id,decision,decision_revision,authorization_id,authorized_at,starts_at,not_after,launch_intent_at) VALUES($1,$2,$3,$4,1,1,$5,$6,$7,$8,$9,$10,$11,$12)`, b.attempt.String(), b.delivery.String(), b.user.String(), channel, uuid.New().String(), decision, revision, authID, authorized, b.start, until, launch)
	return err
}
func expectSQL(t *testing.T, err error, codes ...string) {
	t.Helper()
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		t.Fatalf("expected SQL invariant failure, got %v", err)
	}
	for _, code := range codes {
		if pg.Code == code {
			return
		}
	}
	t.Fatalf("wrong SQLSTATE: %s (want %v)", pg.Code, codes)
}
func rollbackCase(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx)) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	fn(tx)
}

func TestFoundationInvariantBindings(t *testing.T) {
	ctx, pool := invariantPool(t, false)
	t.Run("valid_unresolved_deferred_denied_sealed_and_granted", func(t *testing.T) {
		for _, decision := range []string{"", "deferred_no_grant", "denied_ineligible", "closed_no_grant", "granted"} {
			t.Run(decision, func(t *testing.T) {
				rollbackCase(t, ctx, pool, func(tx pgx.Tx) {
					b := newBindingFixture(ctx, t, tx, "email")
					var d, r, a, at, until any
					if decision != "" {
						d = decision
						r = int64(1)
					}
					if decision == "granted" {
						a = b.auth.String()
						at = b.authorized
						until = b.until
					}
					if err := insertAttempt(ctx, tx, b, "email", d, r, a, at, until, nil); err != nil {
						t.Fatal(err)
					}
					if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
						t.Fatal(err)
					}
				})
			})
		}
	})
	t.Run("null_and_partial_grants", func(t *testing.T) {
		for _, name := range []string{"null_decision_full_grant", "null_decision_launch", "deferred_authorized_at", "denied_full_grant", "granted_null_id", "granted_null_time", "granted_null_deadline", "launch_at_exclusive_deadline"} {
			t.Run(name, func(t *testing.T) {
				rollbackCase(t, ctx, pool, func(tx pgx.Tx) {
					b := newBindingFixture(ctx, t, tx, "email")
					var d, r, a, at, until, launch any = "granted", int64(1), b.auth.String(), b.authorized, b.until, nil
					switch name {
					case "null_decision_full_grant":
						d = nil
						r = nil
					case "null_decision_launch":
						d = nil
						r = nil
						a = nil
						at = nil
						until = nil
						launch = b.authorized
					case "deferred_authorized_at":
						d = "deferred_no_grant"
						a = nil
						until = nil
					case "denied_full_grant":
						d = "denied_ineligible"
					case "granted_null_id":
						a = nil
					case "granted_null_time":
						at = nil
					case "granted_null_deadline":
						until = nil
					case "launch_at_exclusive_deadline":
						launch = b.until
					}
					expectSQL(t, insertAttempt(ctx, tx, b, "email", d, r, a, at, until, launch), "23514")
				})
			})
		}
	})
	t.Run("attempt_start_bound_to_delivery", func(t *testing.T) {
		rollbackCase(t, ctx, pool, func(tx pgx.Tx) {
			b := newBindingFixture(ctx, t, tx, "email")
			b.start = b.start.Add(time.Hour)
			expectSQL(t, insertAttempt(ctx, tx, b, "email", "granted", 1, b.auth.String(), b.authorized, b.until, nil), "23503")
		})
	})
	t.Run("outcome_requires_actual_grant_and_revision", func(t *testing.T) {
		for _, name := range []string{"valid_not_started", "valid_relay_accepted", "null_grant", "different_grant", "wrong_revision", "wrong_channel", "no_grant_assessment", "no_grant_null_outcome"} {
			t.Run(name, func(t *testing.T) {
				rollbackCase(t, ctx, pool, func(tx pgx.Tx) {
					b := newBindingFixture(ctx, t, tx, "email")
					decision := "granted"
					var a, at, until any = b.auth.String(), b.authorized, b.until
					if name == "no_grant_assessment" || name == "no_grant_null_outcome" {
						decision = "deferred_no_grant"
						a = nil
						at = nil
						until = nil
					}
					if err := insertAttempt(ctx, tx, b, "email", decision, 1, a, at, until, nil); err != nil {
						t.Fatal(err)
					}
					channel, outcome, revision := "email", "not_started", 1
					var grant any = b.auth.String()
					switch name {
					case "valid_relay_accepted":
						outcome = "relay_accepted"
					case "null_grant", "no_grant_null_outcome":
						grant = nil
					case "different_grant", "no_grant_assessment":
						grant = uuid.New().String()
					case "wrong_revision":
						revision = 2
					case "wrong_channel":
						channel = "in_app"
					}
					_, err := tx.Exec(ctx, `INSERT INTO attempt_evidence(id,attempt_id,channel,decision_revision,authorization_id,outcome,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, uuid.New().String(), b.attempt.String(), channel, revision, grant, outcome, b.authorized)
					if name == "valid_not_started" || name == "valid_relay_accepted" {
						if err != nil {
							t.Fatal(err)
						}
					} else {
						expectSQL(t, err, "23502", "23503")
					}
				})
			})
		}
	})
	t.Run("in_app_winning_attempt_atomic_pair", func(t *testing.T) {
		for _, name := range []string{"valid_deferred_pair", "missing_inbox", "wrong_winner", "no_grant_inbox"} {
			t.Run(name, func(t *testing.T) {
				rollbackCase(t, ctx, pool, func(tx pgx.Tx) {
					b := newBindingFixture(ctx, t, tx, "in_app")
					if err := insertAttempt(ctx, tx, b, "in_app", "granted", 1, b.auth.String(), b.authorized, b.until, nil); err != nil {
						t.Fatal(err)
					}
					inbox := uuid.New()
					var inboxID any = inbox.String()
					if name == "missing_inbox" {
						inboxID = nil
					}
					_, err := tx.Exec(ctx, `INSERT INTO attempt_evidence(id,attempt_id,channel,decision_revision,authorization_id,outcome,recorded_at,inbox_id) VALUES($1,$2,'in_app',1,$3,'effect_committed',$4,$5)`, uuid.New().String(), b.attempt.String(), b.auth.String(), b.authorized, inboxID)
					if name == "missing_inbox" {
						expectSQL(t, err, "23514")
						return
					}
					if err != nil {
						t.Fatal(err)
					}
					var attemptID, grantID any = b.attempt.String(), b.auth.String()
					if name == "wrong_winner" {
						attemptID = uuid.New().String()
					}
					if name == "no_grant_inbox" {
						grantID = nil
					}
					_, err = tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,delivery_id,delivery_channel,contest_id,schedule_revision,starts_at,attempt_id,authorization_id) VALUES($1,$2,'contest_starting_soon',$3,$4,$4,$5,'in_app',$6,1,$7,$8,$9)`, inbox.String(), b.user.String(), inbox.String(), b.authorized, b.delivery.String(), b.contest.String(), b.start, attemptID, grantID)
					if name == "wrong_winner" {
						expectSQL(t, err, "23503")
						return
					}
					if name == "no_grant_inbox" {
						expectSQL(t, err, "23514")
						return
					}
					if err != nil {
						t.Fatal(err)
					}
					if _, err = tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
						t.Fatal(err)
					}
				})
			})
		}
	})
}

func addFact(ctx context.Context, t *testing.T, tx pgx.Tx, id uuid.UUID) {
	t.Helper()
	_, err := tx.Exec(ctx, `INSERT INTO event_receipts(source,event_id,event_type,subject,known_digest,occurred_at,received_at) VALUES('astracode/problem-service',$1,'synthetic','1',$2,now(),now())`, id.String(), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
}
func addFactInbox(ctx context.Context, t *testing.T, tx pgx.Tx, user, event, inbox uuid.UUID) {
	t.Helper()
	_, err := tx.Exec(ctx, `INSERT INTO effect_receipts VALUES('astracode/problem-service',$1,$2,'in_app',$3)`, event.String(), user.String(), inbox.String())
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,source,event_id,fact_recipient,effect_kind,content_kind,content_id,review_id) VALUES($1,$2,'precheck_failed',$3,now(),now(),'astracode/problem-service',$4,$2,'in_app','problem','1',$5)`, inbox.String(), user.String(), inbox.String(), event.String(), uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
}
func TestFoundationEffectOrigins(t *testing.T) {
	ctx, pool := invariantPool(t, true)
	for _, name := range []string{"valid_fact_inbox", "unrelated_fact", "wrong_channel", "deleted_inbox", "unrelated_delivery", "valid_deferred_alias", "deleted_alias", "digest_as_fact_target"} {
		t.Run(name, func(t *testing.T) {
			rollbackCase(t, ctx, pool, func(tx pgx.Tx) {
				b := newBindingFixture(ctx, t, tx, "in_app")
				a, event := uuid.New(), uuid.New()
				addFact(ctx, t, tx, a)
				addFact(ctx, t, tx, event)
				inbox := uuid.New()
				switch name {
				case "valid_fact_inbox", "deleted_inbox":
					addFactInbox(ctx, t, tx, b.user, event, inbox)
					if name == "deleted_inbox" {
						if _, err := tx.Exec(ctx, `DELETE FROM inbox_items WHERE id=$1`, inbox.String()); err != nil {
							t.Fatal(err)
						}
					}
				case "unrelated_fact", "wrong_channel":
					addFactInbox(ctx, t, tx, b.user, a, inbox)
					channel := "in_app"
					if name == "wrong_channel" {
						channel = "email"
					}
					if _, err := tx.Exec(ctx, `INSERT INTO effect_receipts VALUES('astracode/problem-service',$1,$2,$3,$4)`, event.String(), b.user.String(), channel, inbox.String()); err != nil {
						t.Fatal(err)
					}
				case "unrelated_delivery", "valid_deferred_alias", "deleted_alias":
					if _, err := tx.Exec(ctx, `INSERT INTO effect_receipts VALUES('astracode/problem-service',$1,$2,'in_app',$3)`, event.String(), b.user.String(), b.delivery.String()); err != nil {
						t.Fatal(err)
					}
					if name != "unrelated_delivery" {
						if _, err := tx.Exec(ctx, `INSERT INTO reminder_fact_aliases VALUES('astracode/problem-service',$1,'in_app',$2,$3)`, event.String(), b.delivery.String(), b.user.String()); err != nil {
							t.Fatal(err)
						}
					}
					if name == "deleted_alias" {
						if _, err := tx.Exec(ctx, `DELETE FROM reminder_fact_aliases WHERE event_id=$1`, event.String()); err != nil {
							t.Fatal(err)
						}
					}
				case "digest_as_fact_target":
					batch := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
					if _, err := tx.Exec(ctx, `INSERT INTO digest_batches(batch_date,due_at,cutoff_at,problem_snapshot,directory_snapshot,problem_count,quiz_count,status) VALUES($1,'2026-12-06T02:00:00Z','2026-12-06T02:15:00Z',$2,$3,1,0,'snapshots_complete')`, batch, uuid.New().String(), uuid.New().String()); err != nil {
						t.Fatal(err)
					}
					if _, err := tx.Exec(ctx, `INSERT INTO digest_recipients VALUES($1,$2,$3,'committed')`, batch, b.user.String(), inbox.String()); err != nil {
						t.Fatal(err)
					}
					if _, err := tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,batch_date,digest_recipient,problem_count,quiz_count) VALUES($1,$2,'moderator_digest',$3,now(),now(),$4,$2,1,0)`, inbox.String(), b.user.String(), inbox.String(), batch); err != nil {
						t.Fatal(err)
					}
					if _, err := tx.Exec(ctx, `INSERT INTO effect_receipts VALUES('astracode/problem-service',$1,$2,'in_app',$3)`, event.String(), b.user.String(), inbox.String()); err != nil {
						t.Fatal(err)
					}
				}
				_, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`)
				if name == "valid_fact_inbox" || name == "valid_deferred_alias" {
					if err != nil {
						t.Fatal(err)
					}
				} else {
					expectSQL(t, err, "23514")
				}
			})
		})
	}
}
