package inbox

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCommunityPreferenceContract(t *testing.T) {
	const fields = `"followers":true,"discussions":false,"publications":true`
	for _, body := range []string{"{" + fields + "}", "{}", "{" + fields + `,"followers":true}`, "{" + fields + `,"owner":"other"}`, "{" + fields + "}{}", strings.Replace("{"+fields+"}", "false", "null", 1)} {
		r := httptest.NewRequest("PATCH", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		p := parsePreferences(r)
		if body == "{"+fields+"}" {
			if p == nil || !p.Followers || p.Discussions || !p.Publications {
				t.Fatal("preference decode")
			}
		} else if p != nil {
			t.Fatal("invalid preferences accepted")
		}
	}
}
