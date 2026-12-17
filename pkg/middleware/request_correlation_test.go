package middleware

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/requestctx"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPCorrelationEdgeCases(t *testing.T) {
	const id = "15280576-2b3c-4d5e-8f90-123456789abc"
	for _, values := range [][]string{nil, {id}, {"bad"}, {strings.Repeat("x", 4096)}, {id, id}, {strings.ToUpper(id)}, {id + "," + id}} {
		router := gin.New()
		router.Use(NewRequestMetadataMiddleware())
		router.GET("/", func(c *gin.Context) {
			got, source := requestctx.Correlation(c.Request.Context())
			if !requestctx.ValidCorrelation(got) {
				t.Errorf("invalid id %q", got)
			}
			if len(values) == 1 && values[0] == id {
				if got != id || source != "gateway" {
					t.Error(got, source)
				}
			} else if source != "internal_generated" {
				t.Error(source)
			}
			if _, exists := auth.GetClaims(c); exists {
				t.Error("diagnostics granted identity")
			}
		})
		req := httptest.NewRequest("GET", "/", nil)
		req.Header["X-Request-Id"] = values
		router.ServeHTTP(httptest.NewRecorder(), req)
	}
}
