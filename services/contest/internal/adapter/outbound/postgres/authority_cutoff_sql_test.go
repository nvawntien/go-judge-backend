//go:build contest_sql

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

func TestAuthorityPostgreSQLLockWaitCrossingStart(t *testing.T) {
	ctx, db, binding := newAuthoritySQLFixture(t)
	binding.ContestID, binding.ReminderID = sqlIDPrefix+"80", sqlIDPrefix+"81"
	store := New(db, nil)
	reminder := domain.Reminder{
		ID: binding.ReminderID, FactID: sqlIDPrefix + "82", ContestID: binding.ContestID,
		Revision: binding.Revision, UserID: binding.UserID,
	}
	body, err := json.Marshal(reminder)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Transact(ctx, binding.ContestID, func(tx application.Tx) error {
		now, err := tx.Now()
		if err != nil {
			return err
		}
		binding.StartsAt = now.Add(4 * time.Second)
		if err := tx.SaveContest(domain.Contest{ID: binding.ContestID, CurrentRevision: binding.Revision}); err != nil {
			return err
		}
		if err := tx.InsertSchedule(domain.Schedule{
			Revision: binding.Revision, StartsAt: binding.StartsAt, EndsAt: binding.StartsAt.Add(90 * time.Minute),
			ProblemIDs: sqlProblemIDs(),
		}); err != nil {
			return err
		}
		return tx.InsertRegistration(domain.Registration{ID: sqlIDPrefix + "83", UserID: binding.UserID})
	}); err != nil {
		t.Fatalf("seed cutoff Contest: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO contest_reminders
		(contest_id, revision, user_id, reminder_id, fact_id, body) VALUES ($1, $2, $3, $4, $5, $6::jsonb)`,
		reminder.ContestID, reminder.Revision, reminder.UserID, reminder.ID, reminder.FactID, string(body)); err != nil {
		t.Fatalf("seed cutoff reminder: %v", err)
	}

	holder, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holder.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(($1::uuid)::text, 0))`, binding.ContestID); err != nil {
		_ = holder.Rollback()
		t.Fatal(err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	var observed domain.Attempt
	done := make(chan struct{})
	var authorizationErr error
	go func() {
		defer close(done)
		observed, authorizationErr = sqlAuthority(store, "84").AuthorizeReminderAttempt(waitCtx, sqlCaller, binding)
	}()
	defer func() {
		cancel()
		_ = holder.Rollback()
		<-done
	}()

	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var waitingBeforeStart bool
		err := db.QueryRowContext(waitCtx, `SELECT clock_timestamp() < $1::timestamptz AND EXISTS (
			SELECT 1 FROM pg_locks l JOIN pg_stat_activity a USING (pid)
			WHERE a.datname = current_database() AND a.application_name = current_setting('application_name')
			AND l.locktype = 'advisory' AND NOT l.granted
		)`, binding.StartsAt).Scan(&waitingBeforeStart)
		if err != nil {
			t.Fatalf("observe prestart authorization wait: %v", err)
		}
		if waitingBeforeStart {
			break
		}
		select {
		case <-poll.C:
		case <-done:
			t.Fatalf("authorization returned before holder released: %v", authorizationErr)
		case <-waitCtx.Done():
			t.Fatal("authorization was not observed waiting before contest start")
		}
	}
	if _, err := holder.ExecContext(waitCtx, `SELECT pg_sleep(GREATEST(
		0, EXTRACT(EPOCH FROM ($1::timestamptz - clock_timestamp()))::double precision
	))`, binding.StartsAt); err != nil {
		t.Fatalf("hold advisory lock through database cutoff: %v", err)
	}
	if err := holder.Commit(); err != nil {
		t.Fatalf("release cutoff holder: %v", err)
	}
	select {
	case <-done:
	case <-waitCtx.Done():
		t.Fatal("authorization did not recover the advisory lock")
	}
	if authorizationErr != nil || observed.Decision.ObservedAt.Before(binding.StartsAt) {
		t.Fatalf("authorization used an invalid post-lock observation: %+v, %v", observed.Decision, authorizationErr)
	}
	assertSQLDecision(t, observed.Decision, domain.DeniedIneligible, domain.ContestStarted, 1)
}

func TestAuthorityPostgreSQLRepeatedRollbackAndRecovery(t *testing.T) {
	ctx, db, binding := newAuthoritySQLFixture(t)
	store := New(db, nil)
	rollback := sqlAuthority(&rolledBackCommit{Store: store}, "85")
	normal := sqlAuthority(store, "85")
	for range 2 {
		state, err := rollback.AuthorizeReminderAttempt(ctx, sqlCaller, binding)
		if !errors.Is(err, application.ErrUnavailable) || state.Decision.Grant != nil {
			t.Fatalf("rolled-back grant escaped as evidence: %+v, %v", state.Decision, err)
		}
		state, err = normal.ResolveReminderAttempt(ctx, sqlCaller, binding, domain.Observe)
		if err != nil || state.Decision.Class != domain.Unknown {
			t.Fatalf("rolled-back attempt became visible: %+v, %v", state.Decision, err)
		}
	}
	granted, err := normal.AuthorizeReminderAttempt(ctx, sqlCaller, binding)
	if err != nil {
		t.Fatal(err)
	}
	assertSQLDecision(t, granted.Decision, domain.Granted, "", 1)

	report := domain.OutcomeReport{
		AuthorizationID: granted.Decision.Grant.ID, Kind: domain.NotStarted,
		EvidenceID: sqlIDPrefix + "86", RecordedAt: granted.Decision.Grant.AuthorizedAt,
	}
	for range 2 {
		state, err := rollback.RecordReminderAttemptOutcome(ctx, sqlCaller, binding, report)
		if !errors.Is(err, application.ErrUnavailable) || state.Outcome != nil {
			t.Fatalf("rolled-back outcome escaped as evidence: %+v, %v", state.Outcome, err)
		}
		state, err = normal.ResolveReminderAttempt(ctx, sqlCaller, binding, domain.Observe)
		if err != nil || state.Outcome != nil || state.Decision.Grant == nil || *state.Decision.Grant != *granted.Decision.Grant {
			t.Fatalf("grant or outcome history changed on rollback: %+v, %v", state, err)
		}
	}
	saved, err := normal.RecordReminderAttemptOutcome(ctx, sqlCaller, binding, report)
	if err != nil || saved.Outcome == nil || saved.Outcome.Revision != 1 {
		t.Fatalf("same evidence did not commit after rollback: %+v, %v", saved.Outcome, err)
	}
}

type rolledBackCommit struct {
	application.Store
}

func (s *rolledBackCommit) Transact(ctx context.Context, contestID string, fn func(application.Tx) error) error {
	return s.Store.Transact(ctx, contestID, func(tx application.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return application.ErrUnavailable
	})
}
