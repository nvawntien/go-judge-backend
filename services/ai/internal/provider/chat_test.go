package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const validAnswer = "{\n  \"answer\": \"Use a hash map.\",\n  \"citations\": [\"L1\"],\n  \"recommendations\": [\"P2\"]\n}\n"

func chatServer(t *testing.T, status int, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, "k", "m", "chat-model")
}

func completion(finish, content string, extra map[string]any) string {
	message := map[string]any{"role": "assistant", "content": content}
	for k, v := range extra {
		message[k] = v
	}
	out, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"finish_reason": finish, "message": message}}})
	return string(out)
}

func TestCompleteSendsStrictSchemaAndReturnsRawContent(t *testing.T) {
	var got map[string]any
	var path, auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, auth = r.URL.Path, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(completion("stop", validAnswer, nil)))
	}))
	defer srv.Close()

	raw, err := NewClient(srv.URL+"/v1", "test-key", "e", "google/gemini-2.5-flash-lite").Complete(context.Background(), "sys", "question")
	if err != nil || raw != validAnswer {
		t.Fatalf("raw=%q err=%v", raw, err)
	}
	if path != "/v1/chat/completions" || auth != "Bearer test-key" || got["model"] != "google/gemini-2.5-flash-lite" {
		t.Fatalf("path=%q auth=%q model=%v", path, auth, got["model"])
	}
	want := map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "learning_answer",
			"strict": true,
			"schema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"answer":          map[string]any{"type": "string"},
					"citations":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"recommendations": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
				"required":             []any{"answer", "citations", "recommendations"},
				"additionalProperties": false,
			},
		},
	}
	if !reflect.DeepEqual(got["response_format"], want) {
		t.Fatalf("response_format = %v", got["response_format"])
	}
	messages, _ := got["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("messages = %v", got["messages"])
	}
}

func TestCompleteAcceptsOpenRouterEnvelope(t *testing.T) {
	body := `{"id":"gen-1","provider":"Google","model":"google/gemini-2.5-flash-lite","object":"chat.completion","usage":{"total_tokens":9},
		"choices":[{"finish_reason":"stop","native_finish_reason":"STOP","index":0,"logprobs":null,
		"message":{"role":"assistant","content":"{\"answer\":\"ok\",\"citations\":[],\"recommendations\":[]}","refusal":null,"reasoning":null}}]}`
	if raw, err := chatServer(t, http.StatusOK, body).Complete(context.Background(), "s", "u"); err != nil || !strings.Contains(raw, `"answer":"ok"`) {
		t.Fatalf("raw=%q err=%v", raw, err)
	}
}

func TestCompleteReturnsAbstentionUnchanged(t *testing.T) {
	const abstention = `{"answer":"","citations":[],"recommendations":[]}`
	raw, err := chatServer(t, http.StatusOK, completion("stop", abstention, nil)).Complete(context.Background(), "s", "u")
	if err != nil || raw != abstention {
		t.Fatalf("raw=%q err=%v", raw, err)
	}
}

func TestCompleteRejectsUnusableCompletions(t *testing.T) {
	cases := map[string]string{
		"truncated":      completion("length", validAnswer, nil),
		"blocked":        completion("content_filter", validAnswer, nil),
		"upstream error": completion("error", validAnswer, nil),
		"no finish":      completion("", validAnswer, nil),
		"null finish":    `{"choices":[{"finish_reason":null,"message":{"content":` + mustJSON(validAnswer) + `}}]}`,
		"tool calls":     completion("stop", validAnswer, map[string]any{"tool_calls": []any{map[string]any{"id": "c"}}}),
		"refusal":        completion("stop", "", map[string]any{"refusal": "I cannot help"}),
		"refusal+body":   completion("stop", validAnswer, map[string]any{"refusal": "no"}),
		"empty":          completion("stop", "", nil),
		"blank":          completion("stop", " \n", nil),
		"null content":   `{"choices":[{"finish_reason":"stop","message":{"content":null}}]}`,
		"no choices":     `{"choices":[]}`,
		"error envelope": `{"error":{"code":429,"message":"rate limited"}}`,
		"malformed":      `{"choices":`,
	}
	for name, body := range cases {
		raw, err := chatServer(t, http.StatusOK, body).Complete(context.Background(), "s", "u")
		if err == nil || raw != "" {
			t.Errorf("%s accepted: raw=%q err=%v", name, raw, err)
		}
	}
}

func TestCompleteErrorsDoNotLeakBodies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct{ Content string }
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		http.Error(w, "echo: "+body.Messages[1].Content, http.StatusInternalServerError)
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL, "k", "m", "c").Complete(context.Background(), "sys", "secret-question"); err == nil || strings.Contains(err.Error(), "secret-question") {
		t.Fatalf("error must not echo the body: %v", err)
	}
	leaky := completion("stop", "", map[string]any{"refusal": "secret-question is not allowed"})
	if _, err := chatServer(t, http.StatusOK, leaky).Complete(context.Background(), "s", "u"); err == nil || strings.Contains(err.Error(), "secret-question") {
		t.Fatalf("error must not echo the refusal: %v", err)
	}
}

func mustJSON(s string) string {
	out, _ := json.Marshal(s)
	return string(out)
}
