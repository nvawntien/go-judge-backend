// Package quiz provides dormant HTTP adapters; it registers no routes.
package quiz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	application "go-judge-system/services/problem/internal/application/usecase/quiz"
)

// Service is implemented by the existing application, which owns access and grading.
type Service interface {
	Read(context.Context, application.Actor, string) (application.Detail, error)
	Evaluate(context.Context, application.Answer) (application.Result, error)
}

var _ Service = (*application.Service)(nil)

const maxAnswerBytes = 1024

type Handler struct{ service Service }

func New(service Service) *Handler { return &Handler{service: service} }

func (h *Handler) Detail(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	actor, err := actorFromClaims(c, false)
	if err != nil {
		fail(c, err)
		return
	}
	id := c.Param("quiz_id")
	if !validID(id) {
		fail(c, application.ErrInvalid)
		return
	}
	if c.Request.Context().Err() != nil || h.service == nil {
		fail(c, application.ErrUnavailable)
		return
	}
	detail, err := h.service.Read(c.Request.Context(), actor, id)
	if c.Request.Context().Err() != nil {
		err = application.ErrUnavailable
	}
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, response.CodeRetrieved, detail)
}

func (h *Handler) Answer(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	// Authentication must precede all body reads, including malformed/oversized input.
	actor, err := actorFromClaims(c, true)
	if err != nil {
		fail(c, err)
		return
	}
	id := c.Param("quiz_id")
	if !validID(id) {
		fail(c, application.ErrInvalid)
		return
	}
	if c.Request.Context().Err() != nil {
		fail(c, application.ErrUnavailable)
		return
	}
	in, err := parseAnswer(c.Request.Body)
	if err != nil {
		fail(c, application.ErrInvalid)
		return
	}
	in.Actor, in.QuizID = actor, id
	if c.Request.Context().Err() != nil || h.service == nil {
		fail(c, application.ErrUnavailable)
		return
	}
	result, err := h.service.Evaluate(c.Request.Context(), in)
	if c.Request.Context().Err() != nil {
		err = application.ErrUnavailable
	}
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, result)
}

func actorFromClaims(c *gin.Context, required bool) (application.Actor, error) {
	claims, ok := auth.GetClaims(c)
	if !ok {
		if !required {
			return application.Actor{}, nil
		}
		return application.Actor{}, application.ErrUnauthenticated
	}
	if !validID(claims.UserID) {
		return application.Actor{}, application.ErrUnauthenticated
	}
	if _, ok := rbac.ParseRole(string(claims.Role)); !ok {
		return application.Actor{}, application.ErrUnauthenticated
	}
	// Entitlement comes only from typed verified claims, never raw headers.
	return application.Actor{UserID: claims.UserID, Role: claims.Role, PremiumUntil: claims.PremiumUntil}, nil
}

func validID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

func parseAnswer(body io.Reader) (application.Answer, error) {
	var in application.Answer
	if body == nil {
		return in, application.ErrInvalid
	}
	raw, err := io.ReadAll(io.LimitReader(body, maxAnswerBytes+1))
	if err != nil || len(raw) > maxAnswerBytes {
		return in, application.ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return in, application.ErrInvalid
	}
	seen := make(map[string]bool, 3)
	for d.More() {
		token, err = d.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] {
			return in, application.ErrInvalid
		}
		seen[key] = true
		value, err := d.Token()
		if err != nil {
			return in, application.ErrInvalid
		}
		switch key {
		case "quiz_attempt_id", "revision_id":
			id, ok := value.(string)
			if !ok || !validID(id) {
				return in, application.ErrInvalid
			}
			if key == "quiz_attempt_id" {
				in.AttemptID = id
			} else {
				in.RevisionID = id
			}
		case "selected_option":
			number, ok := value.(json.Number)
			if !ok || len(number) != 1 || number[0] < '1' || number[0] > '4' {
				return in, application.ErrInvalid
			}
			in.SelectedOption = int(number[0] - '0')
		default:
			return in, application.ErrInvalid
		}
	}
	token, err = d.Token()
	if err != nil || token != json.Delim('}') || len(seen) != 3 {
		return in, application.ErrInvalid
	}
	if _, err = d.Token(); err != io.EOF {
		return in, application.ErrInvalid
	}
	return in, nil
}

func fail(c *gin.Context, err error) {
	code, msg := response.CodeServiceUnavailable, "quiz unavailable"
	switch {
	case errors.Is(err, application.ErrInvalid):
		code, msg = response.CodeParamInvalid, "invalid quiz request"
	case errors.Is(err, application.ErrUnauthenticated):
		code, msg = response.CodeUnauthorized, "quiz authentication required"
	case errors.Is(err, application.ErrNotFound):
		code, msg = response.CodeNotFound, "quiz not found"
	case errors.Is(err, application.ErrConflict):
		code, msg = response.CodeConflict, "quiz attempt conflict"
	}
	response.Error(c, code, msg)
}
