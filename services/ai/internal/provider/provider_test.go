package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func fakeEmbeddings(t *testing.T, calls *atomic.Int32, inputs *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" || r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "bad request", http.StatusUnauthorized)
			return
		}
		var body struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "embed-model" {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		calls.Add(1)
		inputs.Add(int32(len(body.Input)))
		data := make([]map[string]any, len(body.Input))
		for i := range body.Input {
			j := len(body.Input) - 1 - i
			data[i] = map[string]any{"index": j, "embedding": []float32{float32(j + 1), 1}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
}

func TestEmbeddingsCacheByContentHash(t *testing.T) {
	var calls, inputs atomic.Int32
	srv := fakeEmbeddings(t, &calls, &inputs)
	defer srv.Close()
	e := NewEmbeddings(NewClient(srv.URL+"/v1", "test-key", "embed-model", "chat"), "embed-model", 2)
	ctx := context.Background()

	vectors, err := e.EmbedDocuments(ctx, []string{"a", "b"})
	if err != nil || vectors[0][0] != 1 || vectors[1][0] != 2 {
		t.Fatalf("vectors=%v err=%v", vectors, err)
	}
	if _, err = e.EmbedDocuments(ctx, []string{"b", "a"}); err != nil || calls.Load() != 1 {
		t.Fatalf("repeat must hit cache: calls=%d err=%v", calls.Load(), err)
	}
	if _, err = e.EmbedDocuments(ctx, []string{"a", "c"}); err != nil || inputs.Load() != 3 {
		t.Fatalf("only the missing text is sent: inputs=%d err=%v", inputs.Load(), err)
	}
	if _, err = e.EmbedDocuments(ctx, []string{"b"}); err != nil || inputs.Load() != 4 {
		t.Fatalf("cache is not bounded: inputs=%d err=%v", inputs.Load(), err)
	}
	before := calls.Load()
	for range 2 {
		if _, err = e.EmbedQuery(ctx, "a"); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != before+2 {
		t.Fatal("queries must never be cached")
	}
}

func TestEmbeddingsRejectInvalidResponses(t *testing.T) {
	for name, body := range map[string]string{
		"count":     `{"data":[]}`,
		"index":     `{"data":[{"index":5,"embedding":[1]}]}`,
		"empty":     `{"data":[{"index":0,"embedding":[]}]}`,
		"malformed": `not json`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
		_, err := NewEmbeddings(NewClient(srv.URL, "k", "m", "c"), "m", 4).EmbedQuery(context.Background(), "x")
		srv.Close()
		if err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	var followed atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Store(true) }))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL, "k", "m", "c").Complete(context.Background(), "s", "u"); err == nil || followed.Load() {
		t.Fatalf("redirect followed=%v err=%v", followed.Load(), err)
	}
}
