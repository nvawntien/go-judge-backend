package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"

	"go-judge-system/services/ai/internal/assistant"
)

const quizOptions = 4

// quizDetail is the Problem service's learner-facing quiz contract. It carries
// no correct option or explanation; a response that does is rejected.
type quizDetail struct {
	QuizID     string              `json:"quiz_id"`
	RevisionID string              `json:"revision_id"`
	Track      string              `json:"track"`
	Question   string              `json:"question"`
	Options    []string `json:"options"`
}

// QuizAvailable reports whether the learner can open this published DSA quiz.
// Only the learner-facing detail is read, to confirm the quiz exists and is a
// DSA quiz; nothing from it is kept. An unknown, unpublished or unentitled quiz
// is false with no error, and a malformed or answer-bearing response is
// unavailable.
func (c *Client) QuizAvailable(ctx context.Context, cred assistant.Credential, id string) (bool, error) {
	if !isQuizID(id) {
		return false, nil
	}
	var raw json.RawMessage
	if err := c.get(ctx, cred, "/api/v1/me/quizzes/"+url.PathEscape(id), nil, &raw); err != nil {
		if errors.Is(err, errNotFound) {
			return false, nil
		}
		return false, err
	}
	var detail quizDetail
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&detail) != nil {
		return false, assistant.ErrUnavailable
	}
	if _, err := dec.Token(); err != io.EOF {
		return false, assistant.ErrUnavailable
	}
	if detail.QuizID != id || detail.Track != trackDSA || !isQuizID(detail.RevisionID) || strings.TrimSpace(detail.Question) == "" || len(detail.Options) != quizOptions {
		return false, assistant.ErrUnavailable
	}
	for _, option := range detail.Options {
		if strings.TrimSpace(option) == "" {
			return false, assistant.ErrUnavailable
		}
	}
	return true, nil
}
