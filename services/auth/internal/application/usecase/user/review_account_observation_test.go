package user

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/domain/accountstate"
	"strings"
	"testing"
	"time"
)

type reviewStateFunc func(context.Context, uuid.UUID) (accountstate.Current, time.Time, error)

func (f reviewStateFunc) ObserveCurrentAccountState(c context.Context, id uuid.UUID) (accountstate.Current, time.Time, error) {
	return f(c, id)
}
func reviewRequest() accountstate.ReviewRequest {
	return accountstate.ReviewRequest{RequestID: uuid.NewString(), AuthorID: uuid.NewString(), ReviewID: uuid.NewString(), RevisionID: uuid.NewString(), Purpose: accountstate.ReviewAdmissionPurpose}
}
func TestReviewAccountObservationBindingAndCurrentState(t *testing.T) {
	req := reviewRequest()
	stamp := time.Date(2026, 12, 12, 5, 0, 0, 123456789, time.FixedZone("fixture", 3600))
	calls := 0
	state := accountstate.Current{Known: true, Active: true}
	u := NewReviewAccountObservation(reviewStateFunc(func(ctx context.Context, id uuid.UUID) (accountstate.Current, time.Time, error) {
		calls++
		if id.String() != req.AuthorID {
			t.Fatal("wrong owning account")
		}
		d, ok := ctx.Deadline()
		if !ok || time.Until(d) > 2*time.Second {
			t.Fatal("unbounded lookup")
		}
		return state, stamp, nil
	}))
	for _, want := range []bool{true, false, false, false} {
		got, err := u.ObserveAccount(t.Context(), req)
		if err != nil || got.Request != req || got.Eligible != want || !got.ObservedAt.Equal(stamp) || got.ObservedAt.Location() != time.UTC {
			t.Fatal("binding,eligibility or authoritative nanosecond timestamp changed")
		}
		switch calls {
		case 1:
			state.Suspended = true
		case 2:
			state = accountstate.Current{Known: true}
		default:
			state = accountstate.Current{}
		}
	}
	if calls != 4 {
		t.Fatal("cached observation")
	}
}
func TestReviewAccountObservationRejectsInvalidBindings(t *testing.T) {
	calls := 0
	u := NewReviewAccountObservation(reviewStateFunc(func(context.Context, uuid.UUID) (accountstate.Current, time.Time, error) {
		calls++
		return accountstate.Current{}, time.Now(), nil
	}))
	for _, field := range []string{"request", "author", "review", "revision", "purpose"} {
		for _, bad := range []string{"", uuid.Nil.String(), "not-a-uuid", strings.ToUpper("abcdefab-1234-4234-8234-123456789012")} {
			req := reviewRequest()
			switch field {
			case "request":
				req.RequestID = bad
			case "author":
				req.AuthorID = bad
			case "review":
				req.ReviewID = bad
			case "revision":
				req.RevisionID = bad
			case "purpose":
				req.Purpose = bad
			}
			got, err := u.ObserveAccount(t.Context(), req)
			if err != accountstate.ErrInvalidIdentity || got != (accountstate.ReviewObservation{}) {
				t.Fatal("invalid binding escaped")
			}
		}
	}
	if calls != 0 {
		t.Fatal("invalid binding reached persistence")
	}
}
func TestReviewAccountObservationFailureAndDeadline(t *testing.T) {
	req := reviewRequest()
	for _, name := range []string{"source", "zero_time", "nil_reader"} {
		t.Run(name, func(t *testing.T) {
			u := NewReviewAccountObservation(reviewStateFunc(func(context.Context, uuid.UUID) (accountstate.Current, time.Time, error) {
				if name == "source" {
					return accountstate.Current{Known: true, Active: true}, time.Now(), errors.New("private database detail")
				}
				return accountstate.Current{Known: true, Active: true}, time.Time{}, nil
			}))
			if name == "nil_reader" {
				u = NewReviewAccountObservation(nil)
			}
			got, err := u.ObserveAccount(t.Context(), req)
			if err != accountstate.ErrUnavailable || got != (accountstate.ReviewObservation{}) {
				t.Fatal("source failure became an observation")
			}
		})
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	parent, _ := ctx.Deadline()
	u := NewReviewAccountObservation(reviewStateFunc(func(ctx context.Context, _ uuid.UUID) (accountstate.Current, time.Time, error) {
		d, _ := ctx.Deadline()
		if d.After(parent) {
			t.Fatal("extended caller deadline")
		}
		cancel()
		return accountstate.Current{Known: true, Active: true}, time.Now(), nil
	}))
	got, err := u.ObserveAccount(ctx, req)
	if !errors.Is(err, context.Canceled) || got != (accountstate.ReviewObservation{}) {
		t.Fatal("ignored cancellation after source")
	}
	u = NewReviewAccountObservation(reviewStateFunc(func(context.Context, uuid.UUID) (accountstate.Current, time.Time, error) {
		t.Fatal("called source after cancellation")
		return accountstate.Current{}, time.Now(), nil
	}))
	if _, err := u.ObserveAccount(ctx, req); !errors.Is(err, context.Canceled) {
		t.Fatal("lost cancellation")
	}
	expired, stop := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer stop()
	if _, err := u.ObserveAccount(expired, req); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("lost expired deadline")
	}
}
