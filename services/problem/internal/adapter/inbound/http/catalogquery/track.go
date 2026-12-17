// Package catalogquery validates raw catalog query syntax before Gin binds filters.
package catalogquery

import (
	"net/url"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/response"
)

// Validate rejects partially parsed queries: URL.Query would silently discard
// malformed pairs and could turn a supplied track into an omitted filter.
func Validate(c *gin.Context) bool {
	values, err := url.ParseQuery(c.Request.URL.RawQuery)
	valid := err == nil
	if tracks, present := values["track"]; present {
		valid = valid && len(tracks) == 1
		if len(tracks) == 1 {
			_, supported := contenttrack.Parse(tracks[0])
			valid = valid && supported
		}
	}
	if !valid {
		response.HandleError(c, response.NewAppError(response.CodeBadRequest, "invalid catalog query", nil))
	}
	return valid
}
