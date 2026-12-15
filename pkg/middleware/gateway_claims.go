package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"strconv"
	"time"
)

// VerifiedGatewayClaims verifies a gateway certificate before processing session headers.
func VerifiedGatewayClaims(gatewayURI string, revocations auth.LogoutAllIATStore, now func() time.Time) gin.HandlerFunc {
	authenticated := NewAuthMiddleware(revocations)
	return func(c *gin.Context) {
		trusted := false
		if c.Request.TLS != nil {
			for _, chain := range c.Request.TLS.VerifiedChains {
				if len(chain) == 0 {
					continue
				}
				for _, uri := range chain[0].URIs {
					if uri.String() == gatewayURI {
						trusted = true
					}
				}
			}
		}
		reject := func() { response.Error(c, response.CodeUnauthorized, "verified gateway identity required") }
		if !trusted {
			reject()
			return
		}
		exact := func(name string) (string, bool) {
			v := c.Request.Header.Values(name)
			return c.GetHeader(name), len(v) == 1 && v[0] != ""
		}
		id, ok := exact("X-User-ID")
		parsed, err := uuid.Parse(id)
		if !ok || err != nil || parsed.String() != id {
			reject()
			return
		}
		if _, ok = exact("X-Role"); !ok {
			reject()
			return
		}
		iatRaw, ok := exact("X-Token-Iat")
		iat, err := strconv.ParseInt(iatRaw, 10, 64)
		if !ok || err != nil || iat <= 0 || strconv.FormatInt(iat, 10) != iatRaw {
			reject()
			return
		}
		expRaw, ok := exact("X-Token-Exp")
		exp, err := strconv.ParseInt(expRaw, 10, 64)
		if !ok || err != nil || exp <= iat || exp <= now().Unix() || strconv.FormatInt(exp, 10) != expRaw {
			reject()
			return
		}
		premium := c.Request.Header.Values("X-User-Premium-Until")
		if len(premium) > 1 || (len(premium) == 1 && auth.ParsePremiumUntil(premium[0]).IsZero()) {
			reject()
			return
		}
		authenticated(c)
	}
}
