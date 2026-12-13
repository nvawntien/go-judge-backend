// Package inbox implements Notification-owned inbox application use cases.
package inbox

import (
	"context"
	"errors"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
)

const (
	// DefaultPage is the 1-based page used when page is omitted by callers.
	DefaultPage = 1
	// DefaultLimit is the page size used when limit is omitted by callers.
	DefaultLimit = 20
	// MaxLimit is the upper bound on items returned per inbox page.
	MaxLimit = 100
)

var (
	// ErrInvalidPagination indicates out-of-range or overflowing page/limit arguments.
	ErrInvalidPagination = errors.New("notification invalid inbox pagination")
	// ErrInvalidNotificationID indicates an empty or zero-value notification identifier.
	ErrInvalidNotificationID = errors.New("notification invalid notification id")
	// ErrInvalidMarkRead indicates a mark-read request that does not assert is_read=true.
	ErrInvalidMarkRead = errors.New("notification invalid mark read request")
)

// Service coordinates authenticated inbox read/list/mark-read operations over InboxStore.
type Service struct {
	store       outbound.InboxStore
	revocations outbound.Revocations
	clock       outbound.Clock
}

// NewService constructs an inbox use case service from Notification-owned ports.
func NewService(store outbound.InboxStore, revocations outbound.Revocations, clock outbound.Clock) *Service {
	return &Service{
		store:       store,
		revocations: revocations,
		clock:       clock,
	}
}

func (s *Service) authorize(ctx context.Context, actor auth.Actor) error {
	if s == nil || s.store == nil || s.clock == nil || ctx == nil {
		return domain.ErrUnavailable
	}
	return actor.Check(ctx, s.clock.Now(), s.revocations)
}
