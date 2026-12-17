package middleware

import (
	"errors"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/response"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func UnifiedLogger(base *zap.Logger, registries ...*metrics.Registry) gin.HandlerFunc {
	var registry *metrics.Registry
	if len(registries) > 0 {
		registry = registries[0]
	}
	return func(c *gin.Context) {
		started := time.Now()
		request := registry.BeginHTTP()
		defer request.Balance()
		response.OnStreamEstablished(c, request.EstablishStream)
		c.Next()
		status := c.Writer.Status()
		// Gin writes its default 404/405 body after middleware returns. Complete
		// that same fallback here so the record observes actual bytes written.
		if c.FullPath() == "" && !c.Writer.Written() {
			switch status {
			case 404:
				c.Writer.Header()["Content-Type"] = []string{gin.MIMEPlain}
				_, _ = c.Writer.WriteString("404 page not found")
			case 405:
				c.Writer.Header()["Content-Type"] = []string{gin.MIMEPlain}
				_, _ = c.Writer.WriteString("405 method not allowed")
			}
		}
		metadata := response.Metadata(c)
		metricOutcome, _, _ := classifyCompletion(c, status, metadata)
		streamOutcome := metadata.StreamOutcome
		if metadata.Panicked {
			streamOutcome = "panic"
		}
		request.Finish(c.FullPath(), c.Request.Method, status, metricOutcome, streamOutcome, time.Since(started))
		if c.FullPath() == "/health" && status < 400 && !metadata.Panicked {
			return
		}
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		outcome, level, errorType := classifyCompletion(c, status, metadata)
		event, message := "http.request.completed", "HTTP request completed"
		if metadata.Stream {
			event, message = "sse.connection.closed", "Stream connection closed"
			outcome = metadata.StreamOutcome
			if outcome == "" {
				outcome = "shutdown"
			}
			if outcome == "write_failed" {
				level, errorType = zap.WarnLevel, "stream_write"
			}
			if metadata.Panicked {
				outcome = "panic"
			}
		}
		size := c.Writer.Size()
		if size < 0 {
			size = 0
		}
		fields := []zap.Field{
			zap.String("event", event), zap.String("http_method", boundedMethod(c.Request.Method)),
			zap.String("http_route", route), zap.Int("http_status", status),
			zap.Float64("duration_ms", float64(time.Since(started))/float64(time.Millisecond)),
			zap.Int("response_bytes", size), zap.String("outcome", outcome),
		}
		if metadata.AppCode != 0 {
			fields = append(fields, zap.Int("app_code", metadata.AppCode))
		}
		if errorType != "" {
			fields = append(fields, zap.String("error_type", errorType))
		}
		if metadata.Panicked {
			fields = append(fields, zap.String("error_code", "panic"))
		} else if metadata.AppCode != 0 && outcome != "success" {
			fields = append(fields, zap.String("error_code", strconv.Itoa(metadata.AppCode)))
		}
		logger.FromContext(c.Request.Context(), base).Log(level, message, fields...)
	}
}

func classifyCompletion(c *gin.Context, status int, metadata *response.ResponseMetadata) (string, zapcore.Level, string) {
	if metadata.Panicked {
		return "panic", zap.ErrorLevel, "panic"
	}
	// Raw errors are classified by type only. Their values never enter logs.
	for _, ginError := range c.Errors {
		var appError *response.AppError
		if !errors.As(ginError.Err, &appError) {
			return "platform_failure", zap.ErrorLevel, "unclassified"
		}
	}
	if metadata.AppCode >= 50000 || status >= 500 {
		return "platform_failure", zap.ErrorLevel, "application"
	}
	if status == 429 {
		return "throttled", zap.WarnLevel, "rate_limit"
	}
	if status >= 400 {
		return "rejected", zap.InfoLevel, "client"
	}
	return "success", zap.InfoLevel, ""
}

func boundedMethod(value string) string {
	switch value {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "CONNECT", "TRACE":
		return value
	default:
		return "unknown"
	}
}

func Recovery(_ *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if value := recover(); value != nil {
				response.Metadata(c).Panicked = true
				if !c.Writer.Written() {
					response.Error(c, response.CodeInternalServer, "internal server error")
				}
				c.Abort()
			}
		}()
		c.Next()
	}
}
