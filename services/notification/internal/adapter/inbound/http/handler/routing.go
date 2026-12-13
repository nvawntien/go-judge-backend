package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// RoutingFallback preserves the former HTTP transports' method responses and
// the existing Inbox redirects. Ticket/SSE trailing slashes remain unmatched;
// enabling Gin's global slash redirects would introduce new admission aliases.
func RoutingFallback(c *gin.Context) {
	path, method := c.Request.URL.Path, c.Request.Method
	switch path {
	case "/api/v1/notifications/events/ticket":
		if method != http.MethodPost {
			c.Header("Allow", http.MethodPost)
			http.Error(c.Writer, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
		return
	case "/events/notifications":
		if method != http.MethodGet {
			c.Header("Allow", http.MethodGet)
			c.Status(http.StatusMethodNotAllowed)
			c.Writer.WriteHeaderNow()
		}
		return
	}
	if !strings.HasSuffix(path, "/") {
		return
	}
	target := strings.TrimSuffix(path, "/")
	redirect := method == http.MethodGet &&
		(target == "/api/v1/notifications" || target == "/api/v1/notifications/unread-count")
	if method == http.MethodPatch && strings.HasPrefix(target, "/api/v1/notifications/") {
		id, suffix, _ := strings.Cut(strings.TrimPrefix(target, "/api/v1/notifications/"), "/")
		redirect = id != "" && suffix == "read"
	}
	if redirect {
		if c.Request.URL.RawQuery != "" {
			target += "?" + c.Request.URL.RawQuery
		}
		status := http.StatusMovedPermanently
		if method != http.MethodGet {
			status = http.StatusTemporaryRedirect
		}
		http.Redirect(c.Writer, c.Request, target, status)
	}
}
