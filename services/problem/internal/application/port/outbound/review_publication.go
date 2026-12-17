package outbound

import (
	"context"
	"time"
)

// ReviewPublication describes an already authorized owning transition. It does
// not establish eligibility, trusted precheck authority or decision permission.
// OccurrenceID is the stable admitted-command/result/decision identity, reused
// on uncertain retries. ContentID is the internal anchor; Subject is the public
// canonical decimal Problem ID or Quiz UUID. No private text belongs here.
type ReviewPublication struct {
	OccurrenceID, ReviewID, ContentID, Kind, Subject, UserID string
	Type                                                     string
	OccurredAt                                               time.Time
	Origin, OriginatingRequestID                             string
	Outcome, DecisionID, Decision, ReasonCategory            string
}

// ReviewPublications publishes only inside the caller's owning transaction.
// A passed precheck and actual Pending transition must be supplied together in
// that order as distinct facts. Every error requires the caller to roll back.
// The adapter recovers persisted identities/bytes on replay; callers never mint
// replacement occurrence IDs to resolve an uncertain commit.
type ReviewPublications interface {
	Publish(context.Context, []ReviewPublication) error
}
