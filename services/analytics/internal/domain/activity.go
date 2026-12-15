package domain

import (
	"errors"
	"time"
)

var ErrConflict = errors.New("conflicting activity evidence")
var ErrMonth = errors.New("invalid UTC month")
var ErrAccess = errors.New("admin required")

type Activity struct {
	Source, EventID, Account, Kind, Key, Track string
	At                                         time.Time
}
type Interval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end_exclusive"`
}

func Month(raw string, now time.Time) (Interval, error) {
	start, err := time.Parse("2006-01", raw)
	if err != nil || start.Year() < 1 || start.After(now) {
		return Interval{}, ErrMonth
	}
	end := start.AddDate(0, 1, 0)
	if now.Before(end) {
		end = now.UTC()
	}
	return Interval{start, end}, nil
}

type Period struct {
	From        string `json:"from"`
	Active      int64  `json:"active"`
	DSA         int64  `json:"dsa"`
	Beyond      int64  `json:"beyond"`
	Registrants int64  `json:"registrants"`
}
type Cohorts struct {
	AsOf         time.Time `json:"as_of"`
	Converted    int64     `json:"converted"`
	D7Eligible   int64     `json:"d7_eligible"`
	Returned     int64     `json:"returned"`
	WeekEligible int64     `json:"week_eligible"`
	Progressed   int64     `json:"progressed"`
}
type Report struct {
	Cohorts  Cohorts  `json:"cohorts"`
	Interval Interval `json:"interval"`
	Coverage string   `json:"coverage"`
	Monthly  int64    `json:"monthly_active"`
	Days     []Period `json:"days"`
	Weeks    []Period `json:"weeks"`
}

// ReceiptDay attributes a terminal verdict to its original submission.
// Contest submissions contribute to active users but never to practice volume.
func (a *Activity) ReceiptDay(submitted time.Time, competition bool) {
	a.At = submitted.UTC()
	a.Kind = "practice"
	if competition {
		a.Kind = "competition"
	}
}
