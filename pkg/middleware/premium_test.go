package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
)

func TestPremiumClaimContextFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name   string
		values []string
		full   bool
	}{
		{"canonical", []string{"1797033600"}, true},
		{"missing", nil, false},
		{"invalid", []string{"tomorrow"}, false},
		{"duplicate", []string{"1797033600", "1797033600"}, false},
		{"combined", []string{"1797033600,1797033600"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(NewAuthMiddleware(middlewareIATStore{}))
			r.GET("/", func(c *gin.Context) {
				claims, ok := auth.GetClaims(c)
				if !ok || claims.PremiumUntil.IsZero() == tc.full {
					t.Fatal("incorrect entitlement context")
				}
				c.Status(http.StatusNoContent)
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("X-User-ID", "fixture-user")
			req.Header.Set("X-Role", "user")
			req.Header.Set("X-Token-Iat", "101")
			for _, v := range tc.values {
				req.Header.Add("X-User-Premium-Until", v)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusNoContent {
				t.Fatalf("status %d", w.Code)
			}
		})
	}
}
