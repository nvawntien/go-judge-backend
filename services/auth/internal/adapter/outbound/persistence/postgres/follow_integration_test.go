package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/auth/internal/domain"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestFollowPostgres(t *testing.T) {
	port := os.Getenv("ASTRACODE_MEMBERSHIP_TEST_PGPORT")
	if port == "" {
		t.Skip("run scripts/test-postgres-integration.sh TestFollowPostgres with the disposable fixture")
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
	check(schema.VerifyFixture(ctx, sqlDB, "auth-follow"))
	repo, err := NewFollowStore(db)
	check(err)
	a, b := uuid.NewString(), uuid.NewString()
	for name, id := range map[string]string{"alpha": a, "beta": b} {
		_, err = sqlDB.ExecContext(ctx, "INSERT INTO users(id,username,email,password,is_active) VALUES($1,$2,$3,'fixture',true)", id, name, name+"@example.invalid")
		check(err)
	}
	count := func(edges, facts int) {
		t.Helper()
		var x, y, z int
		check(sqlDB.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM user_follows),(SELECT count(*) FROM outbox_facts),(SELECT count(*) FROM outbox_publications)").Scan(&x, &y, &z))
		if x != edges || y != facts || z != facts {
			t.Fatal(x, y, z)
		}
	}
	if _, err = repo.SetFollowing(ctx, a, "alpha", true); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatal(err)
	}
	ch := make(chan error, 12)
	for i := 0; i < cap(ch); i++ {
		go func() { _, err := repo.SetFollowing(ctx, a, "beta", true); ch <- err }()
	}
	for i := 0; i < cap(ch); i++ {
		check(<-ch)
	}
	count(1, 1)
	if present, err := repo.Following(ctx, b, "alpha"); err != nil || present {
		t.Fatal(err, present)
	}
	for _, incoming := range []bool{false, true} {
		name, want := "alpha", "beta"
		if incoming {
			name, want = want, name
		}
		list, err := repo.ListConnections(ctx, name, incoming, "", 21)
		if err != nil || len(list) != 1 || list[0] != want {
			t.Fatal(list, err)
		}
		list, err = repo.ListConnections(ctx, name, incoming, want, 21)
		if err != nil || len(list) != 0 {
			t.Fatal(list, err)
		}
	}
	for i := 0; i < 2; i++ {
		_, err = repo.SetFollowing(ctx, a, "beta", false)
		check(err)
	}
	count(0, 1)
	_, err = repo.SetFollowing(ctx, a, "beta", true)
	check(err)
	count(1, 2)
	_, err = sqlDB.ExecContext(ctx, "UPDATE users SET is_suspended=true WHERE id=$1", b)
	check(err)
	if list, err := repo.ListConnections(ctx, "alpha", false, "", 21); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if _, err = repo.SetFollowing(ctx, b, "alpha", true); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatal(err)
	}
	// Reject enqueue at the registry guard. The reverse edge must roll back.
	_, err = sqlDB.ExecContext(ctx, "UPDATE users SET is_suspended=false WHERE id=$1", b)
	check(err)
	_, err = sqlDB.ExecContext(ctx, "UPDATE outbox_registry_versions SET fingerprint='fixture-drift'")
	check(err)
	if _, err = repo.SetFollowing(ctx, b, "alpha", true); err == nil {
		t.Fatal("drift accepted")
	}
	count(1, 2)
}
