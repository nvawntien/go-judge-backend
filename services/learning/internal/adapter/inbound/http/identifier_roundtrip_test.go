package http

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBoundedIdentifiersRoundTripThroughHTTPPaths(t *testing.T) {
	for _, id := range []string{"Roadmap_1-A", strings.Repeat("R", 64)} {
		t.Run(id, func(t *testing.T) {
			svc, store := fixture()
			r := route(svc, staff("owner"))
			node := "Node_1-A"
			body := `{"id":"` + id + `","title":"Routable","track":"dsa","published":true,"nodes":[{"id":"` + node + `","title":"Node","reading":"round-trip-reading"}]}`
			status(t, send(r, "POST", "/api/v1/admin/learning/roadmaps", body), 201)
			for _, path := range []string{"/api/v1/learning/roadmaps/" + id, "/api/v1/learning/roadmaps/" + id + "/nodes/" + node, "/api/v1/admin/learning/roadmaps/" + id} {
				w := send(r, "GET", path, "")
				status(t, w, 200)
				if !strings.Contains(w.Body.String(), `"id":"`+id+`"`) && !strings.Contains(w.Body.String(), `"id":"`+node+`"`) {
					t.Fatal("persisted identifier did not round-trip")
				}
			}
			for _, bad := range []string{"bad/path", "..", "bad%2Fid", "bad id", "é", strings.Repeat("x", 65)} {
				beforeCalls, beforeWrites := store.calls, store.writes
				invalid := strings.Replace(body, `"id":"`+id+`"`, `"id":"`+bad+`"`, 1)
				status(t, send(r, "POST", "/api/v1/admin/learning/roadmaps", invalid), 400)
				if store.calls != beforeCalls || store.writes != beforeWrites {
					t.Fatal("invalid create reached authoring transaction")
				}
				invalid = strings.Replace(body, `"id":"`+node+`"`, `"id":"`+bad+`"`, 1)
				status(t, send(r, "PUT", "/api/v1/admin/learning/roadmaps/"+id, invalid), 400)
				if store.writes != beforeWrites {
					t.Fatal("invalid update attempted a write")
				}
				saved := store.roads[id]
				if saved.Nodes[0].ID != node || saved.Title != "Routable" {
					t.Fatal("invalid update changed persisted definition")
				}
			}
			w := send(r, "GET", "/api/v1/learning/roadmaps/"+id+"/nodes/"+node, "")
			status(t, w, 200)
			var response map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(response["data"]), "round-trip-reading") {
				t.Fatal("valid node became unroutable after rejected updates")
			}
		})
	}
}
