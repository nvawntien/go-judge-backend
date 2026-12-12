package email

import (
	"context"
	"testing"
	"time"

	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type claimedTestStore struct{ *memoryStore }

func (s claimedTestStore) ReadClaimedAttempt(ctx context.Context, b entity.ReminderBinding) (entity.AttemptState, error) {
	return s.RecoverPrimary(ctx, b.Fence)
}

type attemptAuthorityFixture struct{ reports int }

func (*attemptAuthorityFixture) Authorize(context.Context, entity.ReminderBinding, entity.AttemptState) (entity.AttemptState, error) {
	return entity.AttemptState{}, domain.ErrConflict
}
func (a *attemptAuthorityFixture) Report(_ context.Context, b entity.ReminderBinding, state entity.AttemptState, local entity.OutcomeEvidence) (entity.AttemptState, error) {
	if state.Outcome == nil || *state.Outcome != local || !EqualBinding(local.Binding, b) {
		return entity.AttemptState{}, domain.ErrConflict
	}
	a.reports++
	echo := local
	echo.OutcomeRevision = 1
	state.Outcome = &echo
	return state, nil
}

func TestProcessAttemptReportsDurableAcceptanceWithoutResending(t *testing.T) {
	c, store, sends := controller(time.Now(), entity.RelayAccepted, true, nil)
	c.Store = claimedTestStore{store}
	authority := &attemptAuthorityFixture{}
	for range 2 {
		state, err := c.ProcessAttempt(t.Context(), authority, store.decision.Binding)
		if err != nil || state.Outcome == nil || state.Outcome.OutcomeRevision != 1 {
			t.Fatalf("missing authoritative report: %v", err)
		}
	}
	if sends.Load() != 1 || authority.reports != 2 {
		t.Fatal("replay did not preserve single send and durable reporting")
	}
}

func TestProcessAttemptNeverReportsOrResendsAnUnresolvedIntent(t *testing.T) {
	c, store, sends := controller(time.Now(), entity.RelayAccepted, true, nil)
	c.Store = claimedTestStore{store}
	store.launched = true
	authority := &attemptAuthorityFixture{}
	if _, err := c.ProcessAttempt(t.Context(), authority, store.decision.Binding); err != domain.ErrConflict {
		t.Fatalf("expected the existing launch gate to reject replay: %v", err)
	}
	if sends.Load() != 0 || authority.reports != 0 {
		t.Fatal("unresolved intent escaped launch gate")
	}
}
