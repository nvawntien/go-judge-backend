package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/schema"
	usercase "go-judge-system/services/auth/internal/application/usecase/user"
	"go-judge-system/services/auth/internal/domain/accountstate"
	"go-judge-system/services/auth/internal/domain/entity"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// The runner MUST invoke this selector separately, before applying the candidate
// and its private grants. Only fixed synthetic DML follows the empty-fixture guard.
func TestAuthAccountHistoryPrepareFixture(t *testing.T) {
	port := os.Getenv("ASTRACODE_MEMBERSHIP_TEST_PGPORT")
	if port == "" {
		t.Skip("requires the empty disposable Auth history PostgreSQL fixture")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		t.Fatal("invalid disposable PostgreSQL loopback port")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	db, err := gorm.Open(pg.Open(fmt.Sprintf("host=127.0.0.1 port=%d user=membership_fixture password=membership_fixture dbname=auth_membership_test sslmode=disable", p)), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal("open disposable bootstrap fixture")
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal("obtain bootstrap fixture connection pool")
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := schema.VerifyFixture(ctx, pool, "auth-before-history"); err != nil {
		t.Fatal("empty disposable Auth fixture verification failed")
	}
	prepared, err := os.ReadFile("../../../../../testdata/account_state_history/prepare.sql")
	if err != nil {
		t.Fatal("read fixed synthetic history preparation DML")
	}
	if err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Exec(string(prepared)).Error
	}); err != nil {
		t.Fatal("prepare synthetic history accounts and retained audit atomically")
	}
}

