package provider

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"go-judge-system/services/ai/internal/assistant"
	"go-judge-system/services/ai/internal/vectorstore"
)

func TestPersistentEmbeddings(t *testing.T) {
	dsn := os.Getenv("AI_VECTOR_TEST_URL")
	if dsn == "" {
		t.Skip("AI_VECTOR_TEST_URL must point to a migrated pgvector test database")
	}
	var documentInputs, queryInputs atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "invalid input", http.StatusBadRequest)
			return
		}
		data := make([]map[string]any, len(request.Input))
		for i, text := range request.Input {
			vector := []float32{1, 0}
			switch text {
			case "query":
				queryInputs.Add(1)
			case "authorized":
				documentInputs.Add(1)
				vector = []float32{3, 4}
			case "changed":
				documentInputs.Add(1)
				vector = []float32{0, 1}
			default:
				documentInputs.Add(1)
			}
			data[i] = map[string]any{"index": i, "embedding": vector}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer server.Close()

	ctx := context.Background()
	open := func() *vectorstore.Postgres {
		t.Helper()
		store, err := vectorstore.Open(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(store.Close)
		return store
	}
	check := func(e *PersistentEmbeddings, texts []string, expected ...float64) {
		t.Helper()
		scores, err := e.Similarities(ctx, texts, "query")
		if err != nil || len(scores) != len(expected) {
			t.Fatalf("scores=%v err=%v", scores, err)
		}
		for i, score := range scores {
			if math.IsNaN(score) || math.Abs(score-expected[i]) > 1e-6 {
				t.Fatalf("scores=%v, expected %v", scores, expected)
			}
		}
	}
	client := NewClient(server.URL+"/v1", "test-key", "embed", "chat")
	first := open()
	check(NewPersistentEmbeddings(client, first), []string{"authorized", "private"}, 0.6, 1)
	first.Close()

	reopened := open()
	e := NewPersistentEmbeddings(client, reopened)
	check(e, []string{"authorized", "authorized"}, 0.6, 0.6)
	if documents, queries := documentInputs.Load(), queryInputs.Load(); documents != 2 || queries != 2 {
		t.Fatalf("reopened store sent %d document inputs and %d query inputs in total", documents, queries)
	}
	check(e, []string{"changed"}, 0)
	check(NewPersistentEmbeddings(NewClient(server.URL+"/v1", "test-key", "other-model", "chat"), reopened), []string{"authorized"}, 0.6)
	check(NewPersistentEmbeddings(NewClient(server.URL+"/other", "test-key", "embed", "chat"), reopened), []string{"authorized"}, 0.6)
	if got := documentInputs.Load(); got != 5 {
		t.Fatalf("changed content and provider namespaces should each miss, got %d total document inputs", got)
	}

	reopened.Close()
	service := assistant.New(vectorTestSource{}, e, vectorTestModel{}, 0)
	result, err := service.Ask(ctx, assistant.Credential{}, "heap")
	if err != nil || result.Status != assistant.StatusFallback || len(result.Lessons) != 1 || result.Lessons[0].Title != "Heap" {
		t.Fatalf("keyword fallback after database failure: result=%+v err=%v", result, err)
	}
	if documentInputs.Load() != 5 || queryInputs.Load() != 5 {
		t.Fatal("database failure should skip embedding requests")
	}
}

type vectorTestSource struct{}

func (vectorTestSource) RegisteredInRunningContest(context.Context, assistant.Credential) (bool, error) {
	return false, nil
}

func (vectorTestSource) Lessons(context.Context, assistant.Credential) ([]assistant.Doc, error) {
	return []assistant.Doc{{Title: "Heap", URL: "/learn/heap"}}, nil
}

func (vectorTestSource) Problems(context.Context, assistant.Credential) ([]assistant.Doc, error) {
	return nil, nil
}

func (vectorTestSource) QuizAvailable(context.Context, assistant.Credential, string) (bool, error) {
	return false, nil
}

type vectorTestModel struct{}

func (vectorTestModel) AllowsQuestion(context.Context, string) (bool, error) {
	return true, nil
}

func (vectorTestModel) SupportsAnswer(context.Context, string, string, string) (bool, error) {
	return false, nil
}

func (vectorTestModel) Complete(context.Context, string, string) (string, error) {
	return "", errors.New("test model unavailable")
}
