package learning

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/domain"
	"testing"
	"time"
)

type breakdownStub struct {
	actor uuid.UUID
	calls int
	paid  bool
	err   error
}

func (s *breakdownStub) ReadSnapshot(_ context.Context, id uuid.UUID, _ time.Time) (domain.ProfileActivity, []int64, error) {
	s.actor = id
	return domain.ProfileActivity{Hard: 2}, []int64{1, 9}, nil
}
func (s *breakdownStub) SolvedTags(_ context.Context, ids []int64, paid bool) ([]domain.SolvedTag, error) {
	s.calls++
	s.paid = paid
	if len(ids) != 2 {
		return nil, errors.New("wrong cohort")
	}
	return []domain.SolvedTag{{Name: "Sampling", Slug: "sampling", Solved: 2}}, s.err
}
func TestProfileBreakdownAuthorization(t *testing.T) {
	ctx := context.Background()
	stub := &breakdownStub{}
	now := time.Now()
	actor := domain.Actor{UserID: uuid.NewString(), Role: rbac.RoleUser}
	r := NewProfileReader(stub, stub, func() time.Time { return now })
	if _, err := r.Profile(ctx, domain.Actor{}); err != domain.ErrForbidden || stub.calls != 0 {
		t.Fatal(err)
	}
	if out, err := r.Profile(ctx, actor); err != nil || len(out.Tags) != 1 || stub.paid || stub.calls != 1 || stub.actor.String() != actor.UserID {
		t.Fatal(out, err)
	}
	actor.PremiumUntil = now.Add(time.Hour)
	if _, err := r.Profile(ctx, actor); err != nil || !stub.paid {
		t.Fatal(err)
	}
	r = NewProfileReader(stub, stub, func() time.Time { before := now; now = actor.PremiumUntil; return before })
	if out, err := r.Profile(ctx, actor); err != domain.ErrForbidden || len(out.Tags) > 0 {
		t.Fatal(out, err)
	}
	stub.err = errors.New("offline")
	if out, err := r.Profile(ctx, actor); err != stub.err || out.Hard != 0 || len(out.Tags) > 0 {
		t.Fatal(out, err)
	}
}
