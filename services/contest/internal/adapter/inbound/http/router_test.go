package http

import (
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestTrustedGatewayRejectsSpoofedForwardedIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		peer string
		want int
	}{{"198.51.100.2:1234", 403}, {"127.0.0.1:1234", 200}, {"invalid", 403}} {
		r := gin.New()
		r.Use(TrustedGateway([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}))
		r.GET("/", func(c *gin.Context) { c.Status(200) })
		request := httptest.NewRequest("GET", "/", nil)
		request.RemoteAddr = test.peer
		request.Header.Set("X-Forwarded-For", "127.0.0.1")
		request.Header.Set("X-User-ID", "a0000000-0000-4000-8000-000000000001")
		request.Header.Set("X-Role", "admin")
		recorder := httptest.NewRecorder()
		r.ServeHTTP(recorder, request)
		if recorder.Code != test.want {
			t.Fatalf("peer %s status %d", test.peer, recorder.Code)
		}
	}
}
