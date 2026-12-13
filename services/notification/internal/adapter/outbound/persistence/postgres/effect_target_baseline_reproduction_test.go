package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BUG_REPRODUCTION only: successful execution demonstrates the frozen schema2
// defect, never repair acceptance. Committed synthetic ambiguous rows are left
// for the separately enrolled owner-run migration rejection/rollback check.
func TestFoundationEffectTargetBaselineAmbiguityReproduction(t *testing.T) {
	if os.Getenv("NOTIFICATION_EFFECT_TARGET_BASELINE_ALLOW") != "1" {
		t.Skip("baseline ambiguity reproduction requires explicit separate fixture enrollment")
	}
	ctx, pool := invariantPool(t, false)
	var version int
	var applied, guardAbsent bool
	var role string
	if err := pool.QueryRow(ctx, `SELECT version_id,is_applied FROM public.goose_db_version ORDER BY id DESC LIMIT 1`).Scan(&version, &applied); err != nil || version != 2 || !applied {
		t.Fatal("BUG_REPRODUCTION requires the exact applied frozen schema2 baseline")
	}
	if err := pool.QueryRow(ctx, `SELECT current_user,to_regclass('public.notification_effect_target_guards') IS NULL`).Scan(&role, &guardAbsent); err != nil || role != "notification_app" || !guardAbsent {
		t.Fatal("BUG_REPRODUCTION requires the enrolled runtime role and no repair guard")
	}
	for _, history := range []string{"receipt_inbox_then_delivery_alias", "delivery_alias_receipt_then_inbox"} {
		t.Run(history, func(t *testing.T) {
			c := effectTargetCase{uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()}
			baselineReproductionCommit(t, ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO event_receipts(source,event_id,event_type,subject,known_digest,occurred_at,received_at) VALUES('astracode/problem-service',$1,'synthetic','1',$2,now(),now())`, c.event.String(), make([]byte, 32))
				if err != nil {
					return err
				}
				_, err = tx.Exec(ctx, `INSERT INTO recipient_state(recipient_id) VALUES($1)`, c.user.String())
				return err
			})
			if history == "receipt_inbox_then_delivery_alias" {
				baselineReproductionCommit(t, ctx, pool, c.receipt, c.inbox)
				baselineReproductionCommit(t, ctx, pool, c.delivery, c.alias)
			} else {
				baselineReproductionCommit(t, ctx, pool, c.delivery, c.alias, c.receipt)
				baselineReproductionCommit(t, ctx, pool, c.inbox)
			}
			var matches int
			if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM public.inbox_items i WHERE i.id=$1 AND i.recipient_id=$2
  AND i.source='astracode/problem-service' AND i.event_id=$3 AND i.fact_recipient=$2
  AND i.effect_kind='in_app' AND i.batch_date IS NULL AND i.delivery_id IS NULL)
 + (SELECT count(*) FROM public.channel_deliveries d JOIN public.reminder_fact_aliases a
  ON a.delivery_id=d.id AND a.recipient_id=d.recipient_id AND a.channel=d.channel
  WHERE d.id=$1 AND d.recipient_id=$2 AND d.channel='in_app'
  AND a.source='astracode/problem-service' AND a.event_id=$3 AND a.recipient_id=$2 AND a.channel='in_app')`, c.target.String(), c.user.String(), c.event.String()).Scan(&matches); err != nil || matches != 2 {
				t.Fatal("BUG_REPRODUCTION expected exactly two committed matching target origins")
			}
			t.Log("BUG_REPRODUCTION: frozen schema2 accepted two matching target origins; synthetic rows retained for owner migration-rejection check")
		})
	}
}

func baselineReproductionCommit(t *testing.T, ctx context.Context, pool *pgxpool.Pool, steps ...func(context.Context, pgx.Tx) error) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal("BUG_REPRODUCTION could not begin enrolled runtime transaction")
	}
	defer rollback(tx)
	for _, step := range steps {
		if err := step(ctx, tx); err != nil {
			// Do not print dependency errors, UUIDs or synthetic row contents.
			t.Fatal("BUG_REPRODUCTION frozen baseline write was unexpectedly rejected")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal("BUG_REPRODUCTION frozen baseline commit was unexpectedly rejected")
	}
}
