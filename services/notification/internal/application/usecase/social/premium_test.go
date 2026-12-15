package social

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain/entity"
	"testing"
	"time"
)

type termCheck struct {
	allowed bool
	err     error
	calls   int
}

func (t *termCheck) CheckPremium(context.Context, uuid.UUID, uuid.UUID, string, time.Time) (bool, error) {
	t.calls++
	return t.allowed, t.err
}
func TestPremiumNoticeWindow(t *testing.T) {
	user := uuid.NewString()
	end := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	term := uuid.NewString()
	f := entity.Fact{ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte(PremiumType+"/"+term+"/expiring")), Subject: user, Source: Source, Type: PremiumType, OccurredAt: end.Add(-72 * time.Hour)}
	d := map[string]any{"term_id": term, "notice": "expiring", "user_id": user, "premium_until": end.Format(time.RFC3339)}
	a := &termCheck{allowed: true}
	ctx := t.Context()
	plan, ok, err := PlanPremium(ctx, a, f, d)
	if err != nil || !ok || len(plan) != 1 || plan[0].Kind != entity.PremiumExpiring || plan[0].RecipientID.String() != user {
		t.Fatal("missing notice")
	}
	retry, _, _ := PlanPremium(ctx, a, f, d)
	if len(retry) != 1 || retry[0].TargetID != plan[0].TargetID {
		t.Fatal("unstable delivery")
	}
	a.allowed = false
	if stale, valid, e := PlanPremium(ctx, a, f, d); !valid || e != nil || len(stale) > 0 {
		t.Fatal("superseded")
	}
	a.err = errors.New("unavailable")
	if _, _, e := PlanPremium(ctx, a, f, d); e == nil {
		t.Fatal("authority outage acknowledged")
	}
	f.OccurredAt = end
	if _, valid, _ := PlanPremium(ctx, a, f, d); valid || a.calls != 4 {
		t.Fatal("late reminder")
	}
	f.OccurredAt = end.Add(-time.Minute)
	d["user_id"] = uuid.NewString()
	if _, valid, _ := PlanPremium(ctx, a, f, d); valid || a.calls != 4 {
		t.Fatal("wrong recipient")
	}
}
