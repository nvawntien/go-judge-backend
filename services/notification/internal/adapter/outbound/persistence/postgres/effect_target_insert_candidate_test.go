package postgres

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Source only until the exact unpromoted candidate is enrolled in a separately
// authorized disposable fixture. Tests never install schema or start resources.
func effectTargetCandidatePool(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	if os.Getenv("NOTIFICATION_EFFECT_TARGET_CANDIDATE_ALLOW") != "1" {
		t.Skip("unpromoted effect-target candidate requires separate fixture enrollment")
	}
	ctx, pool := invariantPool(t, false)
	return ctx, pool
}

type effectTargetCase struct{ target, user, event, contest, reminder uuid.UUID }

func seedEffectTargetCase(t *testing.T, ctx context.Context, pool *pgxpool.Pool) effectTargetCase {
	t.Helper()
	c := effectTargetCase{uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	addFact(ctx, t, tx, c.event)
	if _, err = tx.Exec(ctx, `INSERT INTO recipient_state(recipient_id) VALUES($1)`, c.user.String()); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c effectTargetCase) receipt(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO effect_receipts VALUES('astracode/problem-service',$1,$2,'in_app',$3)`, c.event.String(), c.user.String(), c.target.String())
	return err
}
func (c effectTargetCase) inbox(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,source,event_id,fact_recipient,effect_kind,content_kind,content_id,review_id) VALUES($1,$2,'precheck_failed',$3,now(),now(),'astracode/problem-service',$4,$2,'in_app','problem','1',$5)`, c.target.String(), c.user.String(), "guard-"+c.target.String(), c.event.String(), uuid.New().String())
	return err
}
func (c effectTargetCase) delivery(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO channel_deliveries(id,recipient_id,channel,contest_id,schedule_revision,reminder_id,reminder_kind,starts_at,remind_at,expires_at,state,next_eligible_at,retry_budget) VALUES($1,$2,'in_app',$3,1,$4,'starting_soon_30m',now()+interval '1 hour',now()+interval '30 minutes',now()+interval '1 hour','pending',now(),3)`, c.target.String(), c.user.String(), c.contest.String(), c.reminder.String())
	return err
}
func (c effectTargetCase) alias(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO reminder_fact_aliases VALUES('astracode/problem-service',$1,'in_app',$2,$3)`, c.event.String(), c.target.String(), c.user.String())
	return err
}
func targetSteps(t *testing.T, ctx context.Context, tx pgx.Tx, steps ...func(context.Context, pgx.Tx) error) {
	t.Helper()
	for _, step := range steps {
		if err := step(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
}
func targetCommit(t *testing.T, ctx context.Context, pool *pgxpool.Pool, steps ...func(context.Context, pgx.Tx) error) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	targetSteps(t, ctx, tx, steps...)
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestFoundationEffectTargetInsertCandidate(t *testing.T) {
	ctx, pool := effectTargetCandidatePool(t)
	for _, history := range []string{"inbox_then_delivery_alias", "delivery_alias_receipt_then_inbox", "preexisting_delivery_then_inbox_then_alias"} {
		t.Run(history, func(t *testing.T) {
			c := seedEffectTargetCase(t, ctx, pool)
			var later []func(context.Context, pgx.Tx) error
			switch history {
			case "inbox_then_delivery_alias":
				targetCommit(t, ctx, pool, c.receipt, c.inbox)
				later = []func(context.Context, pgx.Tx) error{c.delivery, c.alias}
			case "delivery_alias_receipt_then_inbox":
				targetCommit(t, ctx, pool, c.delivery, c.alias, c.receipt)
				later = []func(context.Context, pgx.Tx) error{c.inbox}
			default:
				targetCommit(t, ctx, pool, c.delivery)
				targetCommit(t, ctx, pool, c.receipt, c.inbox)
				later = []func(context.Context, pgx.Tx) error{c.alias}
			}
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer rollback(tx)
			targetSteps(t, ctx, tx, later...)
			expectSQL(t, tx.Commit(ctx), "23514")
		})
	}
	for _, order := range []string{"receipt_inbox", "delivery_alias_receipt", "delivery_receipt_alias", "receipt_delivery_alias"} {
		t.Run("valid_deferred_"+order, func(t *testing.T) {
			c := seedEffectTargetCase(t, ctx, pool)
			switch order {
			case "receipt_inbox":
				targetCommit(t, ctx, pool, c.receipt, c.inbox)
			case "delivery_alias_receipt":
				targetCommit(t, ctx, pool, c.delivery, c.alias, c.receipt)
			case "delivery_receipt_alias":
				targetCommit(t, ctx, pool, c.delivery, c.receipt, c.alias)
			case "receipt_delivery_alias":
				targetCommit(t, ctx, pool, c.receipt, c.delivery, c.alias)
			}
		})
	}
	t.Run("same_uuid_different_recipient_is_not_global_uniqueness", func(t *testing.T) {
		c := seedEffectTargetCase(t, ctx, pool)
		targetCommit(t, ctx, pool, c.receipt, c.inbox)
		other := seedEffectTargetCase(t, ctx, pool)
		other.target = c.target
		targetCommit(t, ctx, pool, other.delivery, other.alias, other.receipt)
	})
}

func TestFoundationEffectTargetInsertConcurrencyCandidate(t *testing.T) {
	ctx, pool := effectTargetCandidatePool(t)
	_, monitor := invariantPool(t, true)
	for _, isolation := range []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable} {
		for _, preexisting := range []bool{false, true} {
			for _, winner := range []string{"receipt_inbox", "delivery_alias"} {
				t.Run(fmt.Sprintf("%s/preexisting_guard_%t/%s_first", isolation, preexisting, winner), func(t *testing.T) {
					// Commit common parents first, so an FK lock does not masquerade as guard serialization.
					c := seedEffectTargetCase(t, ctx, pool)
					if preexisting {
						if _, err := monitor.Exec(ctx, `INSERT INTO public.notification_effect_target_guards(target_id) VALUES($1)`, c.target.String()); err != nil {
							t.Fatal(err)
						}
					}
					first, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: isolation})
					if err != nil {
						t.Fatal(err)
					}
					defer rollback(first)
					second, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: isolation})
					if err != nil {
						t.Fatal(err)
					}
					defer rollback(second)
					if _, err = second.Exec(ctx, `SET LOCAL lock_timeout='10s'; SET LOCAL statement_timeout='15s'`); err != nil {
						t.Fatal(err)
					}
					// Establish the losing RR/Serializable snapshot before the winning write.
					var ignored int
					if err = second.QueryRow(ctx, `SELECT count(*) FROM public.effect_receipts WHERE target_id=$1`, c.target.String()).Scan(&ignored); err != nil {
						t.Fatal(err)
					}
					var secondPID uint32
					if err = second.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&secondPID); err != nil {
						t.Fatal(err)
					}
					firstSteps := []func(context.Context, pgx.Tx) error{c.receipt, c.inbox}
					secondSteps := []func(context.Context, pgx.Tx) error{c.delivery, c.alias}
					if winner == "delivery_alias" {
						firstSteps, secondSteps = secondSteps, firstSteps
					}
					targetSteps(t, ctx, first, firstSteps...)
					done := make(chan error, 1)
					joined := false
					defer func() {
						if !joined {
							// Release the winner and join before either connection is reused,
							// including assertion/monitor failures while the loser is blocked.
							rollback(first)
							<-done
						}
					}()
					go func() {
						for _, step := range secondSteps {
							if e := step(ctx, second); e != nil {
								done <- e
								return
							}
						}
						done <- second.Commit(ctx)
					}()
					// Prove the contender actually waits for the winning transaction, not just timing.
					waitCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
					defer cancel()
					for {
						var blocked bool
						if err = monitor.QueryRow(waitCtx, `SELECT $1::int=ANY(pg_blocking_pids($2::int))`, first.Conn().PgConn().PID(), secondPID).Scan(&blocked); err != nil {
							t.Fatal(err)
						}
						if blocked {
							break
						}
						select {
						case e := <-done:
							joined = true
							t.Fatalf("contender did not block on target guard: %v", e)
						default:
						}
						time.Sleep(5 * time.Millisecond)
					}
					if err = first.Commit(ctx); err != nil {
						t.Fatal(err)
					}
					select {
					case err = <-done:
						joined = true
						if isolation == pgx.ReadCommitted {
							expectSQL(t, err, "23514")
						} else {
							expectSQL(t, err, "40001")
						}
					case <-ctx.Done():
						t.Fatal("contender did not terminate")
					}
					// No ambiguity escaped: receipt origin is whichever valid writer won.
					var matches int
					if err = monitor.QueryRow(ctx, `SELECT (SELECT count(*) FROM public.inbox_items WHERE id=$1)+(SELECT count(*) FROM public.channel_deliveries d JOIN public.reminder_fact_aliases a ON a.delivery_id=d.id AND a.recipient_id=d.recipient_id AND a.channel=d.channel WHERE d.id=$1 AND a.event_id=$2)`, c.target.String(), c.event.String()).Scan(&matches); err != nil || matches != 1 {
						t.Fatalf("ambiguous committed target: matches=%d err=%v", matches, err)
					}
				})
			}
		}
	}
}

