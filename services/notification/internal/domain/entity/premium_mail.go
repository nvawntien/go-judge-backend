package entity

import (
	"time"

	"github.com/google/uuid"
)

// PremiumMail carries immutable term evidence only. Addresses are resolved at launch.
type PremiumMail struct {
	InboxID, RecipientID, TermID uuid.UUID
	Notice                       string
	ExpiresAt                    time.Time
}

func (p PremiumMail) Kind() Kind {
	switch p.Notice {
	case "granted", "extended":
		return PremiumGranted
	case "expiring":
		return PremiumExpiring
	case "expired":
		return PremiumExpired
	}
	return ""
}

func (p PremiumMail) EligibleAt(now time.Time) bool {
	if p.InboxID == uuid.Nil || p.RecipientID == uuid.Nil || p.TermID == uuid.Nil || p.ExpiresAt.IsZero() {
		return false
	}
	switch p.Kind() {
	case PremiumGranted:
		return now.Before(p.ExpiresAt)
	case PremiumExpiring:
		return !now.Before(p.ExpiresAt.Add(-72*time.Hour)) && now.Before(p.ExpiresAt)
	case PremiumExpired:
		return !now.Before(p.ExpiresAt)
	}
	return false
}
