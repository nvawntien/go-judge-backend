// Package reviewlifecycle contains dormant owning lifecycle values. These values
// do not authorize admission, execute prechecks, or establish digest coverage.
package reviewlifecycle

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const QuizValidatorRevision = "quiz-v1"

var (
	ErrUnavailable = errors.New("review lifecycle unavailable")
	ErrInvalid     = errors.New("invalid review lifecycle value")
	ErrConflict    = errors.New("review lifecycle conflict")
	ErrLimit       = errors.New("review reservation limit")
)

// QuizRevision is an immutable complete payload. Accessors return values, so a
// caller cannot alter a submitted revision by retaining an input slice.
type QuizRevision struct {
	id          string
	contentID   string
	number      int64
	question    string
	options     [4]string
	correct     int
	explanation string
}

// NewQuizRevision implements the accepted bounded v1 normalization. Only DSA is
// admitted under the existing storage containment; TrackAccess is a separate gate.
func NewQuizRevision(id, contentID string, number int64, track, question string, options []string, correct int, explanation string) (QuizRevision, error) {
	if !canonicalUUID(id) || !canonicalUUID(contentID) || number <= 0 || track != "dsa" || len(options) != 4 || correct < 1 || correct > 4 {
		return QuizRevision{}, ErrInvalid
	}
	question = strings.TrimSpace(question)
	explanation = strings.TrimSpace(explanation)
	if !validText(question, 16*1024) || !validText(explanation, 64*1024) {
		return QuizRevision{}, ErrInvalid
	}
	r := QuizRevision{id: id, contentID: contentID, number: number, question: question, correct: correct, explanation: explanation}
	for i, option := range options {
		option = strings.TrimSpace(option)
		if !validText(option, 4*1024) {
			return QuizRevision{}, ErrInvalid
		}
		for j := 0; j < i; j++ {
			if r.options[j] == option {
				return QuizRevision{}, ErrInvalid
			}
		}
		r.options[i] = option
	}
	return r, nil
}

func (r QuizRevision) ID() string          { return r.id }
func (r QuizRevision) ContentID() string   { return r.contentID }
func (r QuizRevision) Number() int64       { return r.number }
func (r QuizRevision) Question() string    { return r.question }
func (r QuizRevision) Options() [4]string  { return r.options }
func (r QuizRevision) CorrectOption() int  { return r.correct }
func (r QuizRevision) Explanation() string { return r.explanation }

func canonicalUUID(value string) bool {
	parsed, err := uuid.Parse(value)
	return err == nil && parsed != uuid.Nil && parsed.String() == value
}

func validText(value string, maxBytes int) bool {
	return value != "" && len(value) <= maxBytes && utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

// Validate rejects the zero value before any persistence. It does not establish
// admission authority or immutable storage acceptance.
func (r QuizRevision) Validate() error {
	options := r.Options()
	_, err := NewQuizRevision(r.id, r.contentID, r.number, "dsa", r.question, options[:], r.correct, r.explanation)
	return err
}
