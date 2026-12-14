package learning

import (
	"context"

	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

func (p *practiceProjection) Consume(ctx context.Context, e dto.Evidence) error {
	return p.store.Transact(ctx, func(base outbound.LearningTx) error {
		tx, ok := base.(outbound.CreditTx)
		if !ok {
			return domain.ErrForbidden
		}
		seen, err := tx.Seen(e)
		if err != nil || seen {
			return err
		}
		if e.Qualified {
			solved, err := tx.Solved(e.UserID)
			if err != nil {
				return err
			}
			if !solved[e.Item] {
				if err = ApplySolvedInTx(tx, e.UserID, e.Item); err != nil {
					return err
				}
				if err = practiceTransitions(tx, e, solved); err != nil {
					return err
				}
			}
		}
		return tx.Record(e)
	})
}

func practiceTransitions(tx outbound.CreditTx, e dto.Evidence, old map[domain.Item]bool) error {
	after, err := tx.Solved(e.UserID)
	if err != nil {
		return err
	}
	cursor := ""
	for {
		page, err := tx.PublishedRoadmaps(cursor, "", 50)
		if err != nil {
			return err
		}
		for _, r := range page {
			cursor = r.ID
			progress, err := tx.Progress(e.UserID, r.ID)
			if err != nil {
				return err
			}
			if len(progress.ReadingDone) == 0 {
				continue
			}
			if err = recordDelta(tx, e.UserID, r, progress, old, progress, after); err != nil {
				return err
			}
		}
		if len(page) < 50 {
			return nil
		}
	}
}

// Exclude pre-cutover successes even when they have no completion row.
// The unique insert in Complete suppresses already recorded transitions.
func recordDelta(tx outbound.CreditTx, user string, r domain.Roadmap, prior domain.Progress, before map[domain.Item]bool, current domain.Progress, after map[domain.Item]bool) error {
	old, err := domain.NewCompletions(r, prior, before, nil)
	if err != nil {
		return err
	}
	exclude := map[domain.NodeKey]bool{}
	for _, k := range old {
		exclude[k] = true
	}
	added, err := domain.NewCompletions(r, current, after, exclude)
	if err != nil {
		return err
	}
	for _, k := range added {
		if err = tx.Complete(user, k); err != nil {
			return err
		}
	}
	return nil
}

// Confirm requires a committed owner receipt. Kafka bytes alone never grant credit.
func (p *practiceProjection) Confirm(ctx context.Context, e dto.Evidence) error {
	return p.store.Transact(ctx, func(base outbound.LearningTx) error {
		tx, ok := base.(outbound.CreditTx)
		if !ok {
			return domain.ErrForbidden
		}
		seen, err := tx.Seen(e)
		if err != nil {
			return err
		}
		if !seen {
			return domain.ErrConflict
		}
		return nil
	})
}
