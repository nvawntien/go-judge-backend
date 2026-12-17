// Package quiz implements dormant application behavior. It has no runtime wiring
// or persistence adapter; callers must not present test doubles as durable storage.
package quiz

import (
	"context"
	"errors"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

var (
	ErrInvalid         = errors.New("invalid quiz request")
	ErrUnauthenticated = errors.New("quiz authentication required")
	ErrNotFound        = errors.New("quiz not found")
	ErrConflict        = errors.New("quiz attempt conflict")
	ErrUnavailable     = errors.New("quiz unavailable")
)

// Actor is supplied exclusively by a trusted authentication adapter, after
// verification/revocation checks. It is never decoded from a request body.
// Its zero value represents a Guest for reads only.
type Actor struct {
	UserID       string
	Role         rbac.Role
	PremiumUntil time.Time
}

// Snapshot is authoritative owning state, not client input or a review outcome.
// Published means undeleted and currently published under the owner's reviewed
// policy. That policy and persistence mapping remain activation prerequisites.
type Snapshot struct {
	Difficulty string
	// QuizID is the public quizzes.id; ContentID is the distinct internal
	// review_contents.id anchor. Revision.ContentID must match ContentID.
	QuizID    string
	ContentID string
	Published bool
	Track     contenttrack.Track
	Revision  reviewlifecycle.QuizRevision
}

// Reader loads an authoritative publication/revision snapshot on every request.
// Missing/deleted objects return ErrNotFound. No entitlement decisions are cached.
type Reader interface {
	Current(context.Context, string) (Snapshot, error)
}

// Attempts must use the owning primary database. WithQuiz serializes publication,
// hide/delete/replacement and immutable revision binding throughout its callback;
// it also serializes globally unique attempt identities across actors and Quizzes.
// Callback errors roll back ALL changes. Success means confirmed atomic commit.
// Unknown commit outcome returns an error; retries recover the SAME attempt on
// the primary. No process-local idempotency map can implement this contract.
type Attempts interface {
	WithQuiz(context.Context, string, func(AttemptTx) error) error
}

// AttemptTx is transaction-scoped; it must not escape WithQuiz. No transaction
// implementation is supplied here. Historical revisions are immutable and retained.
type AttemptTx interface {
	Current(context.Context) (Snapshot, error)
	FindAttempt(context.Context, string) (Receipt, bool, error)
	Revision(context.Context, string) (reviewlifecycle.QuizRevision, error)
	// InsertAttemptAndEnqueue commits the unique attempt binding/result and exactly
	// one existing astracode.quiz.answered.v1 intent in the owner's existing Outbox.
	// Both writes share this transaction; any failure rolls back both. Derive data
	// via receipt.EventData(). The owner supplies the existing envelope identity,
	// database occurrence time and known request correlation from context. Subject
	// and Kafka key are AttemptID, topic astracode.problem.events. Replay never calls
	// this method. It must enforce uniqueness, not overwrite an existing attempt.
	InsertAttemptAndEnqueue(context.Context, Receipt) error
}

// Answer contains untrusted client input plus the separately verified actor.
type Answer struct {
	Actor          Actor
	QuizID         string
	RevisionID     string
	AttemptID      string
	SelectedOption int
}

// Receipt is owning durable state, not an HTTP DTO. Track is immutable per receipt.
type Receipt struct {
	UserID         string
	QuizID         string
	RevisionID     string
	AttemptID      string
	SelectedOption int
	Correct        bool
	Track          contenttrack.Track
}

// AnsweredData matches the existing versioned payload without extending it.
// It excludes selected option, answer key, explanation and revision content.
type AnsweredData struct {
	UserID    string             `json:"user_id"`
	QuizID    string             `json:"quiz_id"`
	AttemptID string             `json:"quiz_attempt_id"`
	Correct   bool               `json:"correct"`
	Track     contenttrack.Track `json:"track"`
}

func (r Receipt) EventData() AnsweredData {
	return AnsweredData{UserID: r.UserID, QuizID: r.QuizID, AttemptID: r.AttemptID, Correct: r.Correct, Track: r.Track}
}

type Detail struct {
	QuizID     string             `json:"quiz_id"`
	RevisionID string             `json:"revision_id"`
	Track      contenttrack.Track `json:"track"`
	Question   string             `json:"question"`
	Options    [4]string          `json:"options"`
}

// Result reveals feedback only after confirmed commit/replay, from the graded revision.
type Result struct {
	AttemptID      string `json:"quiz_attempt_id"`
	QuizID         string `json:"quiz_id"`
	RevisionID     string `json:"revision_id"`
	SelectedOption int    `json:"selected_option"`
	Correct        bool   `json:"correct"`
	CorrectOption  int    `json:"correct_option"`
	Explanation    string `json:"explanation"`
}
