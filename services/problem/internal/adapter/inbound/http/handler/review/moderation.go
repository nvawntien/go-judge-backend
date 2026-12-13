package review

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// ModerationService is the existing owning application, not a second workflow.
type ModerationService interface {
	Claim(context.Context, community.Actor, string, string) (reviewlifecycle.Outcome, error)
	Decide(context.Context, community.Actor, string, string, reviewlifecycle.Decision) (reviewlifecycle.Outcome, error)
}

var _ ModerationService = (*community.Moderation)(nil)

type ModerationHandler struct{ service ModerationService }

func NewModerationHandler(service ModerationService) *ModerationHandler {
	return &ModerationHandler{service: service}
}

const maxModerationBody = 16 * 1024

type moderationInput struct {
	commandID string
	decision  reviewlifecycle.Decision
}

func (h *ModerationHandler) Claim(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	actor, err := moderationActor(c)
	if err != nil {
		moderationFailure(c, err)
		return
	}
	reviewID := c.Param("review_id")
	if !moderationUUID(reviewID) {
		moderationFailure(c, reviewlifecycle.ErrInvalid)
		return
	}
	if h == nil || h.service == nil || c.Request.Context().Err() != nil {
		moderationFailure(c, reviewlifecycle.ErrUnavailable)
		return
	}
	in, err := parseModerationInput(c.Request.Body, false)
	if c.Request.Context().Err() != nil {
		moderationFailure(c, reviewlifecycle.ErrUnavailable)
		return
	}
	if err != nil {
		moderationFailure(c, err)
		return
	}
	result, err := h.service.Claim(c.Request.Context(), actor, in.commandID, reviewID)
	if c.Request.Context().Err() != nil {
		err = reviewlifecycle.ErrCommitUncertain
	}
	if err != nil {
		moderationFailure(c, err)
		return
	}
	if result.ID != reviewID {
		moderationFailure(c, reviewlifecycle.ErrCommitUncertain)
		return
	}
	response.Success(c, response.CodeSuccess, struct {
		ReviewID string `json:"review_id"`
	}{result.ID})
}
func (h *ModerationHandler) Decide(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	actor, err := moderationActor(c)
	if err != nil {
		moderationFailure(c, err)
		return
	}
	reviewID := c.Param("review_id")
	if !moderationUUID(reviewID) {
		moderationFailure(c, reviewlifecycle.ErrInvalid)
		return
	}
	if h == nil || h.service == nil || c.Request.Context().Err() != nil {
		moderationFailure(c, reviewlifecycle.ErrUnavailable)
		return
	}
	in, err := parseModerationInput(c.Request.Body, true)
	if c.Request.Context().Err() != nil {
		moderationFailure(c, reviewlifecycle.ErrUnavailable)
		return
	}
	if err != nil {
		moderationFailure(c, err)
		return
	}
	result, err := h.service.Decide(c.Request.Context(), actor, in.commandID, reviewID, in.decision)
	if c.Request.Context().Err() != nil {
		err = reviewlifecycle.ErrCommitUncertain
	}
	if err != nil {
		moderationFailure(c, err)
		return
	}
	if result.ID != in.decision.ID {
		moderationFailure(c, reviewlifecycle.ErrCommitUncertain)
		return
	}
	response.Success(c, response.CodeSuccess, struct {
		ReviewID   string `json:"review_id"`
		DecisionID string `json:"decision_id"`
	}{reviewID, result.ID})
}
func moderationActor(c *gin.Context) (community.Actor, error) {
	claims, ok := auth.GetClaims(c)
	if !ok || !moderationUUID(claims.UserID) {
		return community.Actor{}, domain.ErrActorUnauthenticated
	}
	if _, ok = rbac.ParseRole(string(claims.Role)); !ok {
		return community.Actor{}, domain.ErrActorUnauthenticated
	}
	if !claims.Role.AtLeast(rbac.RoleModerator) {
		return community.Actor{}, domain.ErrPermissionDenied
	}
	return community.Actor{ID: claims.UserID, Role: claims.Role, PremiumUntil: claims.PremiumUntil}, nil
}
func moderationUUID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

func parseModerationInput(body io.Reader, decision bool) (moderationInput, error) {
	var in moderationInput
	invalid := func() (moderationInput, error) { return moderationInput{}, reviewlifecycle.ErrInvalid }
	if body == nil {
		return invalid()
	}
	raw, err := io.ReadAll(io.LimitReader(body, maxModerationBody+1))
	if err != nil || len(raw) > maxModerationBody || !utf8.Valid(raw) {
		return invalid()
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return invalid()
	}
	seen := make(map[string]bool, 6)
	for decoder.More() {
		token, err = decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] || (!decision && key != "command_id") {
			return invalid()
		}
		seen[key] = true
		token, err = decoder.Token()
		if err != nil {
			return invalid()
		}
		if token == nil && (key == "reason" || key == "comment") {
			continue
		}
		value, ok := token.(string)
		if !ok {
			return invalid()
		}
		switch key {
		case "command_id":
			in.commandID = value
		case "decision_id":
			in.decision.ID = value
		case "decision":
			in.decision.Type = value
		case "reason_category":
			in.decision.Category = value
		case "reason":
			in.decision.Reason = &value
		case "comment":
			in.decision.Comment = &value
		default:
			return invalid()
		}
	}
	token, err = decoder.Token()
	if err != nil || token != json.Delim('}') || !moderationUUID(in.commandID) {
		return invalid()
	}
	if _, err = decoder.Token(); err != io.EOF {
		return invalid()
	}
	if decision && in.decision.Validate() != nil {
		return invalid()
	}
	return in, nil
}
func moderationFailure(c *gin.Context, err error) {
	code, message := response.CodeServiceUnavailable, "moderation unavailable; retry the same command"
	switch {
	case errors.Is(err, domain.ErrActorUnauthenticated):
		code, message = response.CodeUnauthorized, "staff authentication required"
	case errors.Is(err, domain.ErrPermissionDenied):
		code, message = response.CodeForbidden, "moderation forbidden"
	case errors.Is(err, reviewlifecycle.ErrInvalid):
		code, message = response.CodeParamInvalid, "invalid moderation command"
	case errors.Is(err, domain.ErrProblemNotFound):
		code, message = response.CodeNotFound, "review not found"
	case errors.Is(err, reviewlifecycle.ErrConflict):
		code, message = response.CodeConflict, "review command changed"
	}
	response.Error(c, code, message)
}
