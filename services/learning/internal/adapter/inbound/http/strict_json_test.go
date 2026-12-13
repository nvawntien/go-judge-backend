package http

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"go-judge-system/services/learning/internal/domain"
)

// Keep every variant otherwise valid so domain validation cannot mask a decoder failure.
const validDefinitionJSON = `{"id":"draft","title":"Updated","track":"dsa","published":true,"nodes":[{"id":"a","title":"A","prerequisites":[],"reading":"Read","practice":[{"kind":"quiz","id":"q"}],"resources":[{"title":"Reference","url":"https://example.org"}]}]}`

func TestStrictJSONDefinitionsRejectBeforeTransaction(t *testing.T) {
	objects := []string{
		validDefinitionJSON,
		`{"id":"a","title":"A","prerequisites":[],"reading":"Read","practice":[{"kind":"quiz","id":"q"}],"resources":[{"title":"Reference","url":"https://example.org"}]}`,
		`{"kind":"quiz","id":"q"}`,
		`{"title":"Reference","url":"https://example.org"}`,
	}
	for depth, object := range objects {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(object), &fields); err != nil {
			t.Fatal(err)
		}
		for key, value := range fields {
			field := `"` + key + `":` + string(value)
			for name, replacement := range map[string]string{
				"case":      `"` + strings.ToUpper(key) + `":` + string(value),
				"duplicate": field + `,` + field,
				"null":      `"` + key + `":null`,
			} {
				t.Run([]string{"definition", "node", "practice", "resource"}[depth]+"/"+key+"/"+name, func(t *testing.T) {
					changed := strings.Replace(object, field, replacement, 1)
					body := strings.Replace(validDefinitionJSON, object, changed, 1)
					assertRejectedWithoutStateChange(t, "PUT", "/api/v1/admin/learning/roadmaps/draft", body)
					assertRejectedWithoutStateChange(t, "POST", "/api/v1/admin/learning/roadmaps", body)
				})
			}
		}
	}
	for _, body := range []string{
		strings.Replace(validDefinitionJSON, `"id":"draft"`, `"id":""`, 1),
		strings.Replace(validDefinitionJSON, `"id":"draft"`, `"id":"other"`, 1),
		strings.Replace(validDefinitionJSON, `"prerequisites":[]`, `"prerequisites":[null]`, 1),
		strings.Replace(validDefinitionJSON, objects[1], `null`, 1),
		strings.Replace(validDefinitionJSON, objects[2], `null`, 1),
		strings.Replace(validDefinitionJSON, objects[3], `null`, 1),
		strings.Replace(validDefinitionJSON, `"published":true`, `"published":false,"publ\u0069shed":true`, 1),
		strings.Replace(validDefinitionJSON, `"published":true`, `"published":false,"published":true`, 1),
		strings.Replace(validDefinitionJSON, `"published":true`, `"published":true,"published":false`, 1),
		validDefinitionJSON + ` {}`,
	} {
		assertRejectedWithoutStateChange(t, "PUT", "/api/v1/admin/learning/roadmaps/draft", body)
	}
}

func assertRejectedWithoutStateChange(t *testing.T, method, path, body string) {
	t.Helper()
	svc, store := fixture()
	store.progress[progressKey{"owner", "draft"}] = domain.Progress{Followed: true, ReadingDone: map[string]bool{"a": true}}
	roads := make(map[string]domain.Roadmap)
	for id, road := range store.roads {
		roads[id] = road.Clone()
	}
	progress := make(map[progressKey]domain.Progress)
	for key, state := range store.progress {
		progress[key] = state.Clone()
	}
	w := send(route(svc, staff("owner")), method, path, body)
	status(t, w, 400)
	noPrivate(t, w)
	if store.calls != 0 || store.writes != 0 || !reflect.DeepEqual(roads, store.roads) || !reflect.DeepEqual(progress, store.progress) {
		t.Fatalf("invalid JSON touched transaction/definitions/progress: calls=%d writes=%d body=%s", store.calls, store.writes, body)
	}
}

func TestStrictJSONFollowRejectsBeforeTransaction(t *testing.T) {
	for _, body := range []string{
		`{Followed:true}`, `{"Followed":true}`, `{"FOLLOWED":true}`, `{"followed":true,"followed":false}`,
		`{"followed":false,"followed":true}`, `{"followed":true,"followed":true}`,
		`{"followed":null}`, `{"followed":true,"Followed":false}`,
		`{"followed":true,"foll\u006fwed":false}`, `{}`, `{"followed":true} null`,
	} {
		assertRejectedWithoutStateChange(t, "PUT", "/api/v1/me/learning/roadmaps/dsa/follow", body)
	}
}

func TestStrictJSONUpdateAllowsOmittedOrMatchingID(t *testing.T) {
	for _, body := range []string{validDefinitionJSON, strings.Replace(validDefinitionJSON, `"id":"draft",`, "", 1)} {
		svc, store := fixture()
		status(t, send(route(svc, staff("owner")), "PUT", "/api/v1/admin/learning/roadmaps/draft", body), 200)
		if store.calls != 1 || store.writes != 1 || !store.roads["draft"].Published || store.roads["draft"].Title != "Updated" {
			t.Fatal("valid update failed")
		}
	}
}

func TestStrictJSONReadingRejectsBeforeTransaction(t *testing.T) {
	for _, body := range []string{`null`, `{"reading_done":null}`, `{"ReadingDone":true}`, `{"reading_done":true,"reading_done":false}`, `{} {}`} {
		assertRejectedWithoutStateChange(t, "POST", "/api/v1/me/learning/roadmaps/dsa/nodes/a/reading", body)
	}
}
