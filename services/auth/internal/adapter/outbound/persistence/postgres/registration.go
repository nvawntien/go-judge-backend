package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go-judge-system/pkg/schema"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/entity"
)

type registrationRepository struct {
	*userRepository
	changes *followStore
}

func NewRegistrationRepository(db *gorm.DB) (outbound.RegistrationRepository, error) {
	users := &userRepository{db: db}
	if schema.AuthRuntimeVersion() != 8 {
		return users, nil
	}
	changes, err := newFollowStore(db)
	if err != nil {
		return nil, err
	}
	return &registrationRepository{users, changes}, nil
}

func (r *registrationRepository) CreateUser(ctx context.Context, user *entity.User) error {
	return r.db.WithContext(ctx).Transaction(func(db *gorm.DB) error {
		tx, ok := db.Statement.ConnPool.(*sql.Tx)
		if !ok {
			return gorm.ErrInvalidTransaction
		}
		var at time.Time
		if err := tx.QueryRowContext(ctx, "SELECT clock_timestamp()").Scan(&at); err != nil {
			return err
		}
		account := *user
		account.CreatedAt, account.UpdatedAt = at, at
		users := userRepository{db: db}
		if err := users.CreateUser(ctx, &account); err != nil {
			return err
		}
		return r.changes.accountEvent(ctx, tx, uuid.NewString(), registeredType, at, map[string]string{"user_id": account.ID})
	})
}
