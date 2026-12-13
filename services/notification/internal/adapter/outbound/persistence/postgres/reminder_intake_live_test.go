package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

func TestReminderIntakeExactAliasesSQL(t *testing.T) {
	ctx, pool := invariantPool(t, false)
	if err := verifySchemaVersion(ctx, pool, 5); err != nil {
		t.Fatal("official Delivery schema 5 and its fixture role are required", err)
	}
	start := time.Date(2000, 6, 1, 12, 0, 0, 123456789, time.UTC)
	contest, recipient := uuid.New(), uuid.New()
	makeReminder := func(event uuid.UUID, starts time.Time) reminder.LogicalReminder {
		return reminder.LogicalReminder{
			Fact: entity.Fact{ID: event, Source: "astracode/contest-service", Subject: contest.String(),
				Type: "astracode.contest.starting-soon.v1", Digest: [32]byte{1}, OccurredAt: starts.Add(-time.Minute)},
			ReminderID: uuid.NewSHA1(contest, []byte("reminder")), ContestID: contest, RecipientID: recipient,
			ScheduleRevision: 9, StartsAt: starts, RemindAt: starts.Add(-30 * time.Minute), ExpiresAt: starts,
		}
	}
	first, alias, conflict := makeReminder(uuid.New(), start), makeReminder(uuid.New(), start), makeReminder(uuid.New(), start.Add(time.Nanosecond))
	commit := func(value reminder.LogicalReminder, offset int64) (entity.CommitResult, error) {
		d := entity.Disposition{Position: entity.Position{Topic: "astracode.contest.events", Partition: 17, Offset: offset},
			Digest: value.Fact.Digest, Category: "completed", SeenAt: value.Fact.OccurredAt}
		return CommitReminderIntake(ctx, pool, value, d.SeenAt, d, 2)
	}
	for _, trial := range []struct {
		fact     reminder.LogicalReminder
		offset   int64
		existing bool
	}{{first, 1, false}, {first, 1, true}, {alias, 2, false}} {
		got, err := commit(trial.fact, trial.offset)
		if err != nil || got.Existing != trial.existing {
			t.Fatalf("intake offset %d: existing=%v error=%v", trial.offset, got.Existing, err)
		}
	}
	if _, err := commit(conflict, 3); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("different nanosecond binding did not conflict: %v", err)
	}
	var deliveries, exact, aliases, inbox, receipts, revision int
	err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM channel_deliveries WHERE contest_id=$1 AND recipient_id=$2),
		(SELECT count(*) FROM channel_deliveries WHERE contest_id=$1 AND recipient_id=$2
		 AND starts_at=$3 AND remind_at=$4 AND expires_at=$3 AND starts_at_submicro_ns=789
		 AND state='pending' AND retry_budget=2 AND fence=0),
		(SELECT count(*) FROM reminder_fact_aliases WHERE recipient_id=$2),
		(SELECT count(*) FROM inbox_items WHERE recipient_id=$2),
		(SELECT count(*) FROM event_receipts WHERE source='astracode/contest-service' AND subject=$1::uuid::text),
		(SELECT version FROM recipient_state WHERE recipient_id=$2)`,
		contest, recipient, start.Truncate(time.Microsecond), first.RemindAt.Truncate(time.Microsecond)).
		Scan(&deliveries, &exact, &aliases, &inbox, &receipts, &revision)
	if err != nil || deliveries != 2 || exact != 2 || aliases != 4 || inbox != 0 || receipts != 2 || revision != 0 {
		t.Fatalf("intake state deliveries/precise/aliases/inbox/receipts/revision=%d/%d/%d/%d/%d/%d: %v", deliveries, exact, aliases, inbox, receipts, revision, err)
	}

	isolateEmailSibling := func(t *testing.T, revision int64) {
		t.Helper()
		// The next registered group scans all due email obligations in this
		// database. Prove the sibling is untouched, then defer only this fixture's
		// email row beyond selection without changing its identity or history.
		tag, err := pool.Exec(ctx, `UPDATE channel_deliveries SET next_eligible_at=expires_at
 WHERE contest_id=$1 AND recipient_id=$2 AND schedule_revision=$3 AND channel='email'
 AND state='pending' AND fence=0 AND retry_budget=2 AND owner_id IS NULL
 AND next_eligible_at=remind_at`, contest, recipient, revision)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("expected one untouched email sibling: %v", err)
		}
	}
	t.Run("first_in_app_admission", func(t *testing.T) {
		store := InAppAdmission{Pool: pool}
		if _, _, err := store.AdmitFirst(ctx, first, uuid.New()); err != domain.ErrStaleFence {
			t.Fatalf("expired obligation: %v", err)
		}
		var now time.Time
		if err := pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			t.Fatal(err)
		}
		due := now.UTC().Truncate(time.Second).Add(45*time.Second + 789*time.Nanosecond)
		normal, catchup := makeReminder(uuid.New(), due), makeReminder(uuid.New(), due)
		normal.ScheduleRevision++
		catchup.ScheduleRevision++
		for i, v := range []reminder.LogicalReminder{normal, catchup} {
			if _, err := commit(v, int64(4+i)); err != nil {
				t.Fatal(err)
			}
		}
		mutated := normal
		mutated.Fact.Digest[1]++
		if _, _, err := store.AdmitFirst(ctx, mutated, uuid.New()); err != domain.ErrStaleFence {
			t.Fatalf("changed digest: %v", err)
		}
		type result struct {
			f       entity.Fence
			created bool
			err     error
		}
		results := make(chan result, 2)
		for _, v := range []reminder.LogicalReminder{normal, catchup} {
			go func() { f, c, err := store.AdmitFirst(ctx, v, uuid.New()); results <- result{f, c, err} }()
		}
		a, b := <-results, <-results
		if a.err != nil || b.err != nil || a.created == b.created || a.f != b.f || a.f.Generation != 1 {
			t.Fatalf("competing aliases: %v %v created=%t/%t", a.err, b.err, a.created, b.created)
		}
		if _, err := pool.Exec(ctx, "UPDATE channel_deliveries SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1", a.f.DeliveryID); err != nil {
			t.Fatal(err)
		}
		f, created, err := store.AdmitFirst(ctx, catchup, uuid.New())
		if err != nil || created || f != a.f {
			t.Fatalf("lease expiry replaced binding: %v", err)
		}
		t.Run("persist_and_recover_authoritative_seal", func(t *testing.T) {
			b := entity.ReminderBinding{Fence: f, ContestID: contest, ScheduleRevision: normal.ScheduleRevision, ReminderID: normal.ReminderID, RecipientID: recipient, StartsAt: due, Channel: entity.InApp, Kind: entity.ThirtyMinute}
			if err := store.CheckInAppBinding(ctx, mutated, b); err != domain.ErrStaleFence {
				t.Fatalf("mismatched alias: %v", err)
			}
			if err := store.CheckInAppBinding(ctx, catchup, b); err != nil {
				t.Fatal(err)
			}
			d := entity.ReminderDecision{Binding: b, Decision: entity.DecisionDeferred, Category: entity.ScheduleUnconfirmed, Revision: 1, ObservedAt: now}
			if err := store.StoreDecisionCAS(ctx, f, d); err != nil {
				t.Fatal(err)
			}
			unknown := entity.ReminderDecision{Binding: b, Decision: entity.DecisionUnknown, Category: entity.RecoveryUnknown}
			if err := store.StoreDecisionCAS(ctx, f, unknown); err != domain.ErrUnavailable {
				t.Fatalf("UNKNOWN displaced evidence: %v", err)
			}
			closed := entity.ReminderDecision{Binding: b, Decision: entity.DecisionClosed, Category: entity.Sealed, Revision: 2, ObservedAt: now.Add(time.Microsecond)}
			if err := store.StoreDecisionCAS(ctx, f, closed); err != nil {
				t.Fatal(err)
			}
			restarted := InAppAdmission{Pool: pool}
			recovered, newAttempt, err := restarted.AdmitFirst(ctx, normal, uuid.New())
			if err != nil || newAttempt || recovered != f {
				t.Fatalf("replacement after seal: %v", err)
			}
			if err := restarted.StoreDecisionCAS(ctx, f, closed); err != nil {
				t.Fatalf("identical seal replay: %v", err)
			}
			if err := restarted.StoreDecisionCAS(ctx, f, d); err != domain.ErrConflict {
				t.Fatalf("late deferral regressed seal: %v", err)
			}
			forged := closed
			forged.Binding.StartsAt = due.Add(time.Nanosecond)
			if err := restarted.StoreDecisionCAS(ctx, f, forged); err != domain.ErrStaleFence {
				t.Fatalf("captured start changed: %v", err)
			}
			grant := entity.ReminderDecision{Binding: b, Decision: entity.DecisionGranted, Category: entity.Eligible, Revision: 3, ObservedAt: now, Grant: &entity.Grant{ID: uuid.New(), AuthorizedAt: now, StartsAt: due, NotAfter: now.Add(30 * time.Second)}}
			if err := restarted.StoreDecisionCAS(ctx, f, grant); err != domain.ErrConflict {
				t.Fatalf("terminal seal overwritten: %v", err)
			}
			var sealed bool
			if err := pool.QueryRow(ctx, `SELECT decision='closed_no_grant' AND decision_revision=2 AND authorization_id IS NULL AND launch_intent_at IS NULL FROM delivery_attempts WHERE id=$1`, f.AttemptID).Scan(&sealed); err != nil || !sealed {
				t.Fatalf("seal not preserved: %v", err)
			}
		})
		var attempts, spent, effects int
		err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM delivery_attempts WHERE recipient_id=$1),
 (SELECT sum(2-retry_budget) FROM channel_deliveries WHERE recipient_id=$1),
 (SELECT count(*) FROM inbox_items WHERE recipient_id=$1)`, recipient).Scan(&attempts, &spent, &effects)
		if err != nil || attempts != 1 || spent != 1 || effects != 0 {
			t.Fatalf("attempts=%d spent=%d effects=%d err=%v", attempts, spent, effects, err)
		}

		isolateEmailSibling(t, normal.ScheduleRevision)
	})
	t.Run("deferred_to_grant_and_durable_report", func(t *testing.T) {
		var now time.Time
		if err := pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			t.Fatal(err)
		}
		due := now.Add(45*time.Second + 789*time.Nanosecond).UTC()
		fact := makeReminder(uuid.New(), due)
		fact.ScheduleRevision += 2
		if _, err := commit(fact, 6); err != nil {
			t.Fatal(err)
		}
		store := InAppAdmission{Pool: pool}
		f, fresh, err := store.AdmitFirst(ctx, fact, uuid.New())
		if err != nil || !fresh {
			t.Fatalf("first admission: %v", err)
		}
		b := entity.ReminderBinding{Fence: f, ContestID: contest, ScheduleRevision: fact.ScheduleRevision, ReminderID: fact.ReminderID, RecipientID: recipient, StartsAt: due, Channel: entity.InApp, Kind: entity.ThirtyMinute}
		d := entity.ReminderDecision{Binding: b, Decision: entity.DecisionDeferred, Category: entity.ScheduleUnconfirmed, Revision: 1, ObservedAt: now}
		if err := store.StoreDecisionCAS(ctx, f, d); err != nil {
			t.Fatal(err)
		}
		if err := store.ReserveReevaluation(ctx, d); err != nil {
			t.Fatal(err)
		}
		grant := entity.Grant{ID: uuid.New(), AuthorizedAt: now, StartsAt: due, NotAfter: now.Add(30 * time.Second)}
		d = entity.ReminderDecision{Binding: b, Decision: entity.DecisionGranted, Category: entity.Eligible, Revision: 2, ObservedAt: now, Grant: &grant}
		if err := store.StoreDecisionCAS(ctx, f, d); err != nil {
			t.Fatal(err)
		}
		recovered, created, err := (InAppAdmission{Pool: pool}).AdmitFirst(ctx, fact, uuid.New())
		if err != nil || created || recovered != f {
			t.Fatalf("lost grant identity: %v", err)
		}
		if err := store.StoreDecisionCAS(ctx, f, d); err != nil {
			t.Fatal(err)
		}
		reader, err := NewInAppPrimaryReader(pool, fact, d)
		if err != nil {
			t.Fatal(err)
		}
		prior, err := reader.RecoverPrimary(ctx, f)
		if err != nil || prior.Outcome != nil || prior.Decision.Grant == nil || prior.Decision.Grant.ID != grant.ID {
			t.Fatalf("grant recovery: %v", err)
		}

		// Synthetic bounds exercise the observation only. They are not runtime calibration.
		bounds := DeadlineBounds{ValidUntil: now.Add(10 * time.Second), Skew: 50 * time.Millisecond, Commit: 100 * time.Millisecond, Cancel: 100 * time.Millisecond}
		probe := func(decision entity.ReminderDecision) (time.Duration, error) {
			probeCtx, stop := context.WithTimeout(ctx, 2*time.Second)
			defer stop()
			return store.ProbeDeadline(probeCtx, fact, decision, bounds)
		}
		if left, err := probe(d); err != nil || left <= 0 || left >= 2*time.Second {
			t.Fatalf("locked grant headroom %v: %v", left, err)
		}
		wrong := d
		wrong.Revision++
		if left, err := probe(wrong); err == nil || left != 0 {
			t.Fatal("accepted unpersisted revision")
		}
		t.Run("locked_attempt_exhausts_caller_budget", func(t *testing.T) {
			lock, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Rollback(ctx)
			var locked bool
			if err := lock.QueryRow(ctx, "SELECT true FROM delivery_attempts WHERE id=$1 FOR UPDATE", f.AttemptID).Scan(&locked); err != nil {
				t.Fatal(err)
			}
			short, stop := context.WithTimeout(ctx, 100*time.Millisecond)
			defer stop()
			if left, err := store.ProbeDeadline(short, fact, d, bounds); !errors.Is(err, context.DeadlineExceeded) || left != 0 {
				t.Fatalf("blocked probe %v: %v", left, err)
			}
		})

		// Synthetic committed history only. Never run the physical executor or
		// infer that this fixture proves the exclusive commit deadline.
		inboxID, outcomeID := uuid.New(), uuid.New()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, `INSERT INTO inbox_items
 (id,recipient_id,kind,effect_key,occurred_at,created_at,delivery_id,delivery_channel,contest_id,schedule_revision,starts_at,attempt_id,authorization_id)
 SELECT $1,recipient_id,'contest_starting_soon',$2,$3,$3,id,channel,contest_id,schedule_revision,starts_at,$4,$5
 FROM channel_deliveries WHERE id=$6`, inboxID, inboxID.String(), now, f.AttemptID, grant.ID, f.DeliveryID); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO attempt_evidence
 (id,attempt_id,channel,decision_revision,authorization_id,outcome,recorded_at,inbox_id)
 VALUES($1,$2,'in_app',2,$3,'effect_committed',$4,$5)`, outcomeID, f.AttemptID, grant.ID, now, inboxID); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, "UPDATE channel_deliveries SET state='effect_committed' WHERE id=$1", f.DeliveryID); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, "UPDATE recipient_state SET version=version+1 WHERE recipient_id=$1", recipient); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if left, err := probe(d); err == nil || left != 0 {
			t.Fatal("accepted committed winner")
		}
		local, err := reader.RecoverPrimary(ctx, f)
		if err != nil || local.Outcome == nil || local.Outcome.ID != outcomeID || local.Outcome.OutcomeRevision != 0 {
			t.Fatalf("local winner: %v", err)
		}
		if got, err := store.OutcomeFence(ctx, fact); err != nil || got != f {
			t.Fatalf("report fence: %v", err)
		}
		changed := fact
		changed.Fact.Digest[0] ^= 1
		if _, err := store.OutcomeFence(ctx, changed); err == nil {
			t.Fatal("accepted changed alias")
		}
		t.Run("reserve_report_once", func(t *testing.T) {
			type reservation struct {
				fact  reminder.LogicalReminder
				found bool
				err   error
			}
			results := make(chan reservation, 2)
			for range 2 {
				go func() { f, ok, e := store.ReserveInAppReport(ctx); results <- reservation{f, ok, e} }()
			}
			count := 0
			for range 2 {
				got := <-results
				if got.err != nil {
					t.Error(got.err)
				}
				if !got.found {
					continue
				}
				count++
				if got.fact.Fact.ID != fact.Fact.ID || got.fact.Fact.Digest != fact.Fact.Digest || !got.fact.StartsAt.Equal(fact.StartsAt) || got.fact.ReminderID != fact.ReminderID {
					t.Error("changed report alias or native start")
				}
			}
			if count != 1 {
				t.Fatal("expected one reservation", count)
			}
			restarted := InAppAdmission{Pool: pool}
			if _, ok, err := restarted.ReserveInAppReport(ctx); err != nil || ok {
				t.Fatal("durable delay lost", err)
			}
		})
		verifyRestartReport(t, ctx, store, fact, local)
		local.Outcome.OutcomeRevision = 11
		local.Outcome.ContestCommittedAt = now.Add(time.Second)
		for range 2 {
			if err = store.AcknowledgeInApp(ctx, local); err != nil {
				t.Fatal(err)
			}
		}
		local.Outcome.OutcomeRevision++
		if err = store.AcknowledgeInApp(ctx, local); err != domain.ErrStaleFence {
			t.Fatalf("conflicting report: %v", err)
		}
		final, err := reader.RecoverPrimary(ctx, f)
		if err != nil || final.Outcome == nil || final.Outcome.OutcomeRevision != 11 || final.Decision.Revision != 2 || !final.Outcome.ContestCommittedAt.Equal(now.Add(time.Second)) {
			t.Fatalf("lost acknowledgement: %v", err)
		}
		isolateEmailSibling(t, fact.ScheduleRevision)
	})
	t.Run("rollback_only_effect", func(t *testing.T) { verifyReminderRollbackSQL(t, ctx, pool) })
}

// Contest has already committed the report. Neither a second RecordOutcome
// nor authorization should be needed to repair the missing local acknowledgement.
type observedInAppReport struct{ state entity.AttemptState }

func (o observedInAppReport) Resolve(_ context.Context, b entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
	if seal || b != o.state.Decision.Binding {
		return entity.AttemptState{}, domain.ErrConflict
	}
	return o.state, nil
}
func (observedInAppReport) Authorize(context.Context, entity.ReminderBinding) (entity.AttemptState, error) {
	return entity.AttemptState{}, domain.ErrForbidden
}
func (observedInAppReport) RecordOutcome(context.Context, entity.OutcomeEvidence) (entity.AttemptState, error) {
	return entity.AttemptState{}, domain.ErrForbidden
}

func verifyRestartReport(t *testing.T, ctx context.Context, store InAppAdmission, fact reminder.LogicalReminder, local entity.AttemptState) {
	t.Helper()
	if local.Outcome == nil || local.Outcome.OutcomeRevision != 0 {
		t.Fatal("expected pending evidence")
	}
	reported := *local.Outcome
	reported.OutcomeRevision = 11
	reported.ContestCommittedAt = reported.RecordedAt.Add(time.Second)
	local.Outcome = &reported
	recovery := reminder.NewAttemptRecovery(observedInAppReport{local})
	if err := recovery.ResumeInAppReport(ctx, store, fact); err != nil {
		t.Fatal("restart acknowledgement", err)
	}
	got, err := store.ReadInAppOutcome(ctx, fact, local.Decision)
	if err != nil || got.Outcome == nil || got.Outcome.ID != reported.ID || got.Outcome.Outcome != reported.Outcome || got.Outcome.OutcomeRevision != reported.OutcomeRevision || !got.Outcome.ContestCommittedAt.Equal(reported.ContestCommittedAt) {
		t.Fatal("changed report", err)
	}
}
