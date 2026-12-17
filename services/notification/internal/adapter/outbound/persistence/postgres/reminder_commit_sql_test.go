package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// Called only by the registered isolated schema-five fixture. The grant is
// synthetic and the pending Inbox transaction has no commit path.
func verifyReminderRollbackSQL(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	var now time.Time
	if err := pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		t.Fatal(err)
	}
	fact, d := commitFixture(t, now.UTC())
	position := entity.Position{Topic: "astracode.contest.events", Partition: 117, Offset: 1}
	disposition := entity.Disposition{Position: position, Category: "completed", SeenAt: now, Digest: fact.Fact.Digest}
	if _, err := CommitReminderIntake(ctx, pool, fact, now, disposition, 2); err != nil {
		t.Fatal(err)
	}
	store := InAppAdmission{Pool: pool}
	f, fresh, err := store.AdmitFirst(ctx, fact, d.Binding.Fence.OwnerID)
	if err != nil || !fresh {
		t.Fatal("admission failed", err)
	}
	d.Binding.Fence = f
	if err = store.StoreDecisionCAS(ctx, f, d); err != nil {
		t.Fatal(err)
	}
	reader, err := NewInAppPrimaryReader(pool, fact, d)
	if err != nil {
		t.Fatal(err)
	}
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	w, err := reader.stageInApp(bounded, fact, f.OwnerID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		_ = w.tx.Rollback(cleanup)
	}()
	const check = `SELECT d.state,s.version,e.outcome,e.inbox_id IS NOT NULL,
 EXISTS(SELECT FROM public.inbox_items i WHERE i.delivery_id=d.id AND i.id=e.inbox_id
 AND i.attempt_id=e.attempt_id AND i.authorization_id=e.authorization_id)
 FROM public.channel_deliveries d JOIN public.recipient_state s USING(recipient_id)
 JOIN public.attempt_evidence e ON e.attempt_id=$2
 WHERE d.id=$1 AND e.authorization_id=$3 AND e.report_pending`
	verify := func(q rowQuerier, state string, version int64, winner bool) {
		t.Helper()
		var delivery, outcome string
		var revision int64
		var linked, present bool
		if err := q.QueryRow(ctx, check, f.DeliveryID, f.AttemptID, d.Grant.ID).Scan(&delivery, &revision, &outcome, &linked, &present); err != nil || delivery != state || outcome != state || revision != version || linked != winner || present != winner {
			t.Fatalf("inconsistent %s effect, revision or evidence: %v", state, err)
		}
	}
	verify(w.tx, "effect_committed", 1, true)
	if err = w.abortAndClose(ctx); err != nil {
		t.Fatal(err)
	}
	verify(pool, "effect_not_committed", 0, false)
	local, err := reader.RecoverPrimary(ctx, f)
	if err != nil || local.Outcome == nil || local.Outcome.Outcome != entity.EffectNotCommitted {
		t.Fatal("missing rollback closure", err)
	}
	verifyRestartReport(t, ctx, store, fact, local)
	var effects int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM public.inbox_items WHERE recipient_id=$1", fact.RecipientID).Scan(&effects); err != nil || effects != 0 {
		t.Fatal("rollback left an Inbox effect", err)
	}
	if next, err := reader.stageInApp(bounded, fact, f.OwnerID); next != nil || err != domain.ErrStaleFence {
		t.Fatal("terminal attempt reentered execution", err)
	}
	tag, err := pool.Exec(ctx, `UPDATE public.channel_deliveries SET next_eligible_at=expires_at
 WHERE recipient_id=$1 AND channel='email' AND state='pending' AND owner_id IS NULL
 AND fence=0 AND retry_budget=2 AND next_eligible_at=remind_at`, fact.RecipientID)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal("unexpected Email sibling", err)
	}
}

func commitFixture(t *testing.T, now time.Time) (reminder.LogicalReminder, entity.ReminderDecision) {
	t.Helper()
	fact, d := reminderRecoveryFixture(t)
	start := now.Add(45*time.Second + 789*time.Nanosecond)
	fact.StartsAt = start
	fact.ExpiresAt = start
	fact.RemindAt = start.Add(-30 * time.Minute)
	fact.Fact.OccurredAt = now
	d.Binding.StartsAt = start
	d.Binding.Fence.Generation = 1
	d.ObservedAt = now
	d.Grant.StartsAt = start
	d.Grant.AuthorizedAt = now
	d.Grant.NotAfter = now.Add(30 * time.Second)
	return fact, d
}
