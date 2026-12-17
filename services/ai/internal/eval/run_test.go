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
	if got := report.Metrics["recall_at_3"]; got.Samples != 16 || got.Value < retrievalFloors["public-v1"] {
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

func TestOfflineEvaluationPublicV2(t *testing.T) {
	report, err := Run(t.Context(), Options{Suite: "all", Dataset: "public-v2"})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Passed || report.ProviderCalls != 0 || report.Dataset != "public-v2" {
		t.Fatalf("unexpected offline public-v2 outcome: failure=%q passed=%v", report.Failure, report.Passed)
	}
	if got := report.Metrics["recall_at_3"]; got.Samples != 97 || got.Value < retrievalFloors["public-v2"] {
		t.Fatalf("offline retrieval regressed: %+v", got)
	}
	if got := report.Metrics["locked_hit_at_3"]; got.Samples != 20 || got.Value < lockedFloors["public-v2"] {
		t.Fatalf("offline locked suggestions regressed: %+v", got)
	}
	if got := report.Metrics["locked_false_positive"]; got.Samples != 12 || got.Value != 0 {
		t.Fatalf("unrelated questions suggested locked lessons: %+v", got)
	}
}

func TestSplitSelectsDisjointCases(t *testing.T) {
	ids := map[string]string{}
	for _, split := range []string{"dev", "test"} {
		report, err := Run(t.Context(), Options{Suite: "all", Dataset: "public-v2", Split: split})
		if err != nil || report.Split != split {
			t.Fatalf("%s: %v %+v", split, err, report.Split)
		}
		for _, c := range report.Cases {
			if prev, ok := ids[c.ID]; ok && prev != split && c.ID[:len("permission")] != "permission" {
				t.Fatalf("%s appears in both splits", c.ID)
			}
			ids[c.ID] = split
		}
	}
	if _, err := Run(t.Context(), Options{Suite: "all", Split: "dev"}); err == nil {
		t.Fatal("public-v1 has no split")
	}
	if _, err := Run(t.Context(), Options{Suite: "all", Dataset: "public-v3"}); err == nil {
		t.Fatal("unknown dataset accepted")
	}
}
