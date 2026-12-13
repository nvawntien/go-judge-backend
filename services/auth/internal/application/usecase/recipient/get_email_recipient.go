// Package recipient implements the dormant Auth-owned email recipient capability.
// No public/private listener or generated adapter is registered by this package.
package recipient

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/application/port/outbound"
	d "go-judge-system/services/auth/internal/domain/emailrecipient"
)

// Admission bounds this source capability only, not proven reserved Auth capacity.
// Future private listener/pool/security composition needs its separate acceptance.
const maxConcurrentLookups = 2

type GetEmailRecipient struct {
	reader outbound.EmailRecipientReader
	slots  chan struct{}
}

func NewGetEmailRecipient(reader outbound.EmailRecipientReader) (*GetEmailRecipient, error) {
	if reader == nil {
		return nil, d.ErrUnavailable
	}
	return &GetEmailRecipient{reader: reader, slots: make(chan struct{}, maxConcurrentLookups)}, nil
}
func (u *GetEmailRecipient) Execute(ctx context.Context, userID string) (d.Result, error) {
	if err := ctx.Err(); err != nil {
		return d.Result{}, err
	}
	id, err := uuid.Parse(userID)
	if err != nil || id == uuid.Nil || id.String() != userID {
		return d.Result{}, d.ErrInvalid
	}
	if u == nil || u.reader == nil {
		return d.Result{}, d.ErrUnavailable
	}
	select {
	case u.slots <- struct{}{}:
		defer func() { <-u.slots }()
	default:
		return d.Result{}, d.ErrCapacity
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return d.Result{}, err
	}
	account, err := u.reader.LookupEmailRecipient(ctx, id)
	if ctx.Err() != nil {
		return d.Result{}, ctx.Err()
	}
	if err != nil {
		return d.Result{}, d.ErrUnavailable
	} // No retained private cause.
	return d.ResolveAccount(account)
}
