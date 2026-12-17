package outbound

import "context"

// JudgedPublisher persists any applicable verdict publication in the caller's
// existing result transaction. It receives identities only, never judge content.
// A failure must abort the verdict/results/attempt transaction.
type JudgedPublisher interface {
	PublishJudged(ctx context.Context, submissionID int64, attemptID string) error
}
