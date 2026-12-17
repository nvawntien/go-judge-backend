package user

import (
	"context"
	"github.com/google/uuid"
	"testing"
	"time"
)

type audienceStub struct{ ids []string }

func (s audienceStub) ActiveFollowers(_ context.Context, _ string, _ time.Time, limit int) ([]string, error) {
	if limit != 1001 {
		panic("missing overflow detection")
	}
	return s.ids, nil
}
func TestAudienceValidatesWholeSnapshot(t *testing.T) {
	now := time.Now()
	author, peer := uuid.NewString(), uuid.NewString()
	for _, ids := range [][]string{{author}, {peer, peer}, {peer, "bad"}, make([]string, 1001)} {
		if got, err := (Audience{Reader: audienceStub{ids}}).Resolve(context.Background(), author, now); err == nil || len(got) != 0 {
			t.Fatal("invalid audience")
		}
	}
	d := Audience{Reader: audienceStub{[]string{peer}}}
	if got, err := d.Resolve(context.Background(), author, now); err != nil || len(got) != 1 || got[0] != peer {
		t.Fatal("eligible audience")
	}
	if _, err := d.Resolve(context.Background(), author, now.Add(time.Hour)); err == nil {
		t.Fatal("future publication")
	}
}
