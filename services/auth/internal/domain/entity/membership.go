package entity

import "time"

const MembershipDuration = 30 * 24 * time.Hour

type MembershipAction string

const (
	MembershipCheckout MembershipAction = "checkout"
	MembershipGrant    MembershipAction = "grant"
	MembershipRevoke   MembershipAction = "revoke"
)

type MembershipAudit struct {
	ID                   string
	RequestID            string
	ActorID              string
	UserID               string
	Action               MembershipAction
	PreviousPremiumUntil *time.Time
	PremiumUntil         *time.Time
	CreatedAt            time.Time
}

// RenewPremium applies the fixed simulated entitlement duration to the later
// of now and the existing expiry. The application persists this under a lock.
func (u *User) RenewPremium(now time.Time) {
	base := now.UTC().Truncate(time.Second)
	if u.PremiumUntil != nil && u.PremiumUntil.After(base) {
		base = u.PremiumUntil.UTC().Truncate(time.Second)
	}
	until := base.Add(MembershipDuration)
	u.PremiumUntil = &until
}
