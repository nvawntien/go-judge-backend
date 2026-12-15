package social

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain/entity"
	"time"
)

const EntitlementType = "astracode.auth.entitlement-changed.v1"
const PremiumType = "astracode.auth.premium-notice.v1"

// PlanPremium returns no effect for a superseded term. An authority failure
// remains retryable and must not advance the consumer offset.
func PlanPremium(ctx context.Context, a outbound.PremiumAuthority, f entity.Fact, data map[string]any) ([]entity.Effect, bool, error) {
	raw, _ := data["user_id"].(string)
	user, err := uuid.Parse(raw)
	if err != nil || user == uuid.Nil || raw != user.String() || raw != f.Subject || f.Source != Source || f.ID == uuid.Nil || f.OccurredAt.IsZero() {
		return nil, false, nil
	}
	term := f.ID
	var kind entity.Kind
	change, _ := data["change"].(string)
	switch f.Type {
	case EntitlementType:
		switch change {
		case "granted", "extended":
			kind = entity.PremiumGranted
		case "revoked":
			return nil, true, nil
		default:
			return nil, false, nil
		}
	case PremiumType:
		s, _ := data["term_id"].(string)
		term, err = uuid.Parse(s)
		if err != nil || term == uuid.Nil || term.String() != s {
			return nil, false, nil
		}
		change, _ = data["notice"].(string)
		if f.ID != uuid.NewSHA1(uuid.NameSpaceOID, []byte(PremiumType+"/"+s+"/"+change)) {
			return nil, false, nil
		}
		switch change {
		case "expiring":
			kind = entity.PremiumExpiring
		case "expired":
			kind = entity.PremiumExpired
		default:
			return nil, false, nil
		}
	default:
		return nil, false, nil
	}
	rawEnd, _ := data["premium_until"].(string)
	end, err := time.Parse(time.RFC3339Nano, rawEnd)
	if err != nil || end.UnixMicro() <= 0 || end.Nanosecond()%1000 != 0 {
		return nil, false, nil
	}
	if (kind == entity.PremiumExpired) == f.OccurredAt.Before(end) || kind == entity.PremiumExpiring && f.OccurredAt.Before(end.Add(-72*time.Hour)) {
		return nil, false, nil
	}
	ok, err := a.CheckPremium(ctx, user, term, change, end)
	if err != nil || !ok {
		return nil, true, err
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(Source+"/"+term.String()+"/"+user.String()+"/"+string(kind)+"/"+string(entity.InApp)))
	return []entity.Effect{{PremiumMail: entity.PremiumMail{InboxID: id, RecipientID: user, TermID: term, Notice: change, ExpiresAt: end.UTC()}, RecipientID: user, TargetID: id, Channel: string(entity.InApp), Kind: kind, LogicalKey: "premium:" + id.String()}}, true, nil
}
