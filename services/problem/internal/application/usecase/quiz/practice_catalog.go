package quiz

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
)

// PracticeCatalog checks only published, public DSA material. Return no content.
func PracticeCatalog(problems outbound.SubmissionProblemRepository, quizzes Reader) func(context.Context, string, string) (bool, error) {
	return func(ctx context.Context, kind, id string) (bool, error) {
		switch kind {
		case "problem":
			number, err := strconv.ParseInt(id, 10, 64)
			if err != nil || number < 1 || strconv.FormatInt(number, 10) != id {
				return false, nil
			}
			meta, err := problems.GetSubmissionProblem(ctx, number)
			if errors.Is(err, domain.ErrProblemNotFound) {
				return false, nil
			}
			return err == nil && meta.ID == number && !meta.IsHidden && meta.Track == contenttrack.DSA, err
		case "quiz":
			key, err := uuid.Parse(id)
			if err != nil || key == uuid.Nil || key.String() != id {
				return false, nil
			}
			q, err := quizzes.Current(ctx, id)
			if errors.Is(err, ErrNotFound) {
				return false, nil
			}
			return err == nil && q.Published && q.QuizID == id && q.Track == contenttrack.DSA, err
		default:
			return false, nil
		}
	}
}
