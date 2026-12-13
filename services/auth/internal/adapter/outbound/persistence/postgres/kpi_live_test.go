package postgres

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"go-judge-system/pkg/schema"
	"go-judge-system/services/auth/internal/domain/analytics"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Enroll only in the existing disposable Auth fixture, never a supplied DSN.
// Subtests intentionally accumulate retained history; do not run them in parallel
// or remove their data, which also exercises the runner's guarded downgrade.
func TestKPISourcePostgresCounts(t *testing.T) {
	port := os.Getenv("ASTRACODE_MEMBERSHIP_TEST_PGPORT")
	if port == "" {
		t.Skip("requires the existing disposable Auth PostgreSQL fixture")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		t.Fatal("invalid disposable PostgreSQL loopback port")
	}
	db, err := gorm.Open(pg.Open(fmt.Sprintf("host=127.0.0.1 port=%d user=membership_fixture password=membership_fixture dbname=auth_membership_test sslmode=disable", p)), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal("open disposable fixture")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal("obtain disposable fixture connection")
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	if err := schema.VerifyFixture(ctx, sqlDB, "auth"); err != nil {
		t.Fatal("disposable Auth fixture verification failed")
	}
	reader, err := NewKPISourceReader(db)
	if err != nil {
		t.Fatal("construct KPI reader")
	}
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	interval := analytics.Interval{Start: start, EndExclusive: end}
	before := start.Add(-time.Microsecond)
	current := start.Add(24 * time.Hour)
	later := current.Add(24 * time.Hour)
	assertCounts := func(t *testing.T, accounts, checkouts int64) {
		t.Helper()
		got, err := reader.ReadKPICounts(ctx, interval)
		want := analytics.Counts{AccountsCreated: accounts, FirstQualifyingMockCheckouts: checkouts}
		if err != nil {
			t.Fatal("read KPI counts failed")
		}
		if got != want {
			t.Fatalf("KPI counts = %+v, want %+v", got, want)
		}
	}
	// Raw parameterized INSERTs preserve exact fixture timestamps and use only
	// the owning migrations' columns; no AutoMigrate or fixture DDL is needed.
	var sequence int
	nextID := func() string {
		sequence++
		return fmt.Sprintf("00000000-0000-4000-8000-%012d", sequence)
	}
	user := func(t *testing.T, created time.Time) string {
		t.Helper()
		id := nextID()
		if err := db.WithContext(ctx).Exec(`INSERT INTO public.users
			(id, username, email, password, role, is_active, is_suspended, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'user', true, false, ?, ?)`,
			id, "kpi-fixture-"+id, "kpi-"+id+"@example.invalid", "synthetic-fixture-hash", created, created).Error; err != nil {
			t.Fatal("insert synthetic KPI account")
		}
		return id
	}
	audit := func(t *testing.T, actor, target, action string, created time.Time, previous, premium *time.Time) {
		t.Helper()
		if err := db.WithContext(ctx).Exec(`INSERT INTO public.membership_audit
			(id, request_id, actor_id, user_id, action, previous_premium_until, premium_until, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, nextID(), nextID(), actor, target, action, previous, premium, created).Error; err != nil {
			t.Fatal("insert synthetic KPI membership audit")
		}
	}

	t.Run("empty_source", func(t *testing.T) {
		assertCounts(t, 0, 0)
	})
	t.Run("account_start_inclusive_end_exclusive", func(t *testing.T) {
		for _, created := range []time.Time{before, start, end.Add(-time.Microsecond), end} {
			user(t, created)
		}
		assertCounts(t, 2, 0)
	})
	t.Run("earlier_qualifying_checkout_then_repurchase", func(t *testing.T) {
		id := user(t, before.AddDate(0, -2, 0))
		expired := start.Add(-time.Hour)
		future := end.Add(24 * time.Hour)
		audit(t, id, id, "checkout", start.AddDate(0, -1, 0), nil, &expired)
		audit(t, id, id, "checkout", current, &expired, &future)
		assertCounts(t, 2, 0)
	})
	t.Run("first_current_checkout_and_repeat_count_once", func(t *testing.T) {
		id := user(t, before)
		firstExpiry := current.Add(time.Hour)
		secondExpiry := later.Add(time.Hour)
		audit(t, id, id, "checkout", current, nil, &firstExpiry)
		audit(t, id, id, "checkout", later, &firstExpiry, &secondExpiry)
		assertCounts(t, 2, 1)
	})
	t.Run("checkout_start_inclusive_end_exclusive", func(t *testing.T) {
		for _, created := range []time.Time{start, end.Add(-time.Microsecond), end} {
			id := user(t, before)
			expiry := created.Add(time.Hour)
			audit(t, id, id, "checkout", created, nil, &expiry)
		}
		assertCounts(t, 2, 3)
	})
	t.Run("admin_grants_and_revokes_do_not_convert", func(t *testing.T) {
		admin := user(t, before)
		if err := db.WithContext(ctx).Exec("UPDATE public.users SET role = 'admin' WHERE id = ?", admin).Error; err != nil {
			t.Fatal("set synthetic fixture admin role")
		}
		id := user(t, before)
		expiry := end.Add(time.Hour)
		audit(t, admin, id, "grant", current, nil, &expiry)
		audit(t, admin, id, "revoke", later, &expiry, nil)
		assertCounts(t, 2, 3)
	})
	t.Run("active_extension_does_not_convert", func(t *testing.T) {
		id := user(t, before)
		active := later.Add(time.Hour)
		extended := active.AddDate(0, 1, 0)
		audit(t, id, id, "checkout", current, &active, &extended)
		assertCounts(t, 2, 3)
	})
	t.Run("expired_entitlement_checkout_converts", func(t *testing.T) {
		id := user(t, before)
		expired := current.Add(-time.Microsecond)
		expiry := later.Add(time.Hour)
		audit(t, id, id, "checkout", current, &expired, &expiry)
		assertCounts(t, 2, 4)
	})
	t.Run("entitlement_expiring_exactly_at_checkout_converts", func(t *testing.T) {
		id := user(t, before)
		expiry := later.Add(time.Hour)
		audit(t, id, id, "checkout", current, &current, &expiry)
		assertCounts(t, 2, 5)
	})
	t.Run("checkout_without_future_entitlement_does_not_convert", func(t *testing.T) {
		past := current.Add(-time.Microsecond)
		for _, expiry := range []*time.Time{nil, &past, &current} {
			id := user(t, before)
			audit(t, id, id, "checkout", current, nil, expiry)
		}
		assertCounts(t, 2, 5)
	})
	t.Run("cancellation", func(t *testing.T) {
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		got, err := reader.ReadKPICounts(canceled, interval)
		if err != context.Canceled || got != (analytics.Counts{}) {
			t.Fatal("canceled query must return cancellation and no counts")
		}
		assertCounts(t, 2, 5)
	})
	// Close only this test's pool, after every live assertion. Keep fixture data
	// intact so the generic Auth runner can verify the guarded-down failure.
	t.Run("sanitized_database_error", func(t *testing.T) {
		if err := sqlDB.Close(); err != nil {
			t.Fatal("close KPI fixture connection")
		}
		got, err := reader.ReadKPICounts(ctx, interval)
		if err != analytics.ErrUnavailable || got != (analytics.Counts{}) {
			t.Fatal("database failure must return only ErrUnavailable and no counts")
		}
	})
}
