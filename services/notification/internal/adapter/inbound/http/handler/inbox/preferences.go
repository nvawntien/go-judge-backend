package inbox

import (
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	usecase "go-judge-system/services/notification/internal/application/usecase/inbox"
	"go-judge-system/services/notification/internal/domain/entity"
	"io"
	"mime"
	"net/http"
)

type PreferencesHandler struct {
	Service usecase.Preferences
	Resolve VerifierResolver
}

func (h *PreferencesHandler) Handle(c *gin.Context) {
	a, ok := prepareRequest(c, h.Service.Store != nil, h.Resolve)
	if !ok || !rejectAnyQuery(c) {
		return
	}
	var next *entity.CommunityPreferences
	if c.Request.Method == http.MethodPatch {
		next = parsePreferences(c.Request)
		if next == nil {
			handleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", nil))
			return
		}
	} else if !rejectNonEmptyBody(c) {
		return
	}
	p, err := h.Service.Apply(c.Request.Context(), a, next)
	if err != nil {
		handleError(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, gin.H{"followers": p.Followers, "discussions": p.Discussions, "publications": p.Publications})
}
func parsePreferences(r *http.Request) *entity.CommunityPreferences {
	t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || t != "application/json" || r.Body == nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 1025))
	if err != nil || len(data) > 1024 {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	p := new(entity.CommunityPreferences)
	fields := map[string]*bool{"followers": &p.Followers, "discussions": &p.Discussions, "publications": &p.Publications}
	for d.More() {
		name, err := d.Token()
		key, ok := name.(string)
		if err != nil || !ok || fields[key] == nil {
			return nil
		}
		v, err := d.Token()
		b, ok := v.(bool)
		if err != nil || !ok {
			return nil
		}
		*fields[key] = b
		delete(fields, key)
	}
	if tok, err := d.Token(); len(fields) != 0 || err != nil || tok != json.Delim('}') {
		return nil
	}
	if _, err := d.Token(); err != io.EOF {
		return nil
	}
	return p
}
