package user

import (
	"context"
	"time"

	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/accountstate"
)

// AccountVisibility supplies current profile/history visibility to an owning
// private adapter. It does not authenticate a browser or prove a past cutoff.
type AccountVisibility struct {
	reader outbound.CurrentAccountStateReader
}

func NewAccountVisibility(reader outbound.CurrentAccountStateReader) *AccountVisibility {
	return &AccountVisibility{reader: reader}
}

func (v *AccountVisibility) Visible(ctx context.Context, userID string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	id, err := accountstate.CanonicalID(userID)
	if err != nil {
		return false, err
	}
	if v == nil || v.reader == nil {
		return false, accountstate.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	state, err := v.reader.ReadCurrentAccountState(ctx, id)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		return false, accountstate.ErrUnavailable
	}
	return state.Visible(), nil
}
