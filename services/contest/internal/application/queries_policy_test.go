package application

import (
	"testing"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

func TestContestViewOwnsVisibilityAndRegistrationWindow(t *testing.T) {
	start := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	end := start.Add(domain.ContestDuration)
	for _, test := range []struct {
		name                  string
		now                   time.Time
		confirmed, finalized  bool
		visible, registration bool
	}{
		{"unconfirmed", start, false, false, false, false},
		{"before start", start.Add(-time.Nanosecond), true, false, false, true},
		{"at start", start, true, false, true, true},
		{"before end", end.Add(-time.Nanosecond), true, false, true, true},
		{"at end", end, true, false, true, false},
		{"after end", end.Add(time.Hour), true, false, true, false},
		{"finalized", start, true, true, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := ContestView{Confirmed: test.confirmed, Now: test.now, Schedule: domain.Schedule{StartsAt: start, EndsAt: end, ProblemIDs: []int64{1, 2, 3, 4}}, Results: domain.ResultState{Finalized: test.finalized}}
			ids := v.VisibleProblemIDs(false)
			if (len(ids) == 4) != test.visible || v.RegistrationOpen() != test.registration {
				t.Fatalf("policy visible%v/open%v", ids, v.RegistrationOpen())
			}
			admin := v.VisibleProblemIDs(true)
			if len(admin) != 4 {
				t.Fatal("admin selection lost")
			}
			admin[0] = 99
			if v.Schedule.ProblemIDs[0] != 1 {
				t.Fatal("response alias changed owning selection")
			}
		})
	}
}
