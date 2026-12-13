package inbox

import (
	"context"
	"errors"
	"math"

	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
)

// ListResult holds one coherent inbox page snapshot and derived page metadata.
type ListResult struct {
	Items       []entity.Item
	Page        int
	Limit       int
	Total       int64
	TotalPages  int64
	UnreadCount int64
	Version     int64
}

// List returns the authenticated actor's visible inbox page, totals, unread count, and version from one snapshot.
func (s *Service) List(ctx context.Context, actor auth.Actor, page, limit int) (ListResult, error) {
	if err := s.authorize(ctx, actor); err != nil {
		return ListResult{}, err
	}
	if err := validatePagination(page, limit); err != nil {
		return ListResult{}, err
	}

	snap, err := s.store.ListOwned(ctx, actor, page, limit)
	if err != nil {
		return ListResult{}, err
	}
	if snap.Total < 0 || snap.UnreadCount < 0 || snap.Version < 0 {
		return ListResult{}, errors.New("notification negative inbox snapshot metric")
	}

	items := snap.Items
	if items == nil {
		items = []entity.Item{}
	}
	for _, item := range items {
		if !actor.Visible(item.RecipientID, string(item.Kind)) {
			return ListResult{}, errors.New("notification snapshot visibility mismatch")
		}
	}

	return ListResult{
		Items:       items,
		Page:        page,
		Limit:       limit,
		Total:       snap.Total,
		TotalPages:  computeTotalPages(snap.Total, limit),
		UnreadCount: snap.UnreadCount,
		Version:     snap.Version,
	}, nil
}

func validatePagination(page, limit int) error {
	if page < 1 || limit < 1 || limit > MaxLimit {
		return ErrInvalidPagination
	}
	if int64(page-1) > math.MaxInt64/int64(limit) {
		return ErrInvalidPagination
	}
	return nil
}

func computeTotalPages(total int64, limit int) int64 {
	if total <= 0 {
		return 0
	}
	return (total-1)/int64(limit) + 1
}
