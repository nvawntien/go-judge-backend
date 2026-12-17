package learning

import (
	"context"
	"errors"
	"go-judge-system/services/learning/internal/application/port/inbound"
	"sort"
	"strings"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

func (s *service) Follow(ctx context.Context, a domain.Actor, id string, follow bool, now func() time.Time) error {
	if !a.SignedIn() {
		return domain.ErrForbidden
	}
	return s.store.Transact(ctx, func(tx outbound.LearningTx) error {
		// Unfollow remains possible after hiding/expiry; it reads no content.
		if follow {
			if _, _, err := s.accessible(tx, a, id, now); err != nil {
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
func (s *service) MarkReading(ctx context.Context, a domain.Actor, roadmapID, nodeID string, now func() time.Time) error {
	if !a.SignedIn() {
		return domain.ErrForbidden
	}
	return s.store.Transact(ctx, func(tx outbound.LearningTx) error {
		r, access, err := s.accessible(tx, a, roadmapID, now)
		if err != nil {
			return err
		}
		if access != contenttrack.Full {
			return domain.ErrForbidden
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
				return domain.ErrLocked
			}
			next := p.Clone()
			next.ReadingDone[nodeID] = true
			if err := tx.PutProgress(a.UserID, roadmapID, next); err != nil {
				return err
			}
			if credit, ok := tx.(outbound.CreditTx); ok {
				return recordDelta(credit, a.UserID, r, p, solved, next, solved)
			}
			return nil
		}
		return domain.ErrNotFound
	})
}
func (s *service) Continue(ctx context.Context, a domain.Actor, now func() time.Time) ([]dto.RoadmapView, error) {
	if !a.SignedIn() {
		return nil, domain.ErrForbidden
	}
	result := []dto.RoadmapView{}
	err := s.store.Transact(ctx, func(tx outbound.LearningTx) error {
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
			v, err := s.read(tx, a, id, now)
			if errors.Is(err, domain.ErrNotFound) {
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

// practiceProjection is ONLY for trusted owner facts (future committed-result
// consumer/backfill). It is not a learner use case and must never be exposed as
// a client complete toggle. Solved facts are monotonic in this initial slice.
type practiceProjection struct{ store outbound.LearningRepository }

func NewPracticeProjection(store outbound.LearningRepository) inbound.PracticeUseCase {
	return &practiceProjection{store: store}
}
func (p *practiceProjection) ApplySolved(ctx context.Context, userID string, item domain.Item) error {
	if strings.TrimSpace(userID) == "" || !item.Valid() {
		return domain.ErrInvalid
	}
	return p.store.Transact(ctx, func(tx outbound.LearningTx) error {
		// After cutover only Consume can bind a solve to its receipt and completion events.
		if _, ok := tx.(outbound.CreditTx); ok {
			return domain.ErrForbidden
		}
		return ApplySolvedInTx(tx, userID, item)
	})
}

// ApplySolvedInTx applies an already-qualified trusted owner fact using the
// caller's owning transaction. It opens no transaction and must not escape the
// outbound.LearningRepository.Transact callback. The caller owns eligibility, receipts and completion
// publication; this helper establishes none of those contracts.
func ApplySolvedInTx(tx outbound.LearningTx, userID string, item domain.Item) error {
	if tx == nil || strings.TrimSpace(userID) == "" || !item.Valid() {
		return domain.ErrInvalid
	}
	return tx.MarkSolved(userID, item)
}
