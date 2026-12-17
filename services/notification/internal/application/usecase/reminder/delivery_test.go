package reminder

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type deliveryStore struct {
	firstAttemptStub
	restartStore
}

type uncertainWriter struct{ calls int }

func (w *uncertainWriter) AdmitDecision(ctx context.Context, _ LogicalReminder, d entity.ReminderDecision, owner uuid.UUID, cutoff time.Time) (entity.OutcomeEvidence, error) {
	w.calls++
	deadline, ok := ctx.Deadline()
	if !ok || !deadline.Equal(cutoff) || cutoff.After(d.Grant.NotAfter) || owner != d.Binding.Fence.OwnerID {
		return entity.OutcomeEvidence{}, domain.ErrConflict
	}
	return entity.OutcomeEvidence{}, domain.ErrUnavailable
}

func TestSerializedAdmissionNeverReplacesAnUncertainOwner(t *testing.T) {
	fact := logicalFixture()
	id, err := InAppDeliveryID(fact)
	if err != nil {
		t.Fatal(err)
	}
	f := entity.Fence{DeliveryID: id, AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 1}
	store := &deliveryStore{firstAttemptStub: firstAttemptStub{f: f, created: true}}
	authorizations := 0
	r := NewAttemptRecovery(authorityDouble{
		authorize: func(_ context.Context, b entity.ReminderBinding) (entity.AttemptState, error) {
			authorizations++
			return granted(b, 1), nil
		},
		resolve: func(_ context.Context, b entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
			if seal || b.Fence != f {
				t.Fatal("changed attempt")
			}
			return granted(b, 1), nil
		},
	})
	writer := &uncertainWriter{}
	if err = r.DeliverInApp(t.Context(), store, writer, fact, f.OwnerID); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatal(err)
	}
	store.created = false
	if err = r.DeliverInApp(t.Context(), store, writer, fact, uuid.New()); !errors.Is(err, domain.ErrStaleFence) {
		t.Fatal(err)
	}
	if err = r.DeliverInApp(t.Context(), store, writer, fact, f.OwnerID); !errors.Is(err, domain.ErrStaleFence) {
		t.Fatal(err)
	}
	if authorizations != 1 || writer.calls != 1 {
		t.Fatal("replayed uncertain admission")
	}
}
