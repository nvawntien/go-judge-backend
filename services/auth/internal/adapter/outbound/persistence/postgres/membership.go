package postgres

import (
	"context"
	"database/sql"
	"errors"
	"go-judge-system/pkg/schema"
	"time"

	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"go-judge-system/services/auth/internal/domain/entity"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type membershipRepository struct {
	db      *gorm.DB
	changes *followStore
}

func NewMembershipRepository(db *gorm.DB) outbound.MembershipRepository {
	return &membershipRepository{db: db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})}
}

func ProvideMembershipRepository(db *gorm.DB) (outbound.MembershipRepository, error) {
	repo := NewMembershipRepository(db).(*membershipRepository)
	if schema.AuthRuntimeVersion() == 7 {
		store, err := newFollowStore(db)
		if err != nil {
			return nil, err
		}
		repo.changes = store
	}
	return repo, nil
}

func (r *membershipRepository) GetUser(ctx context.Context, id string) (*entity.User, error) {
	var user UserDAO
	if err := r.db.WithContext(ctx).First(&user, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return toUserEntity(&user), nil
}

func (r *membershipRepository) WithLockedUser(ctx context.Context, id string, fn func(*entity.User, outbound.MembershipWriter) error) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user UserDAO
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrUserNotFound
			}
			return err
		}
		return fn(toUserEntity(&user), &membershipWriter{tx: tx, changes: r.changes})
	})
	var sqlState interface{ SQLState() string }
	if errors.As(err, &sqlState) && sqlState.SQLState() == "23505" {
		return response.NewAppError(response.CodeConflict, "membership request id is already used", nil)
	}
	return err
}

type membershipAuditDAO struct {
	ID                   string `gorm:"type:uuid;primaryKey"`
	RequestID            string `gorm:"type:uuid"`
	ActorID              string `gorm:"type:uuid"`
	UserID               string `gorm:"type:uuid"`
	Action               entity.MembershipAction
	PreviousPremiumUntil *time.Time
	PremiumUntil         *time.Time
	CreatedAt            time.Time
}

func (membershipAuditDAO) TableName() string { return "membership_audit" }

type membershipWriter struct {
	tx      *gorm.DB
	changes *followStore
}

func (w *membershipWriter) FindAudit(ctx context.Context, actorID, requestID string) (*entity.MembershipAudit, error) {
	var audit membershipAuditDAO
	err := w.tx.WithContext(ctx).Where("actor_id = ? AND request_id = ?", actorID, requestID).First(&audit).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &entity.MembershipAudit{ID: audit.ID, RequestID: audit.RequestID, ActorID: audit.ActorID,
		UserID: audit.UserID, Action: audit.Action, PreviousPremiumUntil: audit.PreviousPremiumUntil,
		PremiumUntil: audit.PremiumUntil, CreatedAt: audit.CreatedAt}, nil
}

func (w *membershipWriter) SetPremium(ctx context.Context, user *entity.User) error {
	result := w.tx.WithContext(ctx).Model(&UserDAO{}).Where("id = ?", user.ID).
		Updates(map[string]any{"premium_until": user.PremiumUntil, "updated_at": user.UpdatedAt})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return domain.ErrUserNotFound
	}
	return nil
}

func (w *membershipWriter) AppendAudit(ctx context.Context, audit *entity.MembershipAudit) error {
	err := w.tx.WithContext(ctx).Create(&membershipAuditDAO{ID: audit.ID, RequestID: audit.RequestID,
		ActorID: audit.ActorID, UserID: audit.UserID, Action: audit.Action,
		PreviousPremiumUntil: audit.PreviousPremiumUntil, PremiumUntil: audit.PremiumUntil, CreatedAt: audit.CreatedAt}).Error
	if err != nil || w.changes == nil {
		return err
	}
	tx, ok := w.tx.Statement.ConnPool.(*sql.Tx)
	if !ok {
		return errors.New("membership transaction unavailable")
	}
	return w.changes.term(ctx, tx, audit)
}

func (r *membershipRepository) RecentCheckouts(ctx context.Context, id string, limit int) ([]entity.MembershipAudit, error) {
	var rows []entity.MembershipAudit
	err := r.db.WithContext(ctx).Model(&membershipAuditDAO{}).Select("id, created_at, premium_until").
		Where("user_id = ? AND actor_id = ? AND action = ?", id, id, entity.MembershipCheckout).
		Order("created_at DESC, id DESC").Limit(limit).Find(&rows).Error
	return rows, err
}
