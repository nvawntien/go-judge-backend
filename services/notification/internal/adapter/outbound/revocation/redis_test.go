package revocation

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"testing"
)

type cutoffStore struct {
	owner string
	value int64
	err   error
}

func (s *cutoffStore) GetLogoutAllIAT(_ context.Context, owner string) (int64, error) {
	s.owner = owner
	return s.value, s.err
}
func (*cutoffStore) SetLogoutAllIAT(context.Context, string, int64) error {
	panic("read adapter must never mutate Auth cutoff")
}
func TestRedisCutoffUsesExistingAuthStoreAndFailsClosed(t *testing.T) {
	owner := uuid.New()
	for _, tc := range []struct {
		value int64
		err   error
		fail  bool
	}{{0, nil, false}, {123, nil, false}, {-1, nil, true}, {0, errors.New("unavailable"), true}} {
		store := &cutoffStore{value: tc.value, err: tc.err}
		got, err := (Redis{Store: store}).Cutoff(context.Background(), owner)
		if (err != nil) != tc.fail || (!tc.fail && got != tc.value) || store.owner != owner.String() {
			t.Fatal("cutoff semantics or owner binding changed")
		}
	}
	if _, err := (Redis{}).Cutoff(context.Background(), owner); err == nil {
		t.Fatal("missing revocation dependency accepted")
	}
}
