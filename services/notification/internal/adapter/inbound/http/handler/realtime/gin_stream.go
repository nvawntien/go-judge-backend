package realtime

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
)

// GinStream keeps Gin's response accounting while exposing the actual transport
// to ResponseController. Gin's Flush method cannot report transport flush errors.
func GinStream(handler http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		handler.ServeHTTP(ginStreamWriter{ResponseWriter: c.Writer, context: c}, c.Request)
	}
}

type ginStreamWriter struct {
	http.ResponseWriter
	context *gin.Context
}

func (w ginStreamWriter) recordClose(writeFailed bool) {
	metadata := response.Metadata(w.context)
	metadata.Stream = true
	switch {
	case writeFailed:
		metadata.StreamOutcome = "write_failed"
	case w.context.Request.Context().Err() != nil:
		metadata.StreamOutcome = "cancelled"
	default:
		metadata.StreamOutcome = "shutdown"
	}
}

func (w ginStreamWriter) Unwrap() http.ResponseWriter {
	if writer, ok := w.ResponseWriter.(interface{ Unwrap() http.ResponseWriter }); ok {
		return writer.Unwrap()
	}
	return nil
}
