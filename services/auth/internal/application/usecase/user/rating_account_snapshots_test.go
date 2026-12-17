package user

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/domain/accountstate"
)

type accountSnapshotFunc func(context.Context, accountstate.RatingAccountRequest) (accountstate.AccountEvidence, error)

func (f accountSnapshotFunc) ResolveRatingAccountSnapshot(ctx context.Context, r accountstate.RatingAccountRequest) (accountstate.AccountEvidence, error) {
	return f(ctx, r)
}

func TestRatingAccountSnapshotsBoundedAndSanitized(t *testing.T) {
	r := accountstate.RatingAccountRequest{ContestID: uuid.NewString(), RatingInputID: uuid.NewString(), SnapshotID: uuid.NewString(), Cutoff: time.Now().UTC(), Participants: []string{uuid.NewString()}}
	e, _ := accountstate.ResolveAccountEvidence(uuid.NewString(), r, r.Cutoff.Add(-time.Hour), nil)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	parent, _ := ctx.Deadline()
	calls := 0
	uc := NewRatingAccountSnapshots(accountSnapshotFunc(func(ctx context.Context, got accountstate.RatingAccountRequest) (accountstate.AccountEvidence, error) {
		calls++
		deadline, ok := ctx.Deadline()
		if !ok || deadline.After(parent) || !accountstate.SameRatingAccountRequest(got, r) {
			t.Fatal("unbounded or wrong request")
		}
		return e, nil
	}))
	got, err := uc.Snapshot(ctx, r)
	if err != nil || !reflect.DeepEqual(got, e) {
		t.Fatal("bound evidence not preserved")
	}
	for _, sourceErr := range []error{errors.New("private email database marker"), accountstate.ErrBindingConflict, accountstate.ErrInvalidBinding} {
		uc.store = accountSnapshotFunc(func(context.Context, accountstate.RatingAccountRequest) (accountstate.AccountEvidence, error) {
			return e, sourceErr
		})
		_, err := uc.Snapshot(t.Context(), r)
		want := sourceErr
		if sourceErr != accountstate.ErrBindingConflict && sourceErr != accountstate.ErrInvalidBinding {
			want = accountstate.ErrUnavailable
		}
		if err != want {
			t.Fatal("raw source diagnostic escaped or binding conflict lost")
		}
	}
	uc.store = accountSnapshotFunc(func(context.Context, accountstate.RatingAccountRequest) (accountstate.AccountEvidence, error) {
		calls++
		return e, nil
	})
	invalid := r
	invalid.Participants = []string{"browser-input"}
	if _, err := uc.Snapshot(t.Context(), invalid); err != accountstate.ErrInvalidBinding || calls != 1 {
		t.Fatal("invalid set reached source")
	}
	dead, stop := context.WithCancel(t.Context())
	stop()
	if _, err := uc.Snapshot(dead, r); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal("canceled request reached source")
	}
}
