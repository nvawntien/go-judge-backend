package learning

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application/port/inbound"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
	"time"
)

type profileReader struct {
	ledger  outbound.ProfileSnapshot
	catalog outbound.ProfileTags
	now     func() time.Time
}

func NewProfileReader(ledger outbound.ProfileSnapshot, catalog outbound.ProfileTags, now func() time.Time) inbound.ProfileReader {
	return profileReader{ledger, catalog, now}
}
func (r profileReader) Profile(ctx context.Context, a domain.Actor) (domain.ProfileActivity, error) {
	var empty domain.ProfileActivity
	id, err := uuid.Parse(a.UserID)
	if err != nil || id == uuid.Nil || !a.SignedIn() {
		return empty, domain.ErrForbidden
	}
	now := r.now()
	summary, ids, err := r.ledger.ReadSnapshot(ctx, id, now)
	if err != nil {
		return empty, err
	}
	if len(ids) == 0 {
		return summary, nil
	}
	entitled := func(at time.Time) bool {
		return contenttrack.TrackAccess(contenttrack.BeyondLeetcode, a.Role, a.PremiumUntil, at) == contenttrack.Full
	}
	paid := entitled(now)
	summary.Tags, err = r.catalog.SolvedTags(ctx, ids, paid)
	if err != nil {
		return empty, err
	}
	if paid && !entitled(r.now()) {
		return empty, domain.ErrForbidden
	}
	return summary, nil
}
