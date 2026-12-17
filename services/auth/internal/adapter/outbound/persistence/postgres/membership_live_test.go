package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/schema"
	jwtadapter "go-judge-system/services/auth/internal/adapter/outbound/jwt"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/application/usecase/membership"
	"go-judge-system/services/auth/internal/domain"
	"go-judge-system/services/auth/internal/domain/entity"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type membershipSessions struct{}

func (membershipSessions) GetLogoutAllIAT(context.Context, string) (int64, error) { return 0, nil }
func (membershipSessions) SetLogoutAllIAT(context.Context, string, int64) error   { return nil }

// Enrolled only by the existing disposable PostgreSQL runner. No remote DSN.
func TestMembershipPostgresFlow(t *testing.T) {
	port := os.Getenv("ASTRACODE_MEMBERSHIP_TEST_PGPORT")
	if port == "" {
		t.Skip("run scripts/test-postgres-integration.sh TestMembershipPostgresFlow with the disposable fixture")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		t.Fatal("invalid disposable PostgreSQL loopback port")
	}
	db, err := gorm.Open(postgres.Open(fmt.Sprintf("host=127.0.0.1 port=%d user=membership_fixture password=membership_fixture dbname=auth_membership_test sslmode=disable", p)), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("open disposable fixture")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	sqlDB.SetMaxOpenConns(6)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	if err := schema.VerifyFixture(ctx, sqlDB, "auth"); err != nil {
		t.Fatal(err)
	}
	user := &entity.User{ID: uuid.NewString(), Username: "membership-fixture", Email: "membership@example.invalid", FullName: "Synthetic Fixture", Password: "fixture-hash", Role: rbac.RoleUser, IsActive: true}
	other := &entity.User{ID: uuid.NewString(), Username: "other-fixture", Email: "other@example.invalid", FullName: "Synthetic Other", Password: "other-hash", Role: rbac.RoleUser, IsActive: true}
	users := NewUserRepository(db)
	for _, u := range []*entity.User{user, other} {
		if err := users.CreateUser(ctx, u); err != nil {
			t.Fatal("seed fixture user")
		}
	}
	repo := NewMembershipRepository(db)
	jwt := jwtadapter.NewJWTProvider(config.JWTConfig{AccessSecret: "synthetic-membership-fixture-access", RefreshSecret: "synthetic-membership-fixture-refresh", AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour})
	uc := membership.NewService(repo, jwt, membershipSessions{})
	actor := auth.Claims{UserID: user.ID, Role: rbac.RoleUser, TokenIssuedAt: time.Now().Unix()}
	admin := auth.Claims{UserID: other.ID, Role: rbac.RoleAdmin}
	count := func(want int64) {
		t.Helper()
		var got int64
		if err := db.WithContext(ctx).Model(&membershipAuditDAO{}).Count(&got).Error; err != nil || got != want {
			t.Fatalf("audit count = %d, want %d (error=%v)", got, want, err)
		}
	}

	t.Run("fresh_schema_free_account", func(t *testing.T) {
		res, err := uc.GetSelf(ctx, actor)
		if err != nil || res.Active || res.PremiumUntil != nil {
			t.Fatalf("free account status: %v", err)
		}
	})
	request := dto.CheckoutRequest{RequestID: uuid.NewString(), Confirm: true}
	t.Run("concurrent_checkout_retry_once", func(t *testing.T) {
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for range 8 {
			wg.Go(func() {
				res, err := uc.Checkout(ctx, actor, request)
				if err == nil && (!res.Membership.Active || res.Membership.PremiumUntil == nil) {
					err = errors.New("missing renewed entitlement")
				}
				errs <- err
			})
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("concurrent checkout: %v", err)
			}
		}
		count(1)
		own, e := uc.GetSelf(ctx, actor)
		if e != nil || len(own.Receipts) != 1 {
			t.Fatalf("checkout receipts: %v", e)
		}
		otherStatus, e := uc.GetSelf(ctx, admin)
		if e != nil || len(otherStatus.Receipts) != 0 {
			t.Fatal("foreign checkout disclosed")
		}
		replayed, e := uc.Checkout(ctx, actor, request)
		if e != nil || replayed.Receipt.ID == "" || replayed.Receipt.ID != own.Receipts[0].ID || !replayed.Receipt.PremiumUntil.Equal(own.Receipts[0].PremiumUntil) {
			t.Fatal("unstable receipt")
		}
		current, err := repo.GetUser(ctx, user.ID)
		if err != nil || current.PremiumUntil == nil || time.Until(*current.PremiumUntil) > entity.MembershipDuration {
			t.Fatal("checkout must grant only one30-day duration")
		}
	})
	t.Run("concurrent_distinct_grants_no_lost_renewal", func(t *testing.T) {
		before, _ := repo.GetUser(ctx, user.ID)
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for range 2 {
			wg.Go(func() {
				_, err := uc.Grant(ctx, admin, user.ID, dto.MembershipRequest{RequestID: uuid.NewString()})
				errs <- err
			})
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		after, _ := repo.GetUser(ctx, user.ID)
		if !after.PremiumExpiry().Equal(before.PremiumExpiry().Add(2 * entity.MembershipDuration)) {
			t.Fatal("concurrent grants lost an extension")
		}
		count(3)
	})
	t.Run("revoke_then_old_checkout_replay", func(t *testing.T) {
		res, err := uc.Revoke(ctx, admin, user.ID, dto.MembershipRequest{RequestID: uuid.NewString()})
		if err != nil || res.Active || res.PremiumUntil != nil {
			t.Fatalf("revoke: %v", err)
		}
		replay, err := uc.Checkout(ctx, actor, request)
		if err != nil || replay.Membership.Active || replay.Membership.PremiumUntil != nil {
			t.Fatalf("checkout replay resurrected revoked membership: %v", err)
		}
		count(4)
	})
	t.Run("unauthorized_and_suspended_denials", func(t *testing.T) {
		if _, err := uc.Grant(ctx, actor, other.ID, dto.MembershipRequest{RequestID: uuid.NewString()}); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("nonadmin grant: %v", err)
		}
		if err := db.WithContext(ctx).Model(&UserDAO{}).Where("id = ?", user.ID).Update("is_suspended", true).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := uc.Checkout(ctx, actor, dto.CheckoutRequest{RequestID: uuid.NewString(), Confirm: true}); !errors.Is(err, domain.ErrUserSuspended) {
			t.Fatalf("suspended checkout: %v", err)
		}
		if _, err := uc.Revoke(ctx, admin, user.ID, dto.MembershipRequest{RequestID: uuid.NewString()}); err != nil {
			t.Fatalf("admin must revoke suspended target: %v", err)
		}
		count(5)
	})
	t.Run("audit_failure_rolls_back_real_membership_write", func(t *testing.T) {
		err := repo.WithLockedUser(ctx, other.ID, func(u *entity.User, writer outbound.MembershipWriter) error {
			u.RenewPremium(time.Now())
			if err := writer.SetPremium(ctx, u); err != nil {
				return err
			}
			return writer.AppendAudit(ctx, &entity.MembershipAudit{ID: uuid.NewString(), RequestID: "not-a-uuid", ActorID: other.ID, UserID: other.ID, Action: entity.MembershipGrant, CreatedAt: time.Now()})
		})
		if err == nil {
			t.Fatal("invalid audit unexpectedly committed")
		}
		current, err := repo.GetUser(ctx, other.ID)
		if err != nil || current.PremiumUntil != nil {
			t.Fatal("failed audit did not roll back premium update")
		}
		count(5)
	})
	t.Run("audit_is_append_only_and_target_fields_preserved", func(t *testing.T) {
		for _, statement := range []string{"UPDATE membership_audit SET action = 'revoke'", "DELETE FROM membership_audit"} {
			if db.WithContext(ctx).Exec(statement).Error == nil {
				t.Fatal("audit mutation was allowed")
			}
		}
		current, err := repo.GetUser(ctx, user.ID)
		if err != nil || current.Role != user.Role || current.Password != user.Password || current.Username != user.Username {
			t.Fatal("membership changed unrelated account fields")
		}
		count(5)
	})
}
