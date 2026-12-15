package http

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/services/contest/internal/application"
)

func TestOwningOpenAPIExactlyMatchesRegisteredCoreRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	raw, err := os.ReadFile("../../../../../../docs/architecture/contracts/openapi/contest.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract map[string]any
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	if contract["openapi"] != "3.1.0" {
		t.Fatal("unexpected OpenAPI version")
	}
	paths, ok := contract["paths"].(map[string]any)
	if !ok {
		t.Fatal("missing owning paths")
	}
	expected := map[string]bool{}
	for path, rawMethods := range paths {
		for method := range rawMethods.(map[string]any) {
			switch method {
			case "get", "post", "patch", "put", "delete", "head", "options":
				expected[strings.ToUpper(method)+" "+path] = true
			default:
				t.Fatalf("unhandled path field %s %s", method, path)
			}
		}
	}
	actual := map[string]bool{}
	if len(NewRouter(Services{}, nil, nil).Routes()) != 14 {
		t.Fatal("unexpected default routes")
	}
	for _, route := range NewRouter(Services{Focus: &application.Focus{}}, nil, nil).Routes() {
		segments := strings.Split(route.Path, "/")
		for i, segment := range segments {
			if strings.HasPrefix(segment, ":") {
				segments[i] = "{" + strings.TrimPrefix(segment, ":") + "}"
			}
		}
		key := route.Method + " " + strings.Join(segments, "/")
		actual[key] = true
		if !expected[key] {
			t.Errorf("registered route absent from owning OpenAPI: %s", key)
		}
	}
	for key := range expected {
		if !actual[key] {
			t.Errorf("OpenAPI advertises unregistered operation: %s", key)
		}
	}
	// Includes three rating reads. Private RPCs are excluded.
	if len(actual) != 16 || len(expected) != 16 {
		t.Fatalf("unexpected core route count actual%d expected%d", len(actual), len(expected))
	}
	var checkRefs func(any)
	checkRefs = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if rawRef, exists := v["$ref"]; exists {
				ref, ok := rawRef.(string)
				if !ok || !strings.HasPrefix(ref, "#/") {
					t.Fatalf("non-owning reference %v", rawRef)
				}
				var current any = contract
				for _, segment := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
					object, ok := current.(map[string]any)
					if !ok {
						t.Fatalf("bad reference %s", ref)
					}
					current, ok = object[segment]
					if !ok {
						t.Fatalf("unresolved reference %s", ref)
					}
				}
			}
			for _, child := range v {
				checkRefs(child)
			}
		case []any:
			for _, child := range v {
				checkRefs(child)
			}
		}
	}
	checkRefs(contract)
}
