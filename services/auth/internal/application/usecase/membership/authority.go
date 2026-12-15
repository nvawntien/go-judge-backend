package membership

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/entity"
	"time"
)

type Authority struct{ Reader outbound.TermAuthority }

func (a Authority) Check(ctx context.Context, user, term, kind string, end time.Time) (bool, error) {
	for _, s := range []string{user, term} {
		id, err := uuid.Parse(s)
		if err != nil || id == uuid.Nil || id.String() != s {
			return false, nil
		}
	}
	if end.UnixMicro() <= 0 {
		return false, nil
	}
	now, current, err := a.Reader.CurrentTerm(ctx, user, term, end)
	if err != nil || !current || now.IsZero() {
		return false, err
	}
	switch kind {
	case "granted", "extended":
		return now.Before(end), nil
	case entity.PremiumExpiring, entity.PremiumExpired:
		return entity.DuePremiumNotice(end, now, false, false) == kind, nil
	default:
		return false, nil
	}
}
