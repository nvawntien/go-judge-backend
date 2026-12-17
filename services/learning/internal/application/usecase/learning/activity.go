package learning

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/inbound"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

type practiceActivity struct {
	ledger  outbound.ActivityLedger
	catalog outbound.ActivityCatalog
}

func NewPracticeActivity(ledger outbound.ActivityLedger, catalog outbound.ActivityCatalog) inbound.PracticeActivity {
	return &practiceActivity{ledger, catalog}
}

func (u *practiceActivity) RecordSuccess(ctx context.Context, e dto.Evidence, track contenttrack.Track, at time.Time) error {
	if !e.Qualified || !track.Valid() || !e.Item.Valid() || at.IsZero() || e.Digest == [32]byte{} {
		return domain.ErrActivity
	}
	return u.award(ctx, e, track, at)
}

func (u *practiceActivity) RecordContest(ctx context.Context, e dto.Evidence, contestID string, admitted, completed time.Time, accepted bool) error {
	if e.Qualified || e.Source != "astracode/submission-service" || e.Item.Kind != domain.Problem || !e.Item.Valid() || completed.Before(admitted) {
		return domain.ErrActivity
	}
	user, err := uuid.Parse(e.UserID)
	if err != nil {
		return domain.ErrActivity
	}
	event, err := uuid.Parse(e.EventID)
	if err != nil {
		return domain.ErrActivity
	}
	participation := domain.Activity{Owner: "contest", EventID: event, UserID: user, Digest: e.Digest, Kind: domain.Participation, ItemID: contestID, At: admitted}
	if _, err := participation.Points(); err != nil {
		return err
	}
	if accepted {
		return u.award(ctx, e, contenttrack.DSA, completed, participation)
	}
	return u.ledger.RecordActivity(ctx, participation)
}

func (u *practiceActivity) award(ctx context.Context, e dto.Evidence, track contenttrack.Track, at time.Time, participation ...domain.Activity) error {
	var owner string
	switch {
	case e.Source == "astracode/submission-service" && e.Item.Kind == domain.Problem:
		owner = "submission"
	case e.Source == "astracode/problem-service" && e.Item.Kind == domain.Quiz:
		owner = "problem"
	default:
		return domain.ErrActivity
	}
	event, err := uuid.Parse(e.EventID)
	if err != nil || event == uuid.Nil {
		return domain.ErrActivity
	}
	learner, err := uuid.Parse(e.UserID)
	if err != nil || learner == uuid.Nil {
		return domain.ErrActivity
	}
	a := domain.Activity{Owner: owner, EventID: event, UserID: learner, Digest: e.Digest, Kind: e.Item.Kind, ItemID: e.Item.ID, At: at}
	found, err := u.ledger.RecordedActivity(ctx, a)
	if err != nil {
		return err
	}
	if len(participation) == 1 {
		paired, err := u.ledger.RecordedActivity(ctx, participation[0])
		if err != nil {
			return err
		}
		if found && !paired {
			return domain.ErrConflict
		}
	}
	if found {
		return nil
	}
	var contestID string
	if len(participation) == 1 {
		contestID = participation[0].ItemID
	}
	a.Difficulty, err = u.catalog.Difficulty(ctx, e.Item, track, contestID)
	if err != nil {
		return err
	}
	return u.ledger.RecordActivity(ctx, a, participation...)
}

type achievementReader struct {
	ledger outbound.ActivityLedger
	now    func() time.Time
}

func NewAchievementReader(ledger outbound.ActivityLedger, now func() time.Time) inbound.AchievementReader {
	return &achievementReader{ledger, now}
}
func (r *achievementReader) ReadAchievements(ctx context.Context, actor domain.Actor) (domain.Achievements, error) {
	id, err := uuid.Parse(actor.UserID)
	if err != nil || id == uuid.Nil || !actor.SignedIn() {
		return domain.Achievements{}, domain.ErrForbidden
	}
	return r.ledger.Achievements(ctx, id, r.now())
}
