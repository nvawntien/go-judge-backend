package review

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type QuizAuthoringService interface {
	SaveDraft(context.Context, community.Actor, community.QuizDraftInput) (community.QuizDraftResult, error)
	SubmitReview(context.Context, community.Actor, community.QuizSubmissionInput, community.QuizPrecheckCommand) (reviewlifecycle.Outcome, error)
}

var _ QuizAuthoringService = (*community.QuizAuthoring)(nil)

type QuizAuthoringHandler struct{ service QuizAuthoringService }

func NewQuizAuthoringHandler(service QuizAuthoringService) *QuizAuthoringHandler {
	return &QuizAuthoringHandler{service}
}

func quizAuthor(c *gin.Context) (community.Actor, error) {
	claims, ok := auth.GetClaims(c)
	if !ok || !moderationUUID(claims.UserID) {
		return community.Actor{}, domain.ErrActorUnauthenticated
	}
	if _, ok := rbac.ParseRole(string(claims.Role)); !ok {
		return community.Actor{}, domain.ErrActorUnauthenticated
	}
	return community.Actor{ID: claims.UserID, Role: claims.Role, PremiumUntil: claims.PremiumUntil}, nil
}

// Both concrete commands reject duplicate/unknown/null fields before application
// invocation. This parser is local to these two authoring DTOs, not a framework.
func quizAuthoringBody(body io.Reader, dst any, allowed ...string) error {
	return strictAuthoringBody(body, 128*1024, dst, allowed...)
}
func strictAuthoringBody(body io.Reader, limit int, dst any, allowed ...string) error {
	if body == nil {
		return reviewlifecycle.ErrInvalid
	}

	raw, err := io.ReadAll(io.LimitReader(body, int64(limit+1)))
	if err != nil || len(raw) > limit || !utf8.Valid(raw) {
		return reviewlifecycle.ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return reviewlifecycle.ErrInvalid
	}
	fields := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok || fields[key] != nil {
			return reviewlifecycle.ErrInvalid
		}
		known := false
		for _, name := range allowed {
			known = known || name == key
		}
		if !known {
			return reviewlifecycle.ErrInvalid
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return reviewlifecycle.ErrInvalid
		}
		fields[key] = value
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return reviewlifecycle.ErrInvalid
	}
	if _, err := decoder.Token(); err != io.EOF {
		return reviewlifecycle.ErrInvalid
	}
	raw, err = json.Marshal(fields)
	if err != nil || json.Unmarshal(raw, dst) != nil {
		return reviewlifecycle.ErrInvalid
	}
	return nil
}

func (h *QuizAuthoringHandler) actor(c *gin.Context) (community.Actor, bool) {
	c.Header("Cache-Control", "no-store")
	actor, err := quizAuthor(c)
	if err == nil && !moderationUUID(c.Param("quiz_id")) {
		err = reviewlifecycle.ErrInvalid
	}
	if err == nil && (h == nil || h.service == nil || c.Request.Context().Err() != nil) {
		err = reviewlifecycle.ErrUnavailable
	}
	if err != nil {
		quizAuthoringFailure(c, err)
		return community.Actor{}, false
	}
	return actor, true
}

