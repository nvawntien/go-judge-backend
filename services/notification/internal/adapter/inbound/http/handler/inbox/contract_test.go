package inbox_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	js "github.com/santhosh-tekuri/jsonschema/v6"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
	"go.yaml.in/yaml/v3"
)

type noRESTNetwork struct{}

func (noRESTNetwork) Load(string) (any, error) {
	return nil, errors.New("REST conformance uses registered local artifacts only")
}

type frozenREST struct {
	doc      map[string]any
	compiler *js.Compiler
	uri      string
}

// Follow the existing registry through publication/archive without copying a
// contract into feature fixtures or silently accepting different artifact bytes.
func loadFrozenREST(t *testing.T, name string) frozenREST {
	t.Helper()
	raw := testkit.RegisteredREST(t, name)
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	// Normalize YAML scalars to JSON values before compiling JSON Schema.
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	value, err := js.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	c := js.NewCompiler()
	c.AssertFormat()
	c.UseLoader(noRESTNetwork{})
	uri := "https://notification.invalid/" + name + ".json"
	if err := c.AddResource(uri, value); err != nil {
		t.Fatal(err)
	}
	return frozenREST{value.(map[string]any), c, uri}
}

func (f frozenREST) schema(t *testing.T, content map[string]any) *js.Schema {
	t.Helper()
	definition := content["schema"].(map[string]any)
	location := f.uri
	if ref, ok := definition["$ref"].(string); ok {
		location += ref
	} else {
		// The SSE example has an inline string schema. Preserve local component
		// references if other registered examples later use inline schemas too.
		raw, err := json.Marshal(definition)
		if err != nil {
			t.Fatal(err)
		}
		location += fmt.Sprintf("/inline-%x", sha256.Sum256(raw))
		if err := f.compiler.AddResource(location, map[string]any{
			"components": f.doc["components"], "allOf": []any{definition},
		}); err != nil {
			t.Fatal(err)
		}
	}
	schema, err := f.compiler.Compile(location)
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func TestInboxFrozenRESTConformance(t *testing.T) {
	notification := loadFrozenREST(t, "notification-rest")
	t.Run("registered_examples", func(t *testing.T) {
		// Candidate Problem examples are schema checks only, not acceptance of a
		// live detail route, owning authorization or historical-detail server.
		examples := 0
		for _, artifact := range []frozenREST{notification, loadFrozenREST(t, "problem-moderation")} {
			for _, methods := range artifact.doc["paths"].(map[string]any) {
				for _, value := range methods.(map[string]any) {
					op, ok := value.(map[string]any)
					if !ok || op["operationId"] == nil {
						continue
					}
					for _, response := range op["responses"].(map[string]any) {
						for _, value := range response.(map[string]any)["content"].(map[string]any) {
							content := value.(map[string]any)
							if err := artifact.schema(t, content).Validate(content["example"]); err != nil {
								t.Fatalf("%s response example: %v", op["operationId"], err)
							}
							examples++
						}
					}
					if body, ok := op["requestBody"].(map[string]any); ok {
						content := body["content"].(map[string]any)["application/json"].(map[string]any)
						schema := artifact.schema(t, content)
						if err := schema.Validate(content["example"]); err != nil {
							t.Fatalf("%s request example: %v", op["operationId"], err)
						}
						negative := op["x-request-examples"].(map[string]any)["negative"].(map[string]any)["body"]
						if err := schema.Validate(negative); err == nil {
							t.Fatalf("%s negative request example was accepted", op["operationId"])
						}
						examples++
					}
				}
			}
		}
		if examples < 40 {
			t.Fatalf("checked %d examples, require at least 40", examples)
		}
		t.Logf("validated %d registered request/response examples", examples)
	})

	for _, operation := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/notifications"},
		{http.MethodGet, "/api/v1/notifications/unread-count"},
		{http.MethodPatch, "/api/v1/notifications/{notification_id}/read"},
	} {
		op := notification.doc["paths"].(map[string]any)[operation.path].(map[string]any)[strings.ToLower(operation.method)].(map[string]any)
		for status, response := range op["responses"].(map[string]any) {
			t.Run(fmt.Sprintf("%s/%s", op["operationId"], status), func(t *testing.T) {
				h := newTestHarness(t)
				actor := testkit.Actor()
				actor.Role = auth.Moderator
				at := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)
				id := uuid.New()
				h.store.version = 1
				h.store.items = []entity.Item{{ID: id, RecipientID: actor.UserID, Kind: entity.ModerationRejected,
					Reference: entity.Reference{ContentKind: "problem", Subject: "9223372036854775807", ReviewID: uuid.New(), DecisionID: uuid.New(), ReasonCategory: "quality"}, OccurredAt: at, CreatedAt: at}}
				for _, notice := range []struct {
					kind entity.Kind
					ref  entity.Reference
				}{
					{entity.UserFollowed, entity.Reference{}},
					{entity.DiscussionApproved, entity.Reference{}},
					{entity.DiscussionChangesRequested, entity.Reference{}},
					{entity.DiscussionRejected, entity.Reference{}},
					{entity.DiscussionPublished, entity.Reference{}},
					{entity.DiscussionLiked, entity.Reference{}},
					{entity.DiscussionCommented, entity.Reference{}},
					{entity.DiscussionReplied, entity.Reference{}},
					{entity.PrecheckFailed, entity.Reference{ContentKind: "problem", Subject: "7", ReviewID: uuid.New()}},
					{entity.ModerationApproved, entity.Reference{ContentKind: "quiz", Subject: uuid.NewString(), ReviewID: uuid.New(), DecisionID: uuid.New()}},
					{entity.ModerationChangesRequested, entity.Reference{ContentKind: "problem", Subject: "42", ReviewID: uuid.New(), DecisionID: uuid.New()}},
					{entity.ModeratorDigest, entity.Reference{BatchDate: "2026-12-06", ProblemCount: 4, QuizCount: 2}},
					{entity.ContestStartingSoon, entity.Reference{ContestID: uuid.New(), ScheduleRevision: 9, StartsAt: at.Add(time.Hour)}},
				} {
					h.store.items = append(h.store.items, entity.Item{ID: uuid.New(), RecipientID: actor.UserID,
						Kind: notice.kind, Reference: notice.ref, OccurredAt: at, CreatedAt: at})
				}
				target := strings.ReplaceAll(operation.path, "{notification_id}", id.String())
				body := ""
				if operation.method == http.MethodPatch {
					body = `{"is_read":true}`
				}
				switch status {
				case "200":
				case "400":
					if operation.method == http.MethodPatch {
						body = `{"is_read":false}`
					} else {
						target += "?unexpected=1"
					}
				case "401":
					h.clock.Advance(1000 * time.Second)
				case "403":
					actor.Role = auth.Role("unsupported")
				case "404":
					target = strings.ReplaceAll(operation.path, "{notification_id}", uuid.New().String())
				case "500":
					h.store.listErr, h.store.countErr, h.store.markErr = errors.New("synthetic persistence failure"), errors.New("synthetic persistence failure"), errors.New("synthetic persistence failure")
				case "503":
					h.store.listErr, h.store.countErr, h.store.markErr = domain.ErrUnavailable, domain.ErrUnavailable, domain.ErrUnavailable
				default:
					t.Fatalf("missing actual Inbox response case for frozen status %s", status)
				}
				rec := h.perform(h.newTrustedRequest(operation.method, target, body, actor))
				wantStatus, err := strconv.Atoi(status)
				if err != nil || rec.Code != wantStatus {
					t.Fatalf("HTTP status %d, want %s: %s", rec.Code, status, rec.Body.String())
				}
				if rec.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("private Inbox response missing no-store")
				}
				value, err := js.UnmarshalJSON(bytes.NewReader(rec.Body.Bytes()))
				if err != nil {
					t.Fatal(err)
				}
				content := response.(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)
				if err := notification.schema(t, content).Validate(value); err != nil {
					t.Fatalf("actual handler response violates frozen schema: %v", err)
				}
			})
		}
	}
}

func TestFollowRESTReferenceIsolation(t *testing.T) {
	f := loadFrozenREST(t, "notification-rest")
	schema := f.schema(t, map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Notification"}})
	item := map[string]any{"id": uuid.NewString(), "kind": "user_followed", "reference": map[string]any{}, "occurred_at": "2026-12-06T02:00:00Z", "created_at": "2026-12-06T02:00:01Z", "read_at": nil}
	if err := schema.Validate(item); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []map[string]any{{"follower_id": uuid.NewString()}, {"local_date": "2026-12-06", "problem_count": 1, "quiz_count": 1}} {
		item["reference"] = ref
		if schema.Validate(item) == nil {
			t.Fatal("follow accepted nonempty reference")
		}
	}
	item["reference"] = map[string]any{}
	item["reason_category"] = "quality"
	if schema.Validate(item) == nil {
		t.Fatal("follow accepted moderation reason")
	}
	delete(item, "reason_category")
	item["kind"] = "moderator_digest"
	if schema.Validate(item) == nil {
		t.Fatal("digest accepted empty reference")
	}
}
