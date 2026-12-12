package realtime

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// GinStream keeps Gin's response accounting while exposing the actual transport
// to ResponseController. Gin's Flush method cannot report transport flush errors.
func GinStream(handler http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		handler.ServeHTTP(ginStreamWriter{ResponseWriter: c.Writer}, c.Request)
	}
}

type ginStreamWriter struct {
	http.ResponseWriter
}

func (w ginStreamWriter) Unwrap() http.ResponseWriter {
	if writer, ok := w.ResponseWriter.(interface{ Unwrap() http.ResponseWriter }); ok {
		return writer.Unwrap()
	}
	return nil
}
