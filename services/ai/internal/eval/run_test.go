package eval

import (
	"context"
	"testing"

	"go-judge-system/services/ai/internal/assistant"
)

func TestOfflineEvaluation(t *testing.T) {
	report, err := Run(t.Context(), Options{Suite: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Passed || len(report.Cases) != 23 || report.ProviderCalls != 0 || report.KnownSpendUSD != 0 {
		t.Fatalf("unexpected offline evaluation outcome: %+v", report)
	}
	if got := report.Metrics["recall_at_3"]; got.Samples != 16 || got.Value < offlineRetrievalFloor {
		t.Fatalf("offline retrieval regressed: %+v", got)
	}
}

type abstainingModel struct {
	assistant.Model
}

func (abstainingModel) AllowsQuestion(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func (abstainingModel) Complete(_ context.Context, _, _ string) (string, error) {
	return `{"answer":"","citations":[],"recommendations":[]}`, nil
}

func TestRetrievalEvidenceRecordedOnAbstention(t *testing.T) {
	const title = "Fixture queue"
	observer := &observedModel{Model: abstainingModel{}}
	source := fixtureSource{lessons: []assistant.Doc{{Title: title, Text: "Queue order", URL: "/eval/lesson"}}}
	result, err := assistant.New(source, nil, observer, 0).Ask(t.Context(), assistant.Credential{}, title)
	if err != nil || result.Status != assistant.StatusNoMatch {
		t.Fatalf("expected abstention, status=%s err=%v", result.Status, err)
	}
	if rank := retrievalRank(observer.titles, title); rank != 1 {
		t.Fatalf("source rank=%d, want 1", rank)
	}
}
