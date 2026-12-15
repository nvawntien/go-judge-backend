package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestActivityAwards(t *testing.T) {
	id := uuid.New()
	for _, c := range []struct {
		owner  string
		kind   PracticeKind
		item   string
		points []int
	}{
		{"submission", Problem, "5", []int{10, 20, 40}}, {"problem", Quiz, id.String(), []int{2, 5, 10}},
	} {
		a := Activity{Owner: c.owner, Kind: c.kind, EventID: uuid.New(), UserID: id, ItemID: c.item, At: time.Now(), Digest: [32]byte{1}}
		for i, d := range []string{"easy", "medium", "hard"} {
			a.Difficulty = d
			if p, err := a.Points(); err != nil || p != c.points[i] {
				t.Fatal(c.kind, d, p, err)
			}
		}
		for _, d := range []string{"", "HARD", " easy"} {
			a.Difficulty = d
			if _, err := a.Points(); err == nil {
				t.Fatal("invalid difficulty accepted")
			}
		}
		a.Difficulty = "easy"
		a.Owner = "contest"
		if _, err := a.Points(); err == nil {
			t.Fatal("wrong owner accepted")
		}
	}
}
func TestStreakUTC(t *testing.T) {
	today := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	day := func(d int) time.Time { return today.AddDate(0, 0, d) }
	for _, tc := range []struct {
		xp   int64
		days []time.Time
		want Achievements
	}{
		{0, nil, Achievements{0, 1, 0, 0}},
		{99, []time.Time{day(-3), day(-2)}, Achievements{99, 1, 0, 2}},
		{100, []time.Time{day(-2), day(-1)}, Achievements{100, 2, 2, 2}},
		{250, []time.Time{day(-5), day(-4), day(-3), day(-1), today}, Achievements{250, 3, 2, 3}},
	} {
		got, err := Summarize(tc.xp, tc.days, today.In(time.FixedZone("west", -7*3600)))
		if err != nil || got != tc.want {
			t.Fatal(got, err)
		}
	}
	for _, days := range [][]time.Time{{today, today}, {day(1)}, {today, day(-1)}} {
		if _, err := Summarize(0, days, today); err == nil {
			t.Fatal("invalid days accepted")
		}
	}
}
