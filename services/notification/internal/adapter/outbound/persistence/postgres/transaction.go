package postgres

import (
	"bytes"
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"sort"
	"time"
)

// EffectWriter is an owning SQL adapter, not an application/network callback. Feature owners supply only
// their reviewed SQL mutations. This foundation does not implement Inbox or moderation business behavior.
type EffectWriter interface {
	WriteSQL(context.Context, pgx.Tx, entity.Effect) error
}
type Store struct {
	Pool   *pgxpool.Pool
	Writer EffectWriter
}

func rollback(tx pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = tx.Rollback(ctx)
}
func disposition(ctx context.Context, tx pgx.Tx, d entity.Disposition) error {
	tag, err := tx.Exec(ctx, `INSERT INTO transport_dispositions(topic,partition,offset_value,value_digest,category,seen_at) VALUES($1,$2,$3,$4,$5,$6)
 ON CONFLICT(topic,partition,offset_value) DO UPDATE SET category=EXCLUDED.category
 WHERE transport_dispositions.value_digest=EXCLUDED.value_digest`, d.Position.Topic, d.Position.Partition, d.Position.Offset, d.Digest[:], d.Category, d.SeenAt)
	if err != nil {
		return domain.ErrUnavailable
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (s *Store) RecordDisposition(ctx context.Context, d entity.Disposition) error {
	if d.Category == "completed" || s.Pool == nil {
		return domain.ErrConflict
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.ErrUnavailable
	}
	defer rollback(tx)
	if err = disposition(ctx, tx, d); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.ErrUnavailable
	}
	return nil
}
func (s *Store) ApplyFactOnce(ctx context.Context, f entity.Fact, effects []entity.Effect, d entity.Disposition) (entity.CommitResult, error) {
	if s.Pool == nil || (len(effects) > 0 && s.Writer == nil) || d.Category != "completed" {
		return entity.CommitResult{}, domain.ErrConflict
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return entity.CommitResult{}, domain.ErrUnavailable
	}
	defer rollback(tx)
	tag, err := tx.Exec(ctx, `INSERT INTO event_receipts(source,event_id,event_type,subject,known_digest,occurred_at,received_at) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`, f.Source, f.ID.String(), f.Type, f.Subject, f.Digest[:], f.OccurredAt, d.SeenAt)
	if err != nil {
		return entity.CommitResult{}, domain.ErrUnavailable
	}
	result := entity.CommitResult{Existing: tag.RowsAffected() == 0}
	if result.Existing {
		var prior []byte
		if err = tx.QueryRow(ctx, `SELECT known_digest FROM event_receipts WHERE source=$1 AND event_id=$2`, f.Source, f.ID.String()).Scan(&prior); err != nil {
			return result, domain.ErrUnavailable
		}
		if !bytes.Equal(prior, f.Digest[:]) {
			return result, domain.ErrConflict
		}
	} else {
		plan := append([]entity.Effect(nil), effects...)
		sort.Slice(plan, func(i, j int) bool { return plan[i].RecipientID.String() < plan[j].RecipientID.String() })
		for _, effect := range plan {
			_, err = tx.Exec(ctx, `INSERT INTO recipient_state(recipient_id) VALUES($1) ON CONFLICT DO NOTHING`, effect.RecipientID.String())
			if err != nil {
				return result, domain.ErrUnavailable
			}
			var version int64
			if err = tx.QueryRow(ctx, `SELECT version FROM recipient_state WHERE recipient_id=$1 FOR UPDATE`, effect.RecipientID.String()).Scan(&version); err != nil {
				return result, domain.ErrUnavailable
			}
			if filter, ok := s.Writer.(interface {
				allow(context.Context, pgx.Tx, entity.Effect) (bool, error)
			}); ok {
				allowed, e := filter.allow(ctx, tx, effect)
				if e != nil {
					return result, e
				}
				if !allowed {
					continue
				}
			}
			_, err = tx.Exec(ctx, `INSERT INTO effect_receipts(source,event_id,recipient_id,effect_kind,target_id) VALUES($1,$2,$3,$4,$5)`, f.Source, f.ID.String(), effect.RecipientID.String(), effect.Channel, effect.TargetID.String())
			if err != nil {
				return result, domain.ErrConflict
			}
			if err = s.Writer.WriteSQL(ctx, tx, effect); err != nil {
				return result, err
			}
		}
	}
	if err = disposition(ctx, tx, d); err != nil {
		return result, err
	}
	if err = tx.Commit(ctx); err != nil {
		return result, domain.ErrUnavailable
	}
	return result, nil
}

var _ interface {
	RecordDisposition(context.Context, entity.Disposition) error
} = (*Store)(nil)
