package common

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/learning/internal/domain"
	"io"
	"mime"
	stdhttp "net/http"
)

const bodyLimit = 1 << 20

// MapError maps domain and request errors without exposing internal error data.
func MapError(ctx context.Context, err error) error {
	if contextErr := ctx.Err(); contextErr != nil {
		err = contextErr
	}
	if err == nil {
		return nil
	}
	code, message := response.CodeInternalServer, "learning request failed"
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		code, message = response.CodeGatewayTimeout, "learning request timed out"
	case errors.Is(err, context.Canceled):
		code, message = response.CodeServiceUnavailable, "learning request unavailable"
	case errors.Is(err, domain.ErrInvalid):
		code, message = response.CodeBadRequest, "invalid learning request"
	case errors.Is(err, domain.ErrNotFound):
		code, message = response.CodeNotFound, "learning content not found"
	case errors.Is(err, domain.ErrForbidden):
		code, message = response.CodeForbidden, "operation forbidden"
	case errors.Is(err, domain.ErrLocked), errors.Is(err, domain.ErrConflict):
		code, message = response.CodeConflict, "learning operation conflicts with current state"
	}
	return response.NewAppError(code, message, nil)
}

// Decode deliberately replaces ShouldBindJSON/HandleWithClaims: R02 requires
// exact-case keys, duplicate/null rejection, one object and the 1 MiB bound.
func Decode(c *gin.Context, dst any) bool {
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" {
		response.HandleError(c, response.NewAppError(response.CodeBadRequest, "application/json required", nil))
		return false
	}
	raw, err := io.ReadAll(stdhttp.MaxBytesReader(c.Writer, c.Request.Body, bodyLimit))
	if err != nil {
		var tooLarge *stdhttp.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.HandleError(c, response.NewAppError(response.CodePayloadTooLarge, "request body exceeds 1 MiB", nil))
		} else {
			response.HandleError(c, response.NewAppError(response.CodeBadRequest, "invalid JSON body", nil))
		}
		return false
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		response.HandleError(c, response.NewAppError(response.CodeBadRequest, "JSON object required", nil))
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(dst); err == nil {
		var extra any
		err = dec.Decode(&extra)
		if err == io.EOF {
			return true
		}
	}
	response.HandleError(c, response.NewAppError(response.CodeBadRequest, "invalid JSON body", nil))
	return false
}
