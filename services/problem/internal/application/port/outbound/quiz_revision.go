package outbound

import (
	"context"

	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// QuizRevisionWriter persists an immutable revision and its complete private
// payload within the caller's owning transaction. The caller must roll back the
// entire transaction on any error. Success is not a commit or admission receipt.
type QuizRevisionWriter interface {
	Save(context.Context, reviewlifecycle.QuizRevision) error
}
