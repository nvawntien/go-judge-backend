package postgres

import (
	"context"
	"go-judge-system/services/notification/internal/application/usecase/social"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// ModerationStore delegates to the Foundation transaction with a writer bound to each fact.
type ModerationStore struct {
	community   bool
	premiumMail bool
	pool        *pgxpool.Pool
}

func NewModerationStore(pool *pgxpool.Pool) *ModerationStore {
	return &ModerationStore{pool: pool}
}

func (s *ModerationStore) ApplyFactOnce(ctx context.Context, fact entity.Fact, effects []entity.Effect, disposition entity.Disposition) (entity.CommitResult, error) {
	store := Store{Pool: s.pool, Writer: moderationEffectWriter{premiumMail: s.premiumMail, community: s.community, fact: fact, createdAt: disposition.SeenAt}}
	return store.ApplyFactOnce(ctx, fact, effects, disposition)
}

func (s *ModerationStore) RecordDisposition(ctx context.Context, disposition entity.Disposition) error {
	store := Store{Pool: s.pool}
	return store.RecordDisposition(ctx, disposition)
}

var _ outbound.EffectUnitOfWork = (*ModerationStore)(nil)

type moderationEffectWriter struct {
	community   bool
	premiumMail bool
	fact        entity.Fact
	createdAt   time.Time
}

func (w moderationEffectWriter) WriteSQL(ctx context.Context, tx pgx.Tx, effect entity.Effect) error {
	if w.fact.Source == social.DiscussionSource {
		want, valid := social.Discussion(w.fact, effect.RecipientID)
		if !valid || want != effect {
			return domain.ErrConflict
		}
		_, err := tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,source,event_id,fact_recipient,effect_kind)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$2,'in_app')`, effect.TargetID, effect.RecipientID, effect.Kind, effect.LogicalKey, w.fact.OccurredAt, w.createdAt, w.fact.Source, w.fact.ID)
		if err != nil {
			return domain.ErrUnavailable
		}
		return incrementInbox(ctx, tx, effect.RecipientID.String())
	}
	if effect.Kind == entity.PremiumGranted || effect.Kind == entity.PremiumExpiring || effect.Kind == entity.PremiumExpired {
		want := social.PremiumType
		if effect.Kind == entity.PremiumGranted {
			want = social.EntitlementType
		}
		if !w.community || w.fact.Type != want || w.fact.Source != social.Source || effect.RecipientID.String() != w.fact.Subject || effect.Channel != string(entity.InApp) || effect.Reference != (entity.Reference{}) {
			return domain.ErrConflict
		}
		_, err := tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,source,event_id,fact_recipient,effect_kind)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$2,'in_app')`, effect.TargetID, effect.RecipientID, effect.Kind, effect.LogicalKey, w.fact.OccurredAt, w.createdAt, w.fact.Source, w.fact.ID)
		if err != nil {
			return domain.ErrUnavailable
		}
		if w.premiumMail {
			p := effect.PremiumMail
			if p.InboxID != effect.TargetID || p.RecipientID != effect.RecipientID || p.Kind() != effect.Kind || !p.EligibleAt(w.fact.OccurredAt) {
				return domain.ErrConflict
			}
			if _, err = tx.Exec(ctx, `INSERT INTO premium_mail(inbox_id,recipient_id,term_id,notice,expires_at) VALUES ($1,$2,$3,$4,$5)`, p.InboxID, p.RecipientID, p.TermID, p.Notice, p.ExpiresAt); err != nil {
				return domain.ErrUnavailable
			}
		}
		return incrementInbox(ctx, tx, effect.RecipientID.String())
	}
	if effect.Kind == entity.UserFollowed || effect.Kind == entity.DesignGraded {
		typ, source := social.FollowType, social.Source
		if effect.Kind == entity.DesignGraded {
			typ, source = social.GradeType, social.LearningSource
		}
		if w.fact.Type != typ || w.fact.Source != source || effect.RecipientID.String() != w.fact.Subject || effect.Channel != string(entity.InApp) || effect.Reference != (entity.Reference{}) {
			return domain.ErrConflict
		}
		_, err := tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,source,event_id,fact_recipient,effect_kind)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$2,'in_app')`, effect.TargetID, effect.RecipientID, effect.Kind, effect.LogicalKey, w.fact.OccurredAt, w.createdAt, w.fact.Source, w.fact.ID)
		if err != nil {
			return domain.ErrUnavailable
		}
		return incrementInbox(ctx, tx, effect.RecipientID.String())
	}
	ref := effect.Reference
	if effect.Channel != string(entity.InApp) || ref.Subject != w.fact.Subject {
		return domain.ErrConflict
	}
	var decisionID, reasonCategory any
	switch effect.Kind {
	case entity.PrecheckFailed:
	case entity.ModerationApproved, entity.ModerationChangesRequested:
		decisionID = ref.DecisionID.String()
	case entity.ModerationRejected:
		decisionID = ref.DecisionID.String()
		reasonCategory = ref.ReasonCategory
	default:
		return domain.ErrConflict
	}

	const insert = `INSERT INTO inbox_items (
		id, recipient_id, kind, effect_key, occurred_at, created_at,
		source, event_id, fact_recipient, effect_kind, content_kind, content_id,
		review_id, decision_id, reason_category
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $2, $9, $10, $11, $12, $13, $14)`
	recipient := effect.RecipientID.String()
	if _, err := tx.Exec(ctx, insert, effect.TargetID.String(), recipient, string(effect.Kind), effect.LogicalKey,
		w.fact.OccurredAt, w.createdAt, w.fact.Source, w.fact.ID.String(), effect.Channel,
		ref.ContentKind, ref.Subject, ref.ReviewID.String(), decisionID, reasonCategory); err != nil {
		return domain.ErrUnavailable
	}

	return incrementInbox(ctx, tx, recipient)
}
func incrementInbox(ctx context.Context, tx pgx.Tx, recipient string) error {
	// The Foundation Store already holds the recipient row lock in this transaction.
	const increment = `UPDATE recipient_state SET version = version + 1 WHERE recipient_id = $1`
	tag, err := tx.Exec(ctx, increment, recipient)
	if err != nil {
		return domain.ErrUnavailable
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrConflict
	}
	return nil
}

func NewCommunityStore(pool *pgxpool.Pool) *ModerationStore {
	return &ModerationStore{pool: pool, community: true}
}
