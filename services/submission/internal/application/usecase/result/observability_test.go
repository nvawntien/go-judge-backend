package result

import (
	"context"
	"encoding/json"
	"errors"
	"go-judge-system/pkg/config"
	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/services/submission/internal/domain/entity"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerdictEventOnlyOnCommittedTransitionWithoutEventHub(t *testing.T) {
	const attempt = "22345678-1234-4234-8234-123456789abc"
	for _, kind := range []string{"commit", "commit_with_hub", "rollback", "stale", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "events.jsonl")
			log := logger.NewLogger(config.LoggerConfig{Filename: path}, "release")
			submission := entity.NewSubmission(2, "Fixture", "fixture", "fixture", entity.LanguageGo, "SHORT_SOURCE_SENTINEL", attempt)
			submission.ID = 1
			if kind == "duplicate" {
				submission.Status = entity.StatusAccepted
			}
			repo := &fakeSubmissionRepo{submission: submission}
			tx := &fakeTxManager{}
			if kind == "rollback" {
				tx.commitErr = errors.New("SHORT_DEPENDENCY_SENTINEL")
			}
			var hub *fakeSubmissionEventHub
			if kind == "commit_with_hub" {
				hub = &fakeSubmissionEventHub{}
			}
			// A typed nil is not a nil interface; pass an actual nil when absent.
			registry := metrics.New("submission-service")
			uc := NewApplyJudgeResultUseCaseWithMetrics(repo, &fakeSubmissionResultRepo{}, tx, nil, log, registry)
			if hub != nil {
				uc = NewApplyJudgeResultUseCaseWithMetrics(repo, &fakeSubmissionResultRepo{}, tx, hub, log, registry)
			}
			msg := pkgjudge.ResultMessage{SubmissionID: 1, AttemptID: attempt, Status: "ACCEPTED"}
			if kind == "stale" {
				msg.AttemptID = "12345678-1234-4234-8234-123456789abc"
			}
			err := uc.Execute(context.Background(), msg)
			if kind == "rollback" && err == nil || kind != "rollback" && err != nil {
				t.Fatal(err)
			}
			families, gatherErr := registry.Registry.Gather()
			if gatherErr != nil {
				t.Fatal(gatherErr)
			}
			var transitions float64
			for _, f := range families {
				if f.GetName() == "astra_submission_verdicts_persisted_total" {
					for _, m := range f.Metric {
						transitions += m.GetCounter().GetValue()
					}
				}
			}
			wantTransitions := float64(0)
			if kind == "commit" || kind == "commit_with_hub" {
				wantTransitions = 1
			}
			if transitions != wantTransitions {
				t.Fatalf("persisted metrics %v != %v", transitions, wantTransitions)
			}
			data, _ := os.ReadFile(path)
			if kind == "commit" || kind == "commit_with_hub" {
				var row map[string]any
				if err := json.Unmarshal(data, &row); err != nil {
					t.Fatal(err)
				}
				if row["event"] != "submission.verdict.persisted" || row["correlation_id"] != attempt || row["correlation_source"] != "legacy_attempt" || row["verdict"] != "ACCEPTED" {
					t.Fatal(row)
				}
			} else if strings.Contains(string(data), "submission.verdict.persisted") {
				t.Fatal("false persisted success")
			}
			if strings.Contains(string(data), "SHORT_") {
				t.Fatal("sensitive details logged")
			}
		})
	}
}
