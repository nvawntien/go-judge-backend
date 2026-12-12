package kafka_test

import (
	"bytes"
	"context"
	"encoding/json"
	"expvar"
	"log/slog"
	"os"
	"os/exec"
	"testing"
	"time"

	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

func TestModerationClaimTelemetryPrivacy(t *testing.T) {
	const childEnv = "ASTRACODE_B06_PRIVACY_CAPTURE"
	problem := testkit.EventRecord(t, "moderation-problem-rejected")
	problem = replaceValue(t, problem, `"subject": "17"`, `"subject": "9007199254740993"`)
	problem = replaceValue(t, problem, `"content_id": 17`, `"content_id": 9007199254740993`)
	problem.Key = "9007199254740993"
	samples := []base.Record{
		problem,
		testkit.EventRecord(t, "moderation-quiz-rejected"),
	}
	if os.Getenv(childEnv) == "1" {
		exerciseModerationTelemetry(t, samples)
		return
	}

	// Capture the exercised process's stdout and stderr, including output
	// outside the isolated test logger and counter.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestModerationClaimTelemetryPrivacy$")
	cmd.Env = append(os.Environ(), childEnv+"=1")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("telemetry capture child failed: %v", err)
	}
	private := []string{"b06-private-comment", "b06-private-diagnostic", "b06-private-address", "b06-private-premium"}
	for _, record := range samples {
		var envelope struct {
			ID            string
			CorrelationID string `json:"correlationid"`
			Data          struct {
				UserID     string `json:"user_id"`
				ReviewID   string `json:"review_id"`
				DecisionID string `json:"decision_id"`
			}
		}
		if err := json.Unmarshal(record.Value, &envelope); err != nil {
			t.Fatal("cannot read synthetic fixture identity")
		}
		private = append(private, record.Key, envelope.ID, envelope.CorrelationID,
			envelope.Data.UserID, envelope.Data.ReviewID, envelope.Data.DecisionID)
	}
	for _, value := range private {
		if value == "" || bytes.Contains(output, []byte(value)) {
			t.Fatal("telemetry privacy probe used an empty identity or exposed a private value")
		}
	}
	for _, signal := range []string{
		`"msg":"moderation disposition","category":"completed"`,
		`"msg":"moderation disposition","category":"malformed"`,
		`"msg":"moderation claim stopped","error":"notification conflicting immutable evidence"`,
		`moderation_probe_total={"completed": 2, "malformed": 2}`,
	} {
		if !bytes.Contains(output, []byte(signal)) {
			t.Fatal("observable output did not include the controlled log/counter signal")
		}
	}
}

func exerciseModerationTelemetry(t *testing.T, samples []base.Record) {
	t.Helper()
	// This probe exports the adapter's actual disposition labels and returned
	// error to local sinks. The runtime exporter is outside the probe.
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	counters := new(expvar.Map).Init()
	observe := func(d entity.Disposition) {
		log.Info("moderation disposition", "category", d.Category)
		counters.Add(d.Category, 1)
	}

	store := testkit.NewTransactions()
	consumer := newConsumer(t, &transactions{
		EffectUnitOfWork: store,
		apply: func(ctx context.Context, fact entity.Fact, effects []entity.Effect, d entity.Disposition) (entity.CommitResult, error) {
			result, err := store.ApplyFactOnce(ctx, fact, effects, d)
			if err == nil {
				observe(d)
			}
			return result, err
		},
		record: func(ctx context.Context, d entity.Disposition) error {
			if err := store.RecordDisposition(ctx, d); err != nil {
				return err
			}
			observe(d)
			return nil
		},
	})
	for i, sample := range samples {
		valid := replaceValue(t, sample, `"reason_category"`, `"comment":"b06-private-comment",
			"diagnostic":"b06-private-diagnostic","address":"b06-private-address",
			"premium_content":"b06-private-premium","reason_category"`)
		valid.Partition = int32(i)
		malformed := replaceValue(t, valid, `"quality"`, `"invalid"`)
		malformed.Offset++
		conflict := replaceValue(t, valid, `"quality"`, `"policy"`)
		conflict.Offset = malformed.Offset + 1
		session := newSession(t.Context(), 1)
		err := consume(consumer, session, valid, malformed, conflict)
		if err != domain.ErrConflict {
			t.Fatal("conflicting claim did not stop with the sanitized error")
		}
		log.Warn("moderation claim stopped", "error", err)
		assertMarks(t, session, valid.Position, valid.Offset+1, malformed.Offset+1)
	}
	assertCounts(t, store, len(samples), len(samples), 2*len(samples))
	_, _ = os.Stdout.WriteString("moderation_probe_total=" + counters.String() + "\n")
}
