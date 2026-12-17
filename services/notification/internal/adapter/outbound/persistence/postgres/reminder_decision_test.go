package postgres

import (
	"testing"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

func TestInAppDecisionProjectionCAS(t *testing.T) {
	_, grant := reminderRecoveryFixture(t)
	class, rev := string(entity.DecisionDeferred), int64(1)
	old := decisionProjection{class: &class, revision: &rev}
	check := func(d entity.ReminderDecision, want bool, cause error) {
		t.Helper()
		if changed, err := old.advance(d); changed != want || err != cause {
			t.Fatalf("advance=%v err=%v", changed, err)
		}
	}
	check(grant, true, nil)
	check(entity.ReminderDecision{Decision: entity.DecisionUnknown}, false, domain.ErrUnavailable)
	rev = grant.Revision
	check(grant, false, domain.ErrConflict)
	class = string(entity.DecisionGranted)
	old.grant = &grant.Grant.ID
	old.at = &grant.Grant.AuthorizedAt
	old.until = &grant.Grant.NotAfter
	check(grant, false, nil)
	changed := *grant.Grant
	changed.ID = uuid.New()
	other := grant
	other.Grant = &changed
	check(other, false, domain.ErrConflict)
	check(entity.ReminderDecision{Decision: entity.DecisionClosed, Revision: rev + 1}, false, domain.ErrConflict)
	check(entity.ReminderDecision{Decision: entity.DecisionDeferred, Revision: rev - 1}, false, domain.ErrConflict)
}
