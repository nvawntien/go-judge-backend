//go:build contestdemo

// Local Auth bootstrap for the isolated Compose project only.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/schema"
	repo "go-judge-system/services/auth/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/auth/internal/adapter/outbound/security"
	"go-judge-system/services/auth/internal/domain/entity"
	"go-judge-system/services/auth/internal/domain/valueobject"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"os"
	"time"
)

func check(e error) {
	if e != nil {
		panic("fixture unavailable")
	}
}
func main() {
	if os.Getenv("LOCAL_CONTEST_BOOTSTRAP") != "contest" || os.Getenv("PGSERVICE") != "" {
		panic("requires scripts/contest-local.sh")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, e := gorm.Open(postgres.Open("host=127.0.0.1 user=auth_contest_runtime dbname=auth_db port=5432 sslmode=disable"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	check(e)
	pool, e := db.DB()
	check(e)
	defer pool.Close()
	check(schema.VerifyVersion(ctx, pool, "auth_db", schema.AuthVersion))
	const path = "environment/.contest/accounts.json"
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		panic("refusing to overwrite demo credentials")
	}
	f, e := os.CreateTemp("environment/.contest", "demo-users-")
	check(e)
	defer os.Remove(f.Name())
	defer f.Close()
	credentials := map[string]string{}
	check(db.Transaction(func(tx *gorm.DB) error {
		users := repo.NewUserRepositoryForManagedSchema(tx)
		for _, id := range []string{"contest_host", "contest_learner_a", "contest_learner_b"} {
			pw := rand.Text() + "Z9!"
			hash, e := security.NewBcryptHasher().HashAndSalt([]byte(pw))
			check(e)
			email, e := valueobject.NewEmail(id + "@example.invalid")
			check(e)
			u := entity.NewUser(id, id, email, valueobject.NewPasswordFromHash(hash))
			u.Activate()
			if id == "contest_host" {
				u.AssignRole(rbac.RoleAdmin)
			}
			check(users.CreateUser(ctx, u))
			credentials[id] = pw
		}
		if err := json.NewEncoder(f).Encode(credentials); err != nil {
			return err
		}
		return f.Sync()
	}))
	check(os.Link(f.Name(), path))
}
