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

type ReservationGrades interface {
	ReservedDifficulty(context.Context, string, int64) (string, error)
}

// PracticeCatalog checks only published material in the requested track. Return no content.
func PracticeCatalog(problems outbound.SubmissionProblemRepository, quizzes Reader, grades ReservationGrades) func(context.Context, string, string, contenttrack.Track, string) (bool, string, error) {
	return func(ctx context.Context, kind, id string, track contenttrack.Track, contestID string) (bool, string, error) {
		if !track.Valid() || (contestID != "") != (kind == "contest-problem") {
			return false, "", nil
		}
		switch kind {
		case "problem", "contest-problem":
			number, err := strconv.ParseInt(id, 10, 64)
			if err != nil || number < 1 || strconv.FormatInt(number, 10) != id {
				return false, "", nil
			}
			if kind == "contest-problem" {
				cid, err := uuid.Parse(contestID)
				if err != nil || cid == uuid.Nil || cid.String() != contestID || grades == nil || track != contenttrack.DSA {
					return false, "", nil
				}
				grade, err := grades.ReservedDifficulty(ctx, contestID, number)
				return false, grade, err
			}
			meta, err := problems.GetSubmissionProblem(ctx, number)
			if errors.Is(err, domain.ErrProblemNotFound) {
				return false, "", nil
			}
			if err == nil && meta.ID == number && !meta.IsHidden && meta.Track == track {
				return true, meta.Difficulty, nil
			}
			return false, "", err
		case "quiz":
			key, err := uuid.Parse(id)
			if err != nil || key == uuid.Nil || key.String() != id {
				return false, "", nil
			}
			q, err := quizzes.Current(ctx, id)
			if errors.Is(err, ErrNotFound) {
				return false, "", nil
			}
			if err == nil && q.Published && q.QuizID == id && q.Track == track {
				return true, q.Difficulty, nil
			}
			return false, "", err
		default:
			return false, "", nil
		}
	}
}
