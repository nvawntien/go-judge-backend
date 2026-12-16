package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/services/ai/internal/telemetry"
)

const askOutcomeKey = "ai_ask_outcome"

func observeAsk(c *gin.Context) {
	start := time.Now()
	outcome := "error"
	defer func() {
		telemetry.Ask(outcome, time.Since(start))
	}()
	c.Next()
	switch c.Writer.Status() {
	case http.StatusOK:
		outcome = c.GetString(askOutcomeKey)
	case http.StatusUnauthorized, http.StatusForbidden:
		outcome = "unauthorized"
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType:
		outcome = "invalid_request"
	case http.StatusTooManyRequests:
		outcome = "rate_limited"
	case http.StatusGatewayTimeout:
		outcome = "timeout"
	}
}