func (h *QuizAuthoringHandler) SaveDraft(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var body struct {
		Track              *contenttrack.Track `json:"track"`
		ContentID          string              `json:"content_id"`
		RevisionID         string              `json:"revision_id"`
		RevisionNumber     string              `json:"revision_number"`
		ExpectedRevisionID string              `json:"expected_revision_id"`
		Question           string              `json:"question"`
		Options            []string            `json:"options"`
		CorrectOption      int                 `json:"correct_option"`
		Explanation        string              `json:"explanation"`
	}
	err := quizAuthoringBody(c.Request.Body, &body, "track", "content_id", "revision_id", "revision_number", "expected_revision_id", "question", "options", "correct_option", "explanation")
	number, numberErr := strconv.ParseInt(body.RevisionNumber, 10, 64)
	if err == nil && body.Track != nil && !body.Track.Valid() {
		err = reviewlifecycle.ErrInvalid
	}
	if err == nil && (numberErr != nil || number <= 0 || strconv.FormatInt(number, 10) != body.RevisionNumber) {
		err = reviewlifecycle.ErrInvalid
	}
	if err == nil && (!moderationUUID(body.ContentID) || !moderationUUID(body.RevisionID) || (body.ExpectedRevisionID != "" && !moderationUUID(body.ExpectedRevisionID)) || len(body.Options) != 4 || body.CorrectOption < 1 || body.CorrectOption > 4) {
		err = reviewlifecycle.ErrInvalid
	}
	if c.Request.Context().Err() != nil {
		err = reviewlifecycle.ErrUnavailable
	}
	if err != nil {
		quizAuthoringFailure(c, err)
		return
	}
	in := community.QuizDraftInput{Track: body.Track, QuizID: c.Param("quiz_id"), ContentID: body.ContentID, RevisionID: body.RevisionID, ExpectedRevisionID: body.ExpectedRevisionID, RevisionNumber: number, Question: body.Question, Options: body.Options, CorrectOption: body.CorrectOption, Explanation: body.Explanation}
	result, err := h.service.SaveDraft(c.Request.Context(), actor, in)
	if c.Request.Context().Err() != nil || (err == nil && (result.QuizID != in.QuizID || result.RevisionID != in.RevisionID)) {
		err = reviewlifecycle.ErrCommitUncertain
	}
	if err != nil {
		quizAuthoringFailure(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, struct {
		QuizID     string `json:"quiz_id"`
		RevisionID string `json:"revision_id"`
	}{result.QuizID, result.RevisionID})
}

func (h *QuizAuthoringHandler) SubmitReview(c *gin.Context) {
	actor, ok := h.actor(c)
	if !ok {
		return
	}
	var body struct {
		CommandID         string `json:"command_id"`
		RequestID         string `json:"request_id"`
		AdmissionID       string `json:"admission_id"`
		ReviewID          string `json:"review_id"`
		RevisionID        string `json:"revision_id"`
		PrecheckCommandID string `json:"precheck_command_id"`
		PrecheckID        string `json:"precheck_id"`
		PrecheckAttemptID string `json:"precheck_attempt_id"`
	}
	err := quizAuthoringBody(c.Request.Body, &body, "command_id", "request_id", "admission_id", "review_id", "revision_id", "precheck_command_id", "precheck_id", "precheck_attempt_id")
	for _, id := range []string{body.CommandID, body.RequestID, body.AdmissionID, body.ReviewID, body.RevisionID, body.PrecheckCommandID, body.PrecheckID, body.PrecheckAttemptID} {
		if !moderationUUID(id) {
			err = reviewlifecycle.ErrInvalid
		}
	}
	if body.CommandID == body.PrecheckCommandID {
		err = reviewlifecycle.ErrInvalid
	}
	if c.Request.Context().Err() != nil {
		err = reviewlifecycle.ErrUnavailable
	}
	if err != nil {
		quizAuthoringFailure(c, err)
		return
	}
	in := community.QuizSubmissionInput{CommandID: body.CommandID, RequestID: body.RequestID, AdmissionID: body.AdmissionID, ReviewID: body.ReviewID, QuizID: c.Param("quiz_id"), RevisionID: body.RevisionID}
	precheck := community.QuizPrecheckCommand{CommandID: body.PrecheckCommandID, ID: body.PrecheckID, AttemptID: body.PrecheckAttemptID}
	result, err := h.service.SubmitReview(c.Request.Context(), actor, in, precheck)
	if c.Request.Context().Err() != nil || (err == nil && result.ID != in.ReviewID) {
		err = reviewlifecycle.ErrCommitUncertain
	}
	if err != nil {
		quizAuthoringFailure(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, struct {
		ReviewID string `json:"review_id"`
	}{result.ID})
}

func quizAuthoringFailure(c *gin.Context, err error) {
	code, message := response.CodeServiceUnavailable, "quiz authoring unavailable; retry the same input"
	switch {
	case errors.Is(err, domain.ErrActorUnauthenticated):
		code, message = response.CodeUnauthorized, "authentication required"
	case errors.Is(err, domain.ErrPermissionDenied):
		code, message = response.CodeForbidden, "quiz authoring forbidden"
	case errors.Is(err, reviewlifecycle.ErrInvalid):
		code, message = response.CodeParamInvalid, "invalid quiz authoring request"
	case errors.Is(err, domain.ErrProblemNotFound):
		code, message = response.CodeNotFound, "quiz review not found"
	case errors.Is(err, reviewlifecycle.ErrConflict):
		code, message = response.CodeConflict, "quiz revision or command changed"
	case errors.Is(err, reviewlifecycle.ErrLimit):
		code, message = response.CodeConflict, "review capacity reached"
	}
	response.Error(c, code, message)
}
