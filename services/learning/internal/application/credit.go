package application

import (
	"context"
	"go-judge-system/services/learning/internal/domain"
)

// Evidence is supplied only by an authenticated owner adapter.
type Evidence struct {
	Source, EventID, AttemptID, UserID string
	Item                               domain.Item
	Digest                             [32]byte
	Qualified                          bool
}

type CreditTx interface {
	Tx
	Seen(Evidence) (bool, error)
	Record(Evidence) error
	Complete(string, domain.NodeKey) error
}

func (p *PracticeProjection) Consume(ctx context.Context, e Evidence) error {
	return p.store.Transact(ctx, func(base Tx) error {
		tx, ok := base.(CreditTx)
		if !ok {
			return ErrForbidden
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

func practiceTransitions(tx CreditTx, e Evidence, old map[domain.Item]bool) error {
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
func recordDelta(tx CreditTx, user string, r domain.Roadmap, prior domain.Progress, before map[domain.Item]bool, current domain.Progress, after map[domain.Item]bool) error {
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
