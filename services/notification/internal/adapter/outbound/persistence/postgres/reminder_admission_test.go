package postgres

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

func TestFirstInAppUncertainCommitReturnsNoFence(t *testing.T) {
	fact, decision := reminderRecoveryFixture(t)
	for _, state := range []string{"pending", "claimed", "recovering", "effect_committed"} {
		t.Run(state, func(t *testing.T) {
			queries := 0
			tx := &revisionTxStub{commitErr: errors.New("private diagnostic")}
			tx.query = func(_ string, _ ...any) pgx.Row {
				queries++
				return revisionRow(func(out ...any) error {
					if queries == 1 {
						*out[0].(*string) = state
						return nil
					}
					*out[0].(*uuid.UUID) = uuid.New()
					*out[1].(*uuid.UUID) = uuid.New()
					return nil
				})
			}
			f, created, err := admitFirstLocked(t.Context(), tx, fact, decision.Binding.Fence.DeliveryID, uuid.New())
			if created || f != (entity.Fence{}) {
				t.Fatal("published unconfirmed fence")
			}
			if state == "effect_committed" {
				if err != domain.ErrStaleFence || tx.committed || queries != 1 {
					t.Fatal("terminal history re-entered")
				}
			} else if err != domain.ErrUnavailable || !tx.committed || queries != 2 {
				t.Fatalf("commit uncertainty: %v", err)
			}
		})
	}
}
