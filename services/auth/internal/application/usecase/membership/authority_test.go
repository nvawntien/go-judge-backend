package membership

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"testing"
	"time"
)

type current struct {
	now time.Time
	ok  bool
	err error
}

func (c current) CurrentTerm(context.Context, string, string, time.Time) (time.Time, bool, error) {
	return c.now, c.ok, c.err
}
func TestPremiumAuthority(t *testing.T) {
	user, term := uuid.NewString(), uuid.NewString()
	end := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		kind          string
		delta         time.Duration
		current, want bool
	}{
		{"granted", -time.Hour, true, true}, {"extended", -time.Hour, true, true}, {"expiring", -72 * time.Hour, true, true},
		{"expiring", -73 * time.Hour, true, false}, {"expiring", 0, true, false}, {"expired", 0, true, true}, {"granted", 0, true, false},
		{"expired", time.Minute, false, false}, {"expiring", -time.Hour, false, false}, {"revoked", -time.Minute, true, false},
	} {
		ok, e := (Authority{Reader: current{end.Add(tc.delta), tc.current, nil}}).Check(t.Context(), user, term, tc.kind, end)
		if e != nil || ok != tc.want {
			t.Fatalf("%+v %v", tc, e)
		}
	}
	a := Authority{Reader: current{err: errors.New("offline")}}
	if ok, e := a.Check(t.Context(), user, term, "expired", end); ok || e == nil {
		t.Fatal("unknown term accepted")
	}
}
