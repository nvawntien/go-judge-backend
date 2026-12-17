package http

import (
	"context"
	"net"
	"net/netip"
	"time"

	"github.com/gin-gonic/gin"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/contest/internal/domain"
)

const requestTimeout = 10 * time.Second

func boundRequest(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()

	c.Request = c.Request.WithContext(ctx)
	c.Next()
}

func requireSchema(ready func(context.Context) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ready == nil || ready(c.Request.Context()) != nil {
			response.Error(c, response.CodeServiceUnavailable, "contest schema unavailable")
			return
		}
		c.Next()
	}
}

func requireProtectedAccess(ready bool, authenticate gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !ready || authenticate == nil {
			response.Error(c, response.CodeServiceUnavailable, "contest authenticated access unavailable")
			return
		}
		authenticate(c)
	}
}

func requireCanonicalClaims(c *gin.Context) {
	claims, ok := auth.GetClaims(c)
	if !ok || !domain.IsCanonicalUUID(claims.UserID) {
		response.Error(c, response.CodeUnauthorized, "trusted session required")
		return
	}
	c.Next()
}

func requireAdmin(c *gin.Context) {
	claims, _ := auth.GetClaims(c)
	if claims.Role != rbac.RoleAdmin {
		response.Error(c, response.CodeForbidden, "admin required")
		return
	}
	c.Next()
}

// TrustedGateway trusts only the actual peer address.
func TrustedGateway(prefixes []netip.Prefix) gin.HandlerFunc {
	return func(c *gin.Context) {
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		address, parseErr := netip.ParseAddr(host)
		if err != nil || parseErr != nil {
			response.Error(c, response.CodeForbidden, "trusted gateway required")
			return
		}
		for _, prefix := range prefixes {
			if prefix.Contains(address.Unmap()) {
				return
			}
		}
		response.Error(c, response.CodeForbidden, "trusted gateway required")
	}
}