// Setup owns candidate DDL, grants and enrollment. This suite only uses the
// existing loopback fixture and leaves captured history for its owning runner.
// Required setup seeds: active admin ...9991 before enrollment; ...9992 has
// revisions 2 (active/suspended), 3 (active/unsuspended) exactly at coverage.
func TestAuthAccountStateHistoryPostgres(t *testing.T) {
	port := os.Getenv("ASTRACODE_MEMBERSHIP_TEST_PGPORT")
	if port == "" {
		t.Skip("requires the prepared disposable Auth history PostgreSQL fixture")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		t.Fatal("invalid disposable PostgreSQL loopback port")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	open := func(role, password string) (*gorm.DB, *sql.DB) {
		t.Helper()
		db, err := gorm.Open(pg.Open(fmt.Sprintf("host=127.0.0.1 port=%d user=%s password=%s dbname=auth_membership_test sslmode=disable", p, role, password)), &gorm.Config{Logger: logger.Discard})
		if err != nil {
			t.Fatal("open disposable history fixture")
		}
		pool, err := db.DB()
		if err != nil {
			t.Fatal("obtain fixture connection pool")
		}
		t.Cleanup(func() { _ = pool.Close() })
		pool.SetMaxOpenConns(3)
		return db.WithContext(ctx), pool
	}
	writer, writerPool := open("membership_fixture", "membership_fixture")
	// Bootstrap already required an empty fixture. Now accept only its exact
	// synthetic preparation, preserving every disposable database identity gate.
	var enrolled bool
	err = writerPool.QueryRowContext(ctx, `SELECT
		current_database() = 'auth_membership_test'
		AND current_user = 'membership_fixture' AND session_user = 'membership_fixture'
		AND current_setting('server_version_num')::int = 150006
		AND pg_get_userbyid(d.datdba) <> current_user
		AND coalesce(shobj_description(d.oid, 'pg_database') = 'AstraCode disposable integration fixture', false)
		FROM pg_database d WHERE datname = current_database()`).Scan(&enrolled)
	if err != nil || !enrolled {
		t.Fatal("prepared disposable Auth fixture identity failed")
	}
	if err := schema.VerifyVersion(ctx, writerPool, "auth_membership_test", schema.AuthVersion); err != nil {
		t.Fatal("prepared disposable Auth fixture schema version failed")
	}
	var prepared bool
	err = writerPool.QueryRowContext(ctx, `SELECT
		(SELECT count(*) = 2 AND count(*) FILTER (WHERE
			((id = '99999999-9999-4999-8999-999999999991' AND username = 'history-baseline'
			  AND email = 'history-baseline@example.invalid' AND role = 'admin')
			 OR (id = '99999999-9999-4999-8999-999999999992' AND username = 'history-ties'
			  AND email = 'history-ties@example.invalid' AND role = 'moderator'))
			AND password = 'synthetic-hash' AND is_active IS TRUE AND is_suspended IS FALSE
			AND premium_until IS NULL
			AND created_at = '2020-01-01 00:00:00+00'::timestamptz
			AND updated_at = '2020-01-01 00:00:00+00'::timestamptz) = 2 FROM public.users)
		AND (SELECT count(*) = 1 AND count(*) FILTER (WHERE
			id = '99999999-9999-4999-8999-999999999993'
			AND request_id = '99999999-9999-4999-8999-999999999994'
			AND actor_id = '99999999-9999-4999-8999-999999999991'
			AND user_id = '99999999-9999-4999-8999-999999999991'
			AND action = 'grant' AND previous_premium_until IS NULL
			AND isfinite(created_at) AND isfinite(premium_until)
			AND premium_until > created_at) = 1 FROM public.membership_audit)`).Scan(&prepared)
	if err != nil || !prepared {
		t.Fatal("prepared fixture does not contain exactly the expected synthetic accounts and audit")
	}
	observer, observerPool := open("auth_history_fixture", "history_fixture")
	var observerEnrolled bool
	if err := observer.Raw(`SELECT current_database() = 'auth_membership_test'
		AND current_user = 'auth_history_fixture' AND session_user = 'auth_history_fixture'`).Scan(&observerEnrolled).Error; err != nil || !observerEnrolled {
		t.Fatal("private observer fixture identity failed")
	}
	store, err := NewRatingAccountSnapshotStore(observer)
	if err != nil {
		t.Fatal("construct private account snapshot store")
	}
	service := usercase.NewRatingAccountSnapshots(store)
	repo := NewUserRepository(writer)
	const baselineID = "99999999-9999-4999-8999-999999999991"
	const tieID = "99999999-9999-4999-8999-999999999992"
	var coverage time.Time
	if err := observer.Raw("SELECT started_at FROM public.auth_account_state_coverage WHERE singleton").Row().Scan(&coverage); err != nil || coverage.IsZero() {
		t.Fatal("read observed enrollment boundary")
	}
	request := func(cutoff time.Time, ids ...string) accountstate.RatingAccountRequest {
		return accountstate.RatingAccountRequest{ContestID: uuid.NewString(), RatingInputID: uuid.NewString(), SnapshotID: uuid.NewString(), Cutoff: cutoff, Participants: ids}
	}
	read := func(r accountstate.RatingAccountRequest) accountstate.AccountEvidence {
		t.Helper()
		e, err := service.Snapshot(ctx, r)
		if err != nil || !e.ValidFor(r) {
			t.Fatal("resolve private historical account evidence")
		}
		return e
	}
	proof := func(e accountstate.AccountEvidence, id string, present, active, suspended bool, revision int64) {
		t.Helper()
		if !e.AccountsComplete {
			t.Fatal("covered account proof is incomplete")
		}
		for _, p := range e.Accounts {
			if p.UserID == id {
				if !p.Known || p.Present != present || p.Active != active || p.Suspended != suspended || p.Revision != revision || p.EffectiveAt == nil {
					t.Fatal("historical account state or revision mismatch")
				}
				return
			}
		}
		t.Fatal("requested account proof missing")
	}
	latest := func(id string) accountstate.Fact {
		t.Helper()
		var f accountstate.Fact
		result := observer.Raw(`SELECT user_id, revision, effective_at, present, active, suspended
			FROM public.auth_account_state_facts WHERE user_id = ? ORDER BY revision DESC LIMIT 1`, id).Scan(&f)
		if result.Error != nil || result.RowsAffected != 1 {
			t.Fatal("read captured account fact")
		}
		return f
	}
	// Ensure the next write cannot share the prior cutoff's microsecond. All
	// times come from PostgreSQL; no wall-clock sleeps or backdated writes.
	after := func(at time.Time) time.Time {
		t.Helper()
		for ctx.Err() == nil {
			var now time.Time
			if err := observer.Raw("SELECT clock_timestamp()").Row().Scan(&now); err != nil {
				t.Fatal("read fixture database time")
			}
			if now.After(at) {
				return now
			}
		}
		t.Fatal("database clock did not advance within fixture budget")
		return time.Time{}
	}
	create := func(active, suspended bool) *entity.User {
		t.Helper()
		id := uuid.NewString()
		u := &entity.User{ID: id, Username: "history-" + id, Email: "history-" + id + "@example.invalid", FullName: "Synthetic History Private Marker", Password: "synthetic-history-password-marker", Role: rbac.RoleUser, IsActive: active, IsSuspended: suspended}
		if err := repo.CreateUser(ctx, u); err != nil {
			t.Fatal("create synthetic history account")
		}
		return u
	}
	update := func(u *entity.User) {
		t.Helper()
		if err := repo.UpdateUser(ctx, u); err != nil {
			t.Fatal("update synthetic history account")
		}
	}

	// An old creation date must not invent observations before enrollment.
	baseline, err := repo.GetUserById(ctx, baselineID)
	if err != nil || baseline.Role != rbac.RoleAdmin || !baseline.IsActive || baseline.IsSuspended || baseline.CreatedAt.Year() != 2020 {
		t.Fatal("required pre-enrollment admin fixture missing")
	}
	unknown := read(request(coverage.Add(-time.Nanosecond), baselineID))
	if unknown.AccountsComplete || len(unknown.Accounts) != 1 || unknown.Accounts[0].Known || unknown.Accounts[0].Present || unknown.Accounts[0].Revision != 0 {
		t.Fatal("pre-enrollment evidence invented history")
	}
	proof(read(request(coverage, baselineID)), baselineID, true, true, false, 1)
	tie := read(request(coverage, tieID))
	proof(tie, tieID, true, true, false, 3)
	if !tie.Accounts[0].EffectiveAt.Equal(coverage) {
		t.Fatal("exact-cutoff revision tie was not retained")
	}

	active := create(true, false)
	suspended := create(true, true)
	inactive := create(false, false)
	currentReader, err := NewCurrentAccountStateReader(writer)
	if err != nil {
		t.Fatal("construct current visibility reader")
	}
	visibility := usercase.NewAccountVisibility(currentReader)
	for id, want := range map[string]bool{active.ID: true, suspended.ID: false, inactive.ID: false, baselineID: true, uuid.NewString(): false} {
		got, err := visibility.Visible(ctx, id)
		if err != nil || got != want {
			t.Fatal("current UUID visibility disagrees with owning state")
		}
	}
	// NULL is not an authoritative suspension fact. Rejected mutation rolls back.
	nullTx := writer.Begin()
	if nullTx.Error != nil {
		t.Fatal("begin unknown-state probe")
	}
	nullErr := nullTx.Exec("UPDATE public.users SET is_suspended = NULL WHERE id = ?", active.ID).Error
	nullRollback := nullTx.Rollback().Error
	if nullErr == nil || nullRollback != nil || latest(active.ID).Revision != 1 {
		t.Fatal("unknown account state fabricated a known history fact")
	}
	cutoff := after(latest(inactive.ID).EffectiveAt)
	bound := request(cutoff, active.ID, suspended.ID, inactive.ID, baselineID)
	// First observe AFTER subsequent state writes, proving actual cutoff reads.
	_ = after(cutoff)
	active.IsSuspended = true
	update(active)
	inactive.IsActive = true
	update(inactive)
	original := read(bound)
	proof(original, active.ID, true, true, false, 1)
	proof(original, suspended.ID, true, true, true, 1)
	proof(original, inactive.ID, true, false, false, 1)
	proof(original, baselineID, true, true, false, 1)
	proof(read(request(latest(active.ID).EffectiveAt, active.ID)), active.ID, true, true, true, 2)

	active.IsActive, active.IsSuspended = false, false
	update(active)
	proof(read(request(latest(active.ID).EffectiveAt, active.ID)), active.ID, true, false, false, 3)
	if err := repo.DeleteUser(ctx, active.ID); err != nil {
		t.Fatal("delete synthetic history account")
	}
	proof(read(request(latest(active.ID).EffectiveAt, active.ID)), active.ID, false, false, false, 4)
	if visible, err := visibility.Visible(ctx, active.ID); err != nil || visible {
		t.Fatal("deleted current account remained visible")
	}
	if replay := read(bound); !reflect.DeepEqual(replay, original) {
		t.Fatal("immutable replay changed after lifecycle mutations")
	}
	for _, change := range []func(*accountstate.RatingAccountRequest){
		func(r *accountstate.RatingAccountRequest) { r.Participants = []string{baselineID} },
		func(r *accountstate.RatingAccountRequest) { r.ContestID = uuid.NewString() },
		func(r *accountstate.RatingAccountRequest) { r.SnapshotID = uuid.NewString() },
		func(r *accountstate.RatingAccountRequest) { r.Cutoff = r.Cutoff.Add(time.Nanosecond) },
	} {
		r := bound
		change(&r)
		got, err := service.Snapshot(ctx, r)
		if err != accountstate.ErrBindingConflict || !reflect.DeepEqual(got, accountstate.AccountEvidence{}) {
			t.Fatal("changed immutable request did not conflict without evidence")
		}
	}

	// An open writer transaction holds the trigger's shared barrier. No mixed
	// evidence or persisted request may escape; retry the SAME request afterward.
	for _, commit := range []bool{false, true} {
		before := latest(suspended.ID)
		tx := writer.Begin()
		if tx.Error != nil {
			t.Fatal("begin lifecycle transaction")
		}
		// Cleanup also covers a Fatal before the explicit rollback/commit.
		t.Cleanup(func() { _ = tx.Rollback().Error })
		changed := *suspended
		changed.IsSuspended = !changed.IsSuspended
		if err := NewUserRepository(tx).UpdateUser(ctx, &changed); err != nil {
			t.Fatal("write transactional lifecycle state")
		}
		r := request(after(before.EffectiveAt), suspended.ID)
		got, err := service.Snapshot(ctx, r)
		if err != accountstate.ErrUnavailable || !reflect.DeepEqual(got, accountstate.AccountEvidence{}) {
			t.Fatal("active lifecycle writer did not fail closed")
		}
		var retained int64
		if err := observer.Raw("SELECT count(*) FROM public.auth_rating_account_snapshots WHERE rating_input_id = ?", r.RatingInputID).Scan(&retained).Error; err != nil || retained != 0 {
			t.Fatal("busy lifecycle observation persisted evidence")
		}
		if commit {
			if err := tx.Commit().Error; err != nil {
				t.Fatal("commit lifecycle transaction")
			}
			suspended = &changed
			proof(read(r), suspended.ID, true, true, false, before.Revision+1)
		} else {
			if err := tx.Rollback().Error; err != nil {
				t.Fatal("rollback lifecycle transaction")
			}
			if after := latest(suspended.ID); !reflect.DeepEqual(after, before) {
				t.Fatal("rolled-back account mutation left a journal fact")
			}
			current, err := repo.GetUserById(ctx, suspended.ID)
			if err != nil || current.IsSuspended != suspended.IsSuspended || current.IsActive != suspended.IsActive {
				t.Fatal("rolled-back account mutation changed current state")
			}
			proof(read(r), suspended.ID, true, true, true, before.Revision)
		}
	}

	// Check real denial, not a CHECK/uniqueness/immutability error masking grants.
	deny := func(db *gorm.DB, statement string, args ...any) {
		t.Helper()
		tx := db.Begin()
		if tx.Error != nil {
			t.Fatal("begin permission probe")
		}
		err := tx.Exec(statement, args...).Error
		rollbackErr := tx.Rollback().Error
		var denied *pgconn.PgError
		if rollbackErr != nil || !errors.As(err, &denied) || denied.Code != "42501" {
			t.Fatal("fixture role did not deny forbidden DML")
		}
	}
	for _, table := range []string{"auth_account_state_heads", "auth_account_state_facts", "auth_account_state_coverage", "auth_rating_account_snapshots"} {
		deny(writer, "DELETE FROM public."+table)
		column := "user_id = user_id"
		switch table {
		case "auth_account_state_coverage":
			column = "started_at = started_at"
		case "auth_rating_account_snapshots":
			column = "evidence_json = evidence_json"
		}
		deny(writer, "UPDATE public."+table+" SET "+column)
	}
	deny(writer, "INSERT INTO public.auth_account_state_heads (user_id, revision, effective_at) VALUES (?, 1, ?)", uuid.NewString(), coverage)
	deny(writer, "INSERT INTO public.auth_account_state_facts (user_id, revision, effective_at, present, active, suspended) VALUES (?, 1, ?, true, true, false)", uuid.NewString(), coverage)
	deny(writer, "INSERT INTO public.auth_account_state_coverage (singleton, started_at) VALUES (true, ?)", coverage)
	deny(writer, "INSERT INTO public.auth_rating_account_snapshots (rating_input_id, evidence_id, request_json, evidence_json) VALUES (?, ?, '{}'::jsonb, '{}'::jsonb)", uuid.NewString(), uuid.NewString())
	deny(observer, "UPDATE public.users SET is_active = false WHERE id = ?", baselineID)
	deny(observer, "DELETE FROM public.users WHERE id = ?", baselineID)
	deny(observer, "INSERT INTO public.users (id, username, email, password) VALUES (?, 'forbidden-history-fixture', 'forbidden@example.invalid', 'synthetic')", uuid.NewString())
	deny(observer, "UPDATE public.auth_account_state_facts SET active = false WHERE user_id = ?", baselineID)
	deny(observer, "DELETE FROM public.auth_account_state_facts WHERE user_id = ?", baselineID)
	deny(observer, "INSERT INTO public.auth_account_state_facts (user_id, revision, effective_at, present, active, suspended) VALUES (?, 1, ?, true, true, false)", uuid.NewString(), coverage)
	deny(observer, "UPDATE public.auth_rating_account_snapshots SET evidence_json = '{}'::jsonb WHERE rating_input_id = ?", bound.RatingInputID)
	deny(observer, "DELETE FROM public.auth_rating_account_snapshots WHERE rating_input_id = ?", bound.RatingInputID)
	if replay := read(bound); !reflect.DeepEqual(replay, original) {
		t.Fatal("permission probes changed immutable evidence")
	}

	serialized, err := json.Marshal(original)
	if err != nil {
		t.Fatal("serialize private account-only evidence")
	}
	for _, forbidden := range []string{"email", "username", "full_name", "password", "role", "disqualified", "flagged", "flags_available", "disqualification", "f22", "@example.invalid", "Synthetic History Private Marker", "synthetic-history-password-marker"} {
		if strings.Contains(strings.ToLower(string(serialized)), strings.ToLower(forbidden)) {
			t.Fatal("private or external-capability field escaped account-only evidence")
		}
	}
	if err := observerPool.Close(); err != nil {
		t.Fatal("close private observer pool")
	}
	got, err := service.Snapshot(ctx, request(cutoff, baselineID))
	if err != accountstate.ErrUnavailable || !reflect.DeepEqual(got, accountstate.AccountEvidence{}) {
		t.Fatal("closed observer database did not return sanitized unavailable")
	}
}
