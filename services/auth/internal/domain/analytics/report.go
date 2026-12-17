package analytics

import (
	"errors"
	"time"
)

var (
	ErrInvalidMonth = errors.New("invalid or future UTC month")
	ErrUnavailable  = errors.New("Auth KPI source unavailable")
)

type Interval struct {
	Start        time.Time `json:"start"`
	EndExclusive time.Time `json:"end_exclusive"`
}

// MonthInterval uses calendar months, independently of the host timezone.
func MonthInterval(month string, now time.Time) (Interval, error) {
	start, err := time.Parse("2006-01", month)
	if err != nil || start.Year() < 1 || start.Format("2006-01") != month || start.After(now) {
		return Interval{}, ErrInvalidMonth
	}
	end := start.AddDate(0, 1, 0)
	if now.Before(end) {
		end = now.UTC()
	}
	return Interval{Start: start, EndExclusive: end}, nil
}

type VerificationWeek struct {
	WeekStart string `json:"week_start"`
	Accounts  int64  `json:"accounts"`
}
type ObservedVerifications struct {
	Weeks []VerificationWeek `json:"weeks"`
}

// Counts are observations from retained Auth records, not complete historical
// KPI populations or an MAU-filtered conversion numerator.
type Counts struct {
	Observed                     *ObservedVerifications `json:"observed_verifications,omitempty" gorm:"-"`
	AccountsCreated              int64                  `json:"accounts_created"`
	FirstQualifyingMockCheckouts int64                  `json:"first_qualifying_mock_checkouts"`
}

type Unavailable struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason"`
}

type Report struct {
	Interval Interval `json:"interval"`
	Coverage string   `json:"coverage"`
	Counts
	VerifiedRegistrations Unavailable `json:"verified_registrations"`
	D7Retention           Unavailable `json:"d7_retention"`
	PremiumConversion     Unavailable `json:"premium_conversion"`
}

func NewReport(interval Interval, counts Counts) (Report, error) {
	if counts.AccountsCreated < 0 || counts.FirstQualifyingMockCheckouts < 0 {
		return Report{}, ErrUnavailable
	}
	return Report{
		Interval: interval, Coverage: "observed_retained_records", Counts: counts,
		VerifiedRegistrations: Unavailable{Reason: "first_verification_history_unavailable"},
		D7Retention:           Unavailable{Reason: "signup_history_and_day7_activity_coverage_unavailable"},
		PremiumConversion:     Unavailable{Reason: "historical_checkout_and_MAU_intersection_coverage_unavailable"},
	}, nil
}