func TestFoundationEffectTargetGuardPermissionsCandidate(t *testing.T) {
	ctx, pool := effectTargetCandidatePool(t)
	for _, query := range []string{
		`SELECT * FROM public.notification_effect_target_guards`,
		`INSERT INTO public.notification_effect_target_guards VALUES('00000000-0000-0000-0000-000000000001',false)`,
		`UPDATE public.notification_effect_target_guards SET changed=NOT changed`,
		`DELETE FROM public.notification_effect_target_guards`,
		`TRUNCATE public.notification_effect_target_guards`,
		`SELECT public.notification_serialize_effect_targets()`,
	} {
		_, err := pool.Exec(ctx, query)
		expectSQL(t, err, "42501")
	}
	var definer, pinned, sameOwner bool
	if err := pool.QueryRow(ctx, `SELECT p.prosecdef, 'search_path=pg_catalog, pg_temp'=ANY(p.proconfig), p.proowner=c.relowner FROM pg_proc p JOIN pg_class c ON c.oid='public.notification_effect_target_guards'::regclass WHERE p.oid='public.notification_serialize_effect_targets()'::regprocedure`).Scan(&definer, &pinned, &sameOwner); err != nil || !definer || !pinned || !sameOwner {
		t.Fatal("guard helper owner/search_path/definer differs")
	}
}
