package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/auth/internal/domain/accountstate"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"os"
	"strconv"
	"testing"
	"time"
)

// Opt in only through the existing disposable Auth fixture, never a supplied DSN.
func TestReviewAccountObservationPostgres(t *testing.T) {
	raw := os.Getenv("ASTRACODE_MEMBERSHIP_TEST_PGPORT")
	if raw == "" {
		t.Skip("requires existing disposable Auth fixture")
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		t.Fatal("invalid loopback fixture port")
	}
	db, err := gorm.Open(pg.Open(fmt.Sprintf("host=127.0.0.1 port=%d user=membership_fixture password=membership_fixture dbname=auth_membership_test sslmode=disable", port)), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal("open fixture")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal("open fixture pool")
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if schema.VerifyFixture(ctx, sqlDB, "auth") != nil {
		t.Fatal("fixture identity/schema/empty check failed")
	}
	id := uuid.New()
	// Retain a nonnil premium marker to exercise the runner's existing guarded
	// downgrade. Neither role nor premium status changes current eligibility.
	err = db.WithContext(ctx).Exec(`INSERT INTO public.users(id,username,email,password,role,is_active,is_suspended,premium_until)
 VALUES (?,'review-observation-fixture','review-fixture@example.invalid','synthetic-hash','moderator',true,false,clock_timestamp()+interval '1 day')`, id).Error
	if err != nil {
		t.Fatal("seed dedicated synthetic fixture")
	}
	reader, err := NewCurrentAccountStateReader(db)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want bool, account uuid.UUID) {
		t.Helper()
		var before, after time.Time
		if err := db.WithContext(ctx).Raw("SELECT clock_timestamp()").Scan(&before).Error; err != nil {
			t.Fatal("read primary clock")
		}
		state, observed, err := reader.ObserveCurrentAccountState(ctx, account)
		if err != nil {
			t.Fatal("actual owning observation failed")
		}
		if err := db.WithContext(ctx).Raw("SELECT clock_timestamp()").Scan(&after).Error; err != nil {
			t.Fatal("read primary clock")
		}
		if state.Visible() != want || observed.IsZero() || observed.Before(before) || observed.After(after) {
			t.Fatal("incorrect owning state/time observation")
		}
	}
	check(true, id)
	tx := db.WithContext(ctx).Begin()
	if tx.Error != nil {
		t.Fatal("begin isolated transaction")
	}
	transactionReader, err := NewCurrentAccountStateReader(tx)
	if err != nil {
		_ = tx.Rollback()
		t.Fatal("construct transaction guard fixture")
	}
	state, stamp, observationErr := transactionReader.ObserveCurrentAccountState(ctx, id)
	if err := tx.Rollback().Error; err != nil {
		t.Fatal("rollback transaction guard fixture")
	}
	if observationErr != accountstate.ErrUnavailable || state != (accountstate.Current{}) || !stamp.IsZero() {
		t.Fatal("enclosing transaction accepted as fresh primary observation")
	}
	for _, change := range []struct {
		sql     string
		want    bool
		invalid bool
	}{
		{"UPDATE users SET is_suspended=true WHERE id=?", false, false},
		{"UPDATE users SET is_suspended=false,is_active=false WHERE id=?", false, false},
		{"UPDATE users SET is_active=true,is_suspended=NULL WHERE id=?", false, true},
		{"UPDATE users SET is_suspended=false,is_active=NULL WHERE id=?", false, true},
		{"UPDATE users SET is_active=true WHERE id=?", true, false},
	} {
		err := db.WithContext(ctx).Exec(change.sql, id).Error
		if change.invalid {
			// Goose 4 rejects ambiguous states before the observation can see them.
			var failure *pgconn.PgError
			if !errors.As(err, &failure) || failure.Code != "P0001" || failure.Message != "account history requires explicit account state" {
				t.Fatal("expected account history to reject unknown state")
			}
			var unchanged bool
			if err := db.WithContext(ctx).Raw("SELECT is_active IS FALSE AND is_suspended IS FALSE FROM public.users WHERE id=?", id).Scan(&unchanged).Error; err != nil || !unchanged {
				t.Fatal("invalid state did not roll back")
			}
		} else if err != nil {
			t.Fatal("mutate isolated synthetic state")
		}
		check(change.want, id)
	}
	check(false, uuid.New())
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, _, err := reader.ObserveCurrentAccountState(canceled, id); err != context.Canceled {
		t.Fatal("lost cancellation")
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal("close fixture connection")
	}
	state, at, err := reader.ObserveCurrentAccountState(ctx, id)
	if err != accountstate.ErrUnavailable || state != (accountstate.Current{}) || !at.IsZero() {
		t.Fatal("closed source leaked result/error")
	}
}
