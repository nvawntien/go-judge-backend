package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"go-judge-system/services/ai/internal/assistant"
)

const (
	bodyLimit     = 4 << 10
	maxInflight   = 16
	requestBudget = 25 * time.Second
	// Limits are per user per replica.
	RateLimit  = 10
	RateWindow = time.Minute
)

// Access tokens are base64url segments joined by dots.
var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]+$`)

const maxTokenLength = 8192

func validToken(token string) bool {
	return len(token) <= maxTokenLength && tokenPattern.MatchString(token)
}

type handler struct {
	asker    Asker
	limiter  *assistant.Limiter
	inflight chan struct{}
}

type askRequest struct {
	Question string `json:"question"`
}

func (h *handler) ask(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	claims, ok := auth.GetClaims(c)
	if !ok || strings.TrimSpace(claims.UserID) == "" {
		response.HandleError(c, response.NewAppError(response.CodeUnauthorized, "authentication required", nil))
		return
	}
	cred, ok := credential(c.Request)
	if !ok {
		response.HandleError(c, response.NewAppError(response.CodeUnauthorized, "authentication required", nil))
		return
	}
	question, appErr := decode(c)
	if appErr != nil {
		response.HandleError(c, appErr)
		return
	}
	if wait, allowed := h.limiter.Allow(claims.UserID); !allowed {
		response.HandleError(c, response.NewRateLimitError("assistant rate limit exceeded", wait))
		return
	}
	select {
	case h.inflight <- struct{}{}:
		defer func() { <-h.inflight }()
	default:
		response.HandleError(c, response.NewRateLimitError("assistant is busy", time.Second))
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestBudget)
	defer cancel()
	result, err := h.asker.Ask(ctx, cred, question)
	switch {
	case err == nil:
		c.Set(askOutcomeKey, string(result.Status))
		response.Success(c, response.CodeSuccess, result)
	case errors.Is(err, assistant.ErrUnauthorized):
		response.HandleError(c, response.NewAppError(response.CodeUnauthorized, "authentication required", err))
	case errors.Is(err, context.DeadlineExceeded):
		response.HandleError(c, response.NewAppError(response.CodeGatewayTimeout, "assistant timed out", err))
	default:
		response.HandleError(c, response.NewAppError(response.CodeServiceUnavailable, "assistant unavailable", err))
	}
}

// credential selects exactly one forwardable credential. Envoy has already
// rejected ambiguous requests; this stays strict for direct calls.
func credential(r *http.Request) (assistant.Credential, bool) {
	authorization := r.Header.Values("Authorization")
	switch len(authorization) {
	case 1:
		token, found := strings.CutPrefix(authorization[0], "Bearer ")
		if !found || !validToken(token) || len(r.CookiesNamed("access_token")) > 0 {
			return assistant.Credential{}, false
		}
		return assistant.Credential{Header: "Authorization", Value: "Bearer " + token}, true
	case 0:
		cookies := r.CookiesNamed("access_token")
		if len(cookies) != 1 || !validToken(cookies[0].Value) {
			return assistant.Credential{}, false
		}
		return assistant.Credential{Header: "Cookie", Value: "access_token=" + cookies[0].Value}, true
	}
	return assistant.Credential{}, false
}

func decode(c *gin.Context) (string, *response.AppError) {
	bad := func(msg string) *response.AppError { return response.NewAppError(response.CodeBadRequest, msg, nil) }
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" {
		return "", bad("application/json required")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, bodyLimit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return "", response.NewAppError(response.CodePayloadTooLarge, "request body too large", nil)
		}
		return "", bad("invalid JSON body")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var req askRequest
	if dec.Decode(&req) != nil {
		return "", bad("invalid JSON body")
	}
	if _, err := dec.Token(); err != io.EOF {
		return "", bad("invalid JSON body")
	}
	question, err := assistant.NormalizeQuestion(req.Question)
	if err != nil {
		return "", bad("question must be 3 to 500 printable characters")
	}
	return question, nil
}
