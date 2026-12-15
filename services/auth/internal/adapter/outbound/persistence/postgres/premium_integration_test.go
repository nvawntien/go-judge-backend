package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/entity"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestPremiumTermsPostgres(t *testing.T) {
	port := os.Getenv("ASTRACODE_MEMBERSHIP_TEST_PGPORT")
	if port == "" {
		t.Skip("run scripts/test-postgres-integration.sh TestPremiumTermsPostgres with the disposable fixture")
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
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(schema.VerifyFixture(ctx, sqlDB, "auth-notices"))
	var preserved bool
	check(sqlDB.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT FROM outbox_streams s JOIN outbox_facts f USING(producer,kind,aggregate_key)
 JOIN outbox_publications p ON p.fact_id=f.id
 WHERE f.id='prior' AND s.mapping_version='auth-account-v2' AND s.next_sequence=1
 AND f.mapping_version='auth-follow-v1' AND f.sequence=1 AND p.state='PUBLISHED'
 AND p.broker_offset=1)`).Scan(&preserved))
	if !preserved {
		t.Fatal("retained Follow sequence or publication changed")
	}
	t.Setenv("AUTH_FOLLOW_ENABLED", "true")
	t.Setenv("AUTH_PREMIUM_NOTICES", "true")
	repo, err := ProvideMembershipRepository(db)
	check(err)
	a, b := uuid.NewString(), uuid.NewString()
	for name, id := range map[string]string{"alpha": a, "beta": b} {
		_, err = sqlDB.ExecContext(ctx, "INSERT INTO users(id,username,email,password,is_active) VALUES($1,$2,$3,'fixture',true)", id, name, name+"@example.invalid")
		check(err)
	}
	publish := func() (bool, error) {
		store, e := NewPremiumSchedule(db)
		if e != nil {
			return false, e
		}
		return store.PublishDue(ctx)
	}
	grant := func(end time.Time, abort bool) error {
		return repo.WithLockedUser(ctx, a, func(u *entity.User, w outbound.MembershipWriter) error {
			audit := &entity.MembershipAudit{ID: uuid.NewString(), UserID: a, ActorID: b, RequestID: uuid.NewString(), Action: entity.MembershipGrant, CreatedAt: end.Add(-entity.MembershipDuration), PremiumUntil: &end, PreviousPremiumUntil: u.PremiumUntil}
			u.PremiumUntil = &end
			if err := w.SetPremium(ctx, u); err != nil {
				return err
			}
			if err := w.AppendAudit(ctx, audit); err != nil {
				return err
			}
			if abort {
				return context.Canceled
			}
			return nil
		})
	}
	count := func(n int) {
		t.Helper()
		var total int
		check(sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM outbox_publications WHERE id <> 'prior'").Scan(&total))
		if total != n {
			t.Fatalf("got %d publications want %d", total, n)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	if !errors.Is(grant(now.Add(time.Hour), true), context.Canceled) {
		t.Fatal("expected rollback")
	}
	count(0)
	check(grant(now.Add(time.Hour), false))
	count(1)
	type result struct {
		done bool
		err  error
	}
	results := make(chan result, 4)
	for i := 0; i < 4; i++ {
		go func() { done, err := publish(); results <- result{done, err} }()
	}
	advanced := 0
	for i := 0; i < 4; i++ {
		r := <-results
		check(r.err)
		if r.done {
			advanced++
		}
	}
	if advanced != 1 {
		t.Fatal("concurrent reminder count", advanced)
	}
	count(2)
	check(grant(now.Add(29*24*time.Hour), false))
	if done, err := publish(); done || err != nil {
		t.Fatal("renewal", err)
	}
	count(3)
	check(grant(now.Add(-time.Hour), false))
	if done, err := publish(); !done || err != nil {
		t.Fatal("expiry", err)
	}
	if done, err := publish(); done || err != nil {
		t.Fatal("replay", err)
	}
	count(5)
	var expired int
	check(sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM premium_terms WHERE expired AND NOT reminded").Scan(&expired))
	if expired != 1 {
		t.Fatal("late reminder issued")
	}
}
