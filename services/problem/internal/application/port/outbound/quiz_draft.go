package outbound

import (
	"context"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// QuizDraftStore receives the author from verified application identity, never
// browser ownership claims. Empty expectedRevision creates revision one.
// A successful save is only a draft, without admission or publication.
type QuizDraftStore interface {
	SaveAuthorized(ctx context.Context, verifiedAuthorID, quizID, expectedRevision string, revision reviewlifecycle.QuizRevision, authorize func() error) error
}
