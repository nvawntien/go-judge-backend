package dto

import "time"

type MembershipStatus struct {
	UserID       string     `json:"user_id"`
	PremiumUntil *time.Time `json:"premium_until"`
	Active       bool       `json:"active"`
}

type MembershipRequest struct {
	RequestID       string `json:"request_id" binding:"required,uuid"`
	ExpectedActorID string `json:"expected_actor_id,omitempty"`
}

type CheckoutRequest struct {
	RequestID       string `json:"request_id" binding:"required,uuid"`
	Confirm         bool   `json:"confirm"`
	ExpectedActorID string `json:"expected_actor_id,omitempty"`
}

type CheckoutResponse struct {
	Membership  MembershipStatus `json:"membership"`
	Credentials *LoginResponse   `json:"credentials"`
}
