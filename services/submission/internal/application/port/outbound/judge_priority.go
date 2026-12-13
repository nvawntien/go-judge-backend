package outbound

import (
	"context"

	"go-judge-system/pkg/judge"
)

// JudgeJobClassifier reads the complete owning association inside the caller's
// submission transaction. Errors must abort publication, never imply Normal.
type JudgeJobClassifier interface {
	IsContestJob(context.Context, judge.JobMessage) (bool, error)
}
