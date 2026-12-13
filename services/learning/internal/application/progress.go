package application

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/domain"
)

func (s *Service) Follow(ctx context.Context, a Actor, id string, follow bool, now func() time.Time) error {
	if !a.signedIn() {
		return ErrForbidden
	}
	return s.store.Transact(ctx, func(tx Tx) error {
		// Unfollow remains possible after hiding/expiry; it reads no content.
		if follow {
			if _, _, err := accessible(tx, a, id, now); err != nil {
				return err
			}
		}
		p, err := tx.Progress(a.UserID, id)
		if err != nil {
			return err
		}
		p = p.Clone()
		p.Followed = follow
		return tx.PutProgress(a.UserID, id, p)
	})
}
func (s *Service) MarkReading(ctx context.Context, a Actor, roadmapID, nodeID string, now func() time.Time) error {
	if !a.signedIn() {
		return ErrForbidden
	}
	return s.store.Transact(ctx, func(tx Tx) error {
		r, access, err := accessible(tx, a, roadmapID, now)
		if err != nil {
			return err
		}
		if access != contenttrack.Full {
			return ErrForbidden
		}
		p, solved, err := personal(tx, a, r)
		if err != nil {
			return err
		}
		status := domain.Evaluate(r, p, solved)
		for _, n := range status.Nodes {
			if n.ID != nodeID {
				continue
			}
			if !n.Eligible {
				return ErrLocked
			}
			next := p.Clone()
			next.ReadingDone[nodeID] = true
			if err := tx.PutProgress(a.UserID, roadmapID, next); err != nil {
				return err
			}
			if credit, ok := tx.(CreditTx); ok {
				return recordDelta(credit, a.UserID, r, p, solved, next, solved)
			}
			return nil
		}
		return ErrNotFound
	})
}
func (s *Service) Continue(ctx context.Context, a Actor, now func() time.Time) ([]RoadmapView, error) {
	if !a.signedIn() {
		return nil, ErrForbidden
	}
	result := []RoadmapView{}
	err := s.store.Transact(ctx, func(tx Tx) error {
		ids, err := tx.Followed(a.UserID)
		if err != nil {
			return err
		}
		ids = append([]string(nil), ids...)
		sort.Strings(ids)
		previous := ""
		for _, id := range ids {
			if id == previous {
				continue
			}
			previous = id
			v, err := read(tx, a, id, now)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if v.Followed {
				result = append(result, v)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// PracticeProjection is ONLY for trusted owner facts (future committed-result
// consumer/backfill). It is not a learner use case and must never be exposed as
// a client complete toggle. Solved facts are monotonic in this initial slice.
type PracticeProjection struct{ store Store }

func NewPracticeProjection(store Store) *PracticeProjection { return &PracticeProjection{store: store} }
func (p *PracticeProjection) ApplySolved(ctx context.Context, userID string, item domain.Item) error {
	if strings.TrimSpace(userID) == "" || !item.Valid() {
		return domain.ErrInvalid
	}
	return p.store.Transact(ctx, func(tx Tx) error {
		// After cutover only Consume can bind a solve to its receipt and completion events.
		if _, ok := tx.(CreditTx); ok {
			return ErrForbidden
		}
		return ApplySolvedInTx(tx, userID, item)
	})
}

// ApplySolvedInTx applies an already-qualified trusted owner fact using the
// caller's owning transaction. It opens no transaction and must not escape the
// Store.Transact callback. The caller owns eligibility, receipts and completion
// publication; this helper establishes none of those contracts.
func ApplySolvedInTx(tx Tx, userID string, item domain.Item) error {
	if tx == nil || strings.TrimSpace(userID) == "" || !item.Valid() {
		return domain.ErrInvalid
	}
	return tx.MarkSolved(userID, item)
}
