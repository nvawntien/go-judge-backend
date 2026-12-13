package domain

import "time"

// Consumer-side values mapped from Auth's account-only historical response by
// authenticated native adapters. They are not a competing account authority.
type RatingAccountProof struct {
	UserID                            string
	Known, Present, Active, Suspended bool
	Revision                          int64
	EffectiveAt                       *time.Time
}
type RatingAccountEvidence struct {
	ID                string
	Request           RatingEligibilityRequest
	CoverageStartedAt time.Time
	AccountsComplete  bool
	Accounts          []RatingAccountProof
}

// Coverage comes from immutable owning/deployment enrollment, never from a
// missing RPC or the consumer's wall clock. End is exclusive when present.
type RatingCapabilityEvidence struct {
	ID                 string
	Scope              RatingEligibilityRequest
	Complete           bool
	Capability, Policy string
	CoverageStartedAt  time.Time
	CoverageEndedAt    *time.Time
}
type RatingFlagEvidence struct {
	Capability     RatingCapabilityEvidence
	FlaggedUserIDs []string
}
type RatingEligibilityProvenance struct {
	Accounts                   RatingAccountEvidence
	DisqualificationCapability RatingCapabilityEvidence
	Flags                      RatingFlagEvidence
}
