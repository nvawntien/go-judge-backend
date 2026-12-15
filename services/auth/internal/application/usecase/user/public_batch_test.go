package user

import (
	"context"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/entity"
	"testing"
)

type publicBatchFixture struct {
	outbound.UserRepository
	calls int
}

func (f *publicBatchFixture) SearchPublicUsers(_ context.Context, q outbound.SearchPublicUsersFilter) (outbound.SearchPublicUsersResult, error) {
	f.calls++
	if len(q.ExactUsernames) != 3 || q.Limit != 3 {
		panic("unbounded lookup")
	}
	return outbound.SearchPublicUsersResult{Items: []*entity.User{
		{ID: "1", Username: "one", IsActive: true}, {ID: "2", Username: "two", IsActive: true, IsSuspended: true},
		{ID: "3", Username: "three"}, {ID: "4", Username: "other", IsActive: true},
	}}, nil
}
func TestPublicBatchBoundsAndPrivacy(t *testing.T) {
	f := &publicBatchFixture{}
	u := NewResolvePublicUserUseCase(f)
	for _, q := range []dto.ResolvePublicUserRequest{{Username: "a", Usernames: []string{"b"}}, {Usernames: []string{"a", "a"}}, {Usernames: make([]string, 21)}, {Usernames: []string{" a"}}} {
		if _, err := u.Execute(context.Background(), q); err == nil {
			t.Fatal("invalid lookup accepted")
		}
	}
	out, err := u.Execute(context.Background(), dto.ResolvePublicUserRequest{Usernames: []string{"one", "two", "three"}})
	if err != nil || f.calls != 1 || len(out.Visible) != 1 || out.Visible[0].UserID != "1" {
		t.Fatal(out, err, f.calls)
	}
}
