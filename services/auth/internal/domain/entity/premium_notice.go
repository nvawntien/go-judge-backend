package entity

import "time"

const PremiumLead = 72 * time.Hour
const (
	PremiumExpiring = "expiring"
	PremiumExpired  = "expired"
)

func (a MembershipAudit) Change() string {
	if a.Action == MembershipRevoke {
		return "revoked"
	}
	if a.PreviousPremiumUntil != nil && a.PreviousPremiumUntil.After(a.CreatedAt) {
		return "extended"
	}
	return "granted"
}

// DuePremiumNotice evaluates the locked current term at the primary clock.
// Recovery beyond the reminder window can issue only natural expiry.
func DuePremiumNotice(until, now time.Time, reminded, expired bool) string {
	if expired || until.IsZero() || now.IsZero() {
		return ""
	}
	if !now.Before(until) {
		return PremiumExpired
	}
	if !reminded && !now.Before(until.Add(-PremiumLead)) {
		return PremiumExpiring
	}
	return ""
}
