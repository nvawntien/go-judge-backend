package container

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	pg "go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type contestReplies struct {
	mode                         string
	state                        entity.AttemptState
	auth, observe, seal, reports int
}

func (a *contestReplies) Authorize(_ context.Context, b entity.ReminderBinding) (entity.AttemptState, error) {
	a.auth++
	if a.auth > 1 && a.state.Decision.Binding != b {
		return entity.AttemptState{}, domain.ErrConflict
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	d := entity.ReminderDecision{Binding: b, Revision: int64(a.auth), ObservedAt: now, Decision: entity.DecisionGranted, Category: entity.Eligible}
	d.Grant = &entity.Grant{ID: uuid.New(), AuthorizedAt: now, StartsAt: b.StartsAt, NotAfter: now.Add(30 * time.Second)}
	if b.StartsAt.Before(d.Grant.NotAfter) {
		d.Grant.NotAfter = b.StartsAt
	}
	if a.mode == "deferred" && a.auth == 1 {
		d.Decision = entity.DecisionDeferred
		d.Category = entity.PredecessorUnresolved
		d.Grant = nil
		retry := now.Add(500 * time.Millisecond)
		d.RetryAfter = &retry
	}
	a.state.Decision = d
	if a.mode == "lost" {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	return a.state, nil
}
func (a *contestReplies) Resolve(_ context.Context, b entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
	a.observe++
	if a.mode == "lost" && a.observe == 1 {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	if a.state.Decision.Binding != b {
		return entity.AttemptState{}, domain.ErrConflict
	}
	if seal {
		if a.mode == "sealRestart" && a.observe != 3 {
			return entity.AttemptState{}, domain.ErrConflict
		}
		a.seal++
		if a.state.Decision.Decision == entity.DecisionUnknown {
			a.state.Decision = entity.ReminderDecision{Binding: b, Revision: 1, ObservedAt: time.Now().UTC(), Decision: entity.DecisionClosed, Category: entity.Sealed}
		}
	}
	return a.state, nil
}
func (a *contestReplies) RecordOutcome(_ context.Context, o entity.OutcomeEvidence) (entity.AttemptState, error) {
	a.reports++
	o.OutcomeRevision = 1
	o.ContestCommittedAt = time.Now().UTC().Truncate(time.Microsecond)
	a.state.Outcome = &o
	return a.state, nil
}

type faultWriter struct {
	pg.AdmissionWriter
	mode  string
	calls int
}

func (w *faultWriter) AdmitDecision(ctx context.Context, f reminder.LogicalReminder, d entity.ReminderDecision, owner uuid.UUID, limit time.Time) (entity.OutcomeEvidence, error) {
	w.calls++
	if w.mode == "uncertain" {
		return entity.OutcomeEvidence{}, domain.ErrUnavailable
	}
	out, err := w.AdmissionWriter.AdmitDecision(ctx, f, d, owner, limit)
	if w.mode == "lostCommit" && err == nil {
		return entity.OutcomeEvidence{}, domain.ErrUnavailable
	}
	return out, err
}

// Run with scripts/test-contest-inapp.sh. Both worker cursors, the admission
// routine and the report worker share the real owning PostgreSQL database.
func TestInAppRuntimeRecovery(t *testing.T) {
	socket := os.Getenv("CONTEST_INAPP_SOCKET")
	if socket == "" {
		t.Skip("requires disposable Notification 6 fixture")
	}
	if !regexp.MustCompile(`^/tmp/contest-inapp[.][A-Za-z0-9]+/socket$`).MatchString(socket) {
		t.Fatal("nonfixture socket")
	}
	ctx := t.Context()
	connect := func(role string) *pgxpool.Pool {
		p, err := pgxpool.New(ctx, fmt.Sprintf("host=%s dbname=notification_db user=%s sslmode=disable", socket, role))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		return p
	}
	db, writer := connect("contest_inapp_test"), connect("contest_writer_test")
	for index, mode := range []string{"lost", "deferred", "restart", "rollback", "lostCommit", "sealRestart", "uncertain"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			now := time.Now().UTC().Truncate(time.Microsecond)
			start := now.Add(time.Minute)
			expiresSoon := mode == "restart" || mode == "sealRestart" || mode == "lostCommit" || mode == "uncertain"
			if expiresSoon {
				start = now.Add(1200 * time.Millisecond)
			}
			contest := uuid.New()
			fact := reminder.LogicalReminder{Fact: entity.Fact{ID: uuid.New(), Source: "astracode/contest-service", Subject: contest.String(), Type: "astracode.contest.starting-soon.v1", Digest: [32]byte{byte(index + 1)}, OccurredAt: now}, ContestID: contest, RecipientID: uuid.New(), ReminderID: uuid.New(), ScheduleRevision: 1, StartsAt: start, ExpiresAt: start, RemindAt: start.Add(-30 * time.Minute)}
			pos := entity.Position{Topic: "astracode.contest.events", Partition: 1, Offset: int64(index)}
			disp := entity.Disposition{Position: pos, Category: "completed", Digest: fact.Fact.Digest, SeenAt: now}
			if _, err := pg.CommitReminderIntake(ctx, db, fact, now, disp, 3); err != nil {
				t.Fatal("intake", err)
			}
			authority := &contestReplies{mode: mode}
			w := &faultWriter{mode: mode, AdmissionWriter: pg.AdmissionWriter{Primary: db, Writer: writer, Health: func(context.Context) (pg.AdmissionClock, error) {
				sample := time.Now().UTC().Truncate(time.Microsecond)
				// Fail the final SQL guard, after the transaction has started.
				if mode == "rollback" {
					sample = sample.Add(300 * time.Millisecond)
				}
				return pg.AdmissionClock{CheckedAt: sample, ValidUntil: sample.Add(3 * time.Second), Skew: 400 * time.Millisecond}, nil
			}}}
			worker := admissionWorker{owner: uuid.New(), store: pg.InAppAdmission{Pool: db}, attempts: reminder.NewAttemptRecovery(authority), writer: w}
			recoverOne := func(want error) {
				t.Helper()
				worker.unresolved = uuid.Nil
				if ok, err := worker.recoverOne(ctx); !ok || !errors.Is(err, want) {
					t.Fatalf("recovery selected=%v err=%v want=%v", ok, err, want)
				}
			}
			if mode == "restart" || mode == "sealRestart" {
				f, fresh, err := worker.store.AdmitFirst(ctx, fact, uuid.New())
				if err != nil || !fresh {
					t.Fatal("claim", err)
				}
				authority.state.Decision = entity.ReminderDecision{Binding: entity.ReminderBinding{Fence: f, ContestID: contest, RecipientID: fact.RecipientID, ScheduleRevision: 1, ReminderID: fact.ReminderID, Kind: entity.ThirtyMinute, Channel: entity.InApp, StartsAt: start}, Decision: entity.DecisionUnknown, Category: entity.RecoveryUnknown}
				recoverOne(nil)
				if authority.observe != 1 || authority.seal != 0 {
					t.Fatal("restart did not observe original attempt")
				}
			} else {
				if ok, err := worker.admitOne(ctx); !ok || err == nil {
					t.Fatalf("fault not exercised %v %v", ok, err)
				}
			}
			if expiresSoon {
				worker.owner = uuid.New()
				time.Sleep(time.Until(start.Add(10 * time.Millisecond)))
			}
			expectedItems, expectedReports, expectedWrites, expectedAuth := 1, 1, 1, 1
			switch mode {
			case "lost":
				original := worker.owner
				worker.owner = uuid.New()
				recoverOne(domain.ErrStaleFence)
				worker.owner = original
				recoverOne(nil)
			case "deferred":
				recoverOne(domain.ErrDeadline)
				if authority.auth != 1 || w.calls != 0 {
					t.Fatal("retry hint ignored")
				}
				time.Sleep(time.Until(authority.state.Decision.RetryAfter.Add(10 * time.Millisecond)))
				recoverOne(nil)
				expectedAuth = 2
			case "sealRestart":
				// Lose the first reservation before the worker can issue any RPC.
				item, ok, err := worker.store.UnresolvedInApp(ctx, uuid.Nil)
				if err != nil || !ok || !item.Seal || item.Fence != authority.state.Decision.Binding.Fence {
					t.Fatal("missing original expiry reservation", err)
				}
				worker = admissionWorker{owner: uuid.New(), store: pg.InAppAdmission{Pool: db}, attempts: reminder.NewAttemptRecovery(authority), writer: w}
				if ok, err := worker.recoverOne(ctx); ok || err != nil || authority.observe != 1 {
					t.Fatal("restart bypassed reservation backoff", err)
				}
				var due time.Time
				if err := db.QueryRow(ctx, "SELECT next_eligible_at FROM channel_deliveries WHERE id=$1 AND state='recovering'", item.Fence.DeliveryID).Scan(&due); err != nil {
					t.Fatal(err)
				}
				time.Sleep(time.Until(due.Add(20 * time.Millisecond)))
				recoverOne(nil)
				var closed bool
				err = db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM delivery_attempts
 WHERE id=$1 AND delivery_id=$2 AND owner_id=$3 AND worker_fence=$4
 AND decision=$5 AND decision_revision=1)`, item.Fence.AttemptID, item.Fence.DeliveryID,
					item.Fence.OwnerID, item.Fence.Generation, entity.DecisionClosed).Scan(&closed)
				if err != nil || !closed || authority.observe != 3 || authority.seal != 1 {
					t.Fatal("restart did not observe then durably seal the original attempt", err)
				}
				expectedItems, expectedReports, expectedWrites, expectedAuth = 0, 0, 0, 0
			case "restart":
				recoverOne(nil)
				if authority.seal != 1 || authority.state.Decision.Decision != entity.DecisionClosed {
					t.Fatal("expired undecided claim not sealed")
				}
				expectedItems, expectedReports, expectedWrites, expectedAuth = 0, 0, 0, 0
			case "rollback", "lostCommit":
				if ok, err := worker.attempts.RecoverNextReport(ctx, worker.store); !ok || err != nil {
					t.Fatal("report", ok, err)
				}
				if mode == "rollback" {
					expectedItems = 0
					if authority.state.Outcome.Outcome != entity.EffectNotCommitted {
						t.Fatal("missing rollback evidence")
					}
				}
			case "uncertain":
				recoverOne(domain.ErrUnavailable)
				expectedItems, expectedReports = 0, 0
			}
			if _, err := pg.CommitReminderIntake(ctx, db, fact, now, disp, 3); err != nil {
				t.Fatal("replay", err)
			}
			worker.pending = uuid.Nil
			if ok, err := worker.admitOne(ctx); ok || err != nil {
				t.Fatal("replayed admission", err)
			}
			var items, attempts, evidence, sibling, acks int
			err := db.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM inbox_items WHERE contest_id=$1),
 (SELECT count(*) FROM delivery_attempts WHERE recipient_id=$2),
 (SELECT count(*) FROM attempt_evidence e JOIN delivery_attempts a ON e.attempt_id=a.id WHERE a.recipient_id=$2),
 (SELECT count(*) FROM channel_deliveries WHERE contest_id=$1 AND channel='email' AND state='pending' AND fence=0),
 (SELECT count(*) FROM attempt_evidence e JOIN delivery_attempts a ON e.attempt_id=a.id WHERE a.recipient_id=$2 AND NOT e.report_pending AND e.outcome_revision>0)`, contest, fact.RecipientID).Scan(&items, &attempts, &evidence, &sibling, &acks)
			if err != nil || items != expectedItems || attempts != 1 || evidence != expectedReports || acks != expectedReports || sibling != 1 || w.calls != expectedWrites || authority.auth != expectedAuth || authority.reports != expectedReports {
				t.Fatalf("err=%v items=%d attempts=%d evidence=%d ack=%d sibling=%d writer=%d auth=%d reports=%d", err, items, attempts, evidence, acks, sibling, w.calls, authority.auth, authority.reports)
			}
		})
		if t.Failed() {
			break
		}
	}
}
