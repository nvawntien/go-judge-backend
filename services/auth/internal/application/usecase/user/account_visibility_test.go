package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/domain/accountstate"
)

type currentStateFunc func(context.Context, uuid.UUID) (accountstate.Current, error)

func (f currentStateFunc) ReadCurrentAccountState(ctx context.Context, id uuid.UUID) (accountstate.Current, error) {
	return f(ctx, id)
}

func TestAccountVisibilityCurrentAndUncached(t *testing.T) {
	id := uuid.New()
	state := accountstate.Current{Known: true, Active: true}
	calls := 0
	v := NewAccountVisibility(currentStateFunc(func(ctx context.Context, got uuid.UUID) (accountstate.Current, error) {
		calls++
		if got != id {
			t.Fatal("identity correlation lost")
		}
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second {
			t.Fatal("unbounded lookup")
		}
		return state, nil
	}))
	for _, want := range []bool{true, false, false, false} {
		got, err := v.Visible(t.Context(), id.String())
		if err != nil || got != want {
			t.Fatalf("visibility=%t want=%t err=%v", got, want, err)
		}
		if calls == 1 {
			state.Suspended = true
		} else if calls == 2 {
			state = accountstate.Current{Known: true}
		} else {
			state = accountstate.Current{}
		}
	}
	if calls != 4 {
		t.Fatal("cached eligibility")
	}
}

func TestAccountVisibilityFailures(t *testing.T) {
	id := uuid.New().String()
	calls := 0
	v := NewAccountVisibility(currentStateFunc(func(ctx context.Context, _ uuid.UUID) (accountstate.Current, error) {
		calls++
		return accountstate.Current{Known: true, Active: true}, errors.New("private email/database diagnostics")
	}))
	if got, err := v.Visible(t.Context(), id); got || err != accountstate.ErrUnavailable {
		t.Fatal("source failure became visible or leaked diagnostics")
	}
	if got, err := v.Visible(t.Context(), "browser-username"); got || err != accountstate.ErrInvalidIdentity || calls != 1 {
		t.Fatal("invalid identity reached reader")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := v.Visible(ctx, id); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal("cancellation reached reader")
	}
	ctx, cancel = context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	parent, _ := ctx.Deadline()
	v.reader = currentStateFunc(func(ctx context.Context, _ uuid.UUID) (accountstate.Current, error) {
		deadline, _ := ctx.Deadline()
		if deadline.After(parent) {
			t.Fatal("earlier deadline extended")
		}
		return accountstate.Current{}, nil
	})
	if _, err := v.Visible(ctx, id); err != nil {
		t.Fatal(err)
	}
}
