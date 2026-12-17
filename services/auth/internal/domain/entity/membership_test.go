package entity

import (
	"testing"
	"time"
)

func TestRenewPremiumUsesLaterInstantAndFixedThirtyDays(t *testing.T) {
	// Cross a daylight-saving transition: membership is 720 hours, not 30 local dates.
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 1, 12, 0, 0, 987654321, zone)
	future := now.Add(45 * time.Hour)
	for _, tc := range []struct {
		name   string
		expiry *time.Time
		base   time.Time
	}{
		{"absent", nil, now},
		{"expired", membershipTime(now.Add(-time.Hour)), now},
		{"exact expiry", membershipTime(now), now},
		{"future", &future, future},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := &User{PremiumUntil: tc.expiry}
			var original time.Time
			if tc.expiry != nil {
				original = *tc.expiry
			}
			user.RenewPremium(now)
			want := tc.base.UTC().Truncate(time.Second).Add(720 * time.Hour)
			if !user.PremiumExpiry().Equal(want) || user.PremiumUntil.Location() != time.UTC || user.PremiumUntil.Nanosecond() != 0 {
				t.Fatalf("expiry = %v, want whole UTC second %v", user.PremiumUntil, want)
			}
			if tc.expiry != nil && !tc.expiry.Equal(original) {
				t.Fatal("renewal mutated the prior expiry referenced by audit history")
			}
			user.RenewPremium(now)
			if !user.PremiumExpiry().Equal(want.Add(720 * time.Hour)) {
				t.Fatal("second intentional renewal must extend existing expiry by 720h")
			}
		})
	}
}

func TestPremiumExpiryAbsentAndPresent(t *testing.T) {
	user := &User{}
	if !user.PremiumExpiry().IsZero() {
		t.Fatal("absent membership must have zero expiry")
	}
	expiry := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	user.PremiumUntil = &expiry
	if !user.PremiumExpiry().Equal(expiry) {
		t.Fatalf("expiry = %v, want %v", user.PremiumExpiry(), expiry)
	}
}

func membershipTime(v time.Time) *time.Time { return &v }
