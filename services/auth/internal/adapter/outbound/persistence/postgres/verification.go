package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"gorm.io/gorm"
)

type verificationRepository struct {
	*userRepository
	changes *followStore
}

func NewVerificationRepository(db *gorm.DB) (outbound.VerificationRepository, error) {
	r := &verificationRepository{userRepository: &userRepository{db: db}}
	if schema.AuthRuntimeVersion() == 6 {
		store, err := newFollowStore(db)
		if err != nil {
			return nil, err
		}
		r.changes = store
	}
	return r, nil
}

func (r *verificationRepository) ActivateVerified(ctx context.Context, id string) error {
	db, err := r.db.DB()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var at time.Time
	err = tx.QueryRowContext(ctx, `UPDATE users SET is_active=true, updated_at=clock_timestamp()
 WHERE id=$1 AND is_active IS FALSE RETURNING updated_at`, id).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrUserAlreadyActive
	}
	if err != nil {
		return err
	}
	if r.changes != nil {
		if err = r.changes.accountEvent(ctx, tx, uuid.NewString(), verifiedType, at, map[string]string{"user_id": id}); err != nil {
			return err
		}
	}
	return tx.Commit()
}
