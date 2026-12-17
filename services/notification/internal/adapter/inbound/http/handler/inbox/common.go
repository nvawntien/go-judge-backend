// Package inbox implements isolated HTTP REST handlers for Notification inbox endpoints.
package inbox

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/notification/internal/adapter/inbound/http/trust"
	usecase "go-judge-system/services/notification/internal/application/usecase/inbox"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
)

// VerifierResolver constructs the request-scoped ingress verifier for an HTTP request.
type VerifierResolver func(*http.Request) trust.IngressVerifier

func handleNilHandler(c *gin.Context) {
	if c == nil || c.Request == nil {
		return
	}
	c.Header("Cache-Control", "no-store")
	handleError(c, domain.ErrUnavailable)
}

func prepareRequest(c *gin.Context, hasUseCase bool, resolve VerifierResolver) (auth.Actor, bool) {
	actor, ok := authenticateRequest(c, resolve)
	if !ok {
		return auth.Actor{}, false
	}
	if !hasUseCase {
		handleError(c, domain.ErrUnavailable)
		return auth.Actor{}, false
	}
	return actor, true
}

func authenticateRequest(c *gin.Context, resolve VerifierResolver) (auth.Actor, bool) {
	if c == nil || c.Request == nil {
		return auth.Actor{}, false
	}
	c.Header("Cache-Control", "no-store")
	if resolve == nil {
		handleError(c, domain.ErrUnauthenticated)
		return auth.Actor{}, false
	}
	actor, err := resolveActor(c.Request.Context(), resolve(c.Request))
	if err != nil {
		handleError(c, err)
		return auth.Actor{}, false
	}
	return actor, true
}

func resolveActor(ctx context.Context, v trust.IngressVerifier) (auth.Actor, error) {
	if v == nil {
		return auth.Actor{}, domain.ErrUnauthenticated
	}
	id, err := v.Verify(ctx)
	if err != nil {
		if errors.Is(err, domain.ErrForbidden) || errors.Is(err, domain.ErrUnavailable) || errors.Is(err, domain.ErrUnauthenticated) {
			return auth.Actor{}, err
		}
		return auth.Actor{}, domain.ErrUnauthenticated
	}
	id.Actor.TrustedIngress = true
	return id.Actor, nil
}

func rejectNonEmptyBody(c *gin.Context) bool {
	if c.Request.ContentLength > 0 {
		handleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", nil))
		return false
	}
	if c.Request.Body != nil {
		raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 1))
		if err != nil || len(raw) > 0 {
			handleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", err))
			return false
		}
	}
	return true
}

func rejectAnyQuery(c *gin.Context) bool {
	if c.Request.URL != nil && c.Request.URL.RawQuery != "" {
		handleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", nil))
		return false
	}
	return true
}

func handleError(c *gin.Context, err error) {
	var appErr *response.AppError
	if errors.As(err, &appErr) {
		response.HandleError(c, appErr)
		return
	}

	switch {
	case errors.Is(err, usecase.ErrInvalidPagination):
		response.HandleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", err))
	case errors.Is(err, usecase.ErrInvalidMarkRead):
		response.HandleError(c, response.NewAppError(response.CodeParamInvalid, "invalid request payload", err))
	case errors.Is(err, usecase.ErrInvalidNotificationID):
		response.HandleError(c, response.NewAppError(response.CodeInvalidID, "invalid notification id", err))
	case errors.Is(err, domain.ErrUnauthenticated):
		response.HandleError(c, response.NewAppError(response.CodeUnauthorized, "authentication required", err))
	case errors.Is(err, domain.ErrForbidden):
		response.HandleError(c, response.NewAppError(response.CodeForbidden, "forbidden", err))
	case errors.Is(err, domain.ErrNotFound):
		response.HandleError(c, response.NewAppError(response.CodeNotFound, "notification not found", err))
	case errors.Is(err, domain.ErrUnavailable):
		response.HandleError(c, response.NewAppError(response.CodeServiceUnavailable, "temporarily unavailable", err))
	default:
		response.HandleError(c, response.NewAppError(response.CodeInternalServer, "internal error", err))
	}
}
