package quiz

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// Service requires explicit owning dependencies and a clock. A missing dependency
// fails closed; this package never substitutes an in-memory store or wall clock.
type Service struct {
	reader   Reader
	attempts Attempts
	now      func() time.Time
}

func New(reader Reader, attempts Attempts, now func() time.Time) *Service {
	return &Service{reader: reader, attempts: attempts, now: now}
}

func (s *Service) Read(ctx context.Context, actor Actor, quizID string) (Detail, error) {
	if ctx.Err() != nil {
		return Detail{}, ErrUnavailable
	}
	if !validID(quizID) {
		return Detail{}, ErrInvalid
	}
	if err := validateActor(actor, false); err != nil {
		return Detail{}, err
	}
	if s == nil || s.reader == nil || s.now == nil {
		return Detail{}, ErrUnavailable
	}
	snapshot, err := s.reader.Current(ctx, quizID)
	if ctx.Err() != nil {
		return Detail{}, ErrUnavailable
	}
	if err != nil {
		return Detail{}, safe(err)
	}
	if err = authorize(snapshot, actor, s.now()); err != nil {
		return Detail{}, err
	}
	if !validSnapshot(snapshot, quizID) {
		return Detail{}, ErrUnavailable
	}
	r := snapshot.Revision
	if ctx.Err() != nil {
		return Detail{}, ErrUnavailable
	}
	return Detail{QuizID: quizID, RevisionID: r.ID(), Track: snapshot.Track, Question: r.Question(), Options: r.Options()}, nil
}

func (s *Service) Evaluate(ctx context.Context, in Answer) (Result, error) {
	if ctx.Err() != nil {
		return Result{}, ErrUnavailable
	}
	if err := validateActor(in.Actor, true); err != nil {
		return Result{}, err
	}
	if !validID(in.QuizID) || !validID(in.RevisionID) || !validID(in.AttemptID) || in.SelectedOption < 1 || in.SelectedOption > 4 {
		return Result{}, ErrInvalid
	}
	if s == nil || s.attempts == nil || s.now == nil {
		return Result{}, ErrUnavailable
	}
	var receipt Receipt
	var graded reviewlifecycle.QuizRevision
	err := s.attempts.WithQuiz(ctx, in.QuizID, func(tx AttemptTx) error {
		if ctx.Err() != nil {
			return ErrUnavailable
		}
		if tx == nil {
			return ErrUnavailable
		}
		snapshot, err := tx.Current(ctx)
		if ctx.Err() != nil {
			return ErrUnavailable
		}
		if err != nil {
			return err
		}
		// Recheck on every callback, including transaction retries and saved results.
		if err = authorize(snapshot, in.Actor, s.now()); err != nil {
			return err
		}
		if !validSnapshot(snapshot, in.QuizID) {
			return ErrUnavailable
		}
		saved, found, err := tx.FindAttempt(ctx, in.AttemptID)
		if ctx.Err() != nil {
			return ErrUnavailable
		}
		if err != nil {
			return err
		}
		if found {
			if saved.UserID != in.Actor.UserID || saved.QuizID != in.QuizID || saved.RevisionID != in.RevisionID || saved.AttemptID != in.AttemptID || saved.SelectedOption != in.SelectedOption {
				return ErrConflict
			}
			revision, err := tx.Revision(ctx, saved.RevisionID)
			if ctx.Err() != nil {
				return ErrUnavailable
			}
			if err != nil {
				return ErrUnavailable
			}
			if !validRevision(revision, snapshot.ContentID, saved.RevisionID) || saved.Track != snapshot.Track || revision.Track() != saved.Track || saved.Correct != (saved.SelectedOption == revision.CorrectOption()) {
				return ErrUnavailable
			}
			graded = revision
			receipt = saved
			if ctx.Err() != nil {
				return ErrUnavailable
			}
			return nil
		}
		if in.RevisionID != snapshot.Revision.ID() {
			return ErrConflict
		}
		graded = snapshot.Revision
		receipt = Receipt{UserID: in.Actor.UserID, QuizID: in.QuizID, RevisionID: in.RevisionID, AttemptID: in.AttemptID, SelectedOption: in.SelectedOption, Correct: in.SelectedOption == snapshot.Revision.CorrectOption(), Track: snapshot.Track}
		err = tx.InsertAttemptAndEnqueue(ctx, receipt)
		if ctx.Err() != nil {
			return ErrUnavailable
		}
		return err
	})
	if ctx.Err() != nil {
		return Result{}, ErrUnavailable
	}
	if err != nil {
		return Result{}, safe(err)
	}
	// Guard an invalid adapter which reports success without invoking its callback.
	if receipt.AttemptID != in.AttemptID {
		return Result{}, ErrUnavailable
	}
	if ctx.Err() != nil {
		return Result{}, ErrUnavailable
	}
	return Result{AttemptID: receipt.AttemptID, QuizID: receipt.QuizID, RevisionID: receipt.RevisionID, SelectedOption: receipt.SelectedOption, Correct: receipt.Correct, CorrectOption: graded.CorrectOption(), Explanation: graded.Explanation()}, nil
}

func validID(value string) bool {
	parsed, err := uuid.Parse(value)
	return err == nil && parsed != uuid.Nil && parsed.String() == value
}

func validateActor(a Actor, required bool) error {
	if a.UserID == "" && a.Role == "" && a.PremiumUntil.IsZero() && !required {
		return nil
	}
	if !validID(a.UserID) {
		return ErrUnauthenticated
	}
	if _, ok := rbac.ParseRole(string(a.Role)); !ok {
		return ErrUnauthenticated
	}
	return nil
}

func authorize(snapshot Snapshot, actor Actor, now time.Time) error {
	// Reject mismatched revision classification even for entitled actors.
	access := contenttrack.TrackAccess(snapshot.Track, actor.Role, actor.PremiumUntil, now)
	if !snapshot.Published || access != contenttrack.Full {
		return ErrNotFound
	}
	if !snapshot.Revision.Track().Valid() {
		return ErrUnavailable
	}
	if snapshot.Revision.Track() != snapshot.Track {
		return ErrNotFound
	}
	return nil
}

func validSnapshot(snapshot Snapshot, quizID string) bool {
	return validID(snapshot.QuizID) && validID(snapshot.ContentID) && snapshot.QuizID == quizID && validRevision(snapshot.Revision, snapshot.ContentID, snapshot.Revision.ID())
}

func validRevision(r reviewlifecycle.QuizRevision, contentID, revisionID string) bool {
	return r.Validate() == nil && r.ContentID() == contentID && r.ID() == revisionID
}

func safe(err error) error {
	for _, known := range []error{ErrInvalid, ErrUnauthenticated, ErrNotFound, ErrConflict} {
		if errors.Is(err, known) {
			return known
		}
	}
	return ErrUnavailable
}
