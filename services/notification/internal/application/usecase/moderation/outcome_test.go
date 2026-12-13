package moderation_test

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/application/usecase/moderation"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

const (
	authorID   = "34d951e0-17a9-424a-a2cb-000000000001"
	reviewID   = "34d951e0-17a9-424a-a2cb-000000000002"
	decisionID = "34d951e0-17a9-424a-a2cb-000000000003"
	quizID     = "34D951E0-17A9-424A-A2CB-000000000004"
)

func TestPlanAuthorOutcome(t *testing.T) {
	decoder := newDecoder(t)
	contents := []struct {
		kind, subject string
		id            any
	}{
		{"problem", "17", json.Number("17")},
		{"problem", "9007199254740993", json.Number("9007199254740993")},
		{"problem", "9223372036854775807", json.Number("9223372036854775807")},
		{"quiz", quizID, quizID},
	}
	outcomes := []struct {
		field, value string
		kind         entity.Kind
	}{
		{"outcome", "failed", entity.PrecheckFailed},
		{"outcome", "passed", ""},
		{"outcome", "system_error", ""},
		{"decision", "approved", entity.ModerationApproved},
		{"decision", "changes_requested", entity.ModerationChangesRequested},
		{"decision", "rejected", entity.ModerationRejected},
	}
	for _, content := range contents {
		for _, outcome := range outcomes {
			t.Run(content.kind+"/"+content.subject+"/"+outcome.value, func(t *testing.T) {
				example := "pre-check-problem-failed"
				if outcome.field == "decision" {
					example = "moderation-problem-rejected"
				}
				record := testkit.EventRecord(t, example)
				record.Key = content.subject
				record = editEvent(t, record, func(event, data map[string]any) {
					event["subject"] = content.subject
					data["content_kind"] = content.kind
					data["content_id"] = content.id
					data["user_id"] = authorID
					data["review_id"] = reviewID
					data["decision_id"] = decisionID
					data["reason_category"] = "policy"
					data[outcome.field] = outcome.value
				})
				effects := plan(t, decoder, record)
				if outcome.kind == "" {
					if len(effects) != 0 {
						t.Fatal("nonfailed precheck produced an effect")
					}
					return
				}
				want := entity.Reference{
					ContentKind: content.kind,
					Subject:     content.subject,
					ReviewID:    uuid.MustParse(reviewID),
				}
				if outcome.field == "decision" {
					want.DecisionID = uuid.MustParse(decisionID)
				}
				if outcome.kind == entity.ModerationRejected {
					want.ReasonCategory = "policy"
				}
				if len(effects) != 1 {
					t.Fatalf("got %d effects, want 1", len(effects))
				}
				effect := effects[0]
				if effect.Kind != outcome.kind || effect.Channel != string(entity.InApp) || effect.RecipientID != uuid.MustParse(authorID) {
					t.Fatal("wrong kind, channel, or recipient")
				}
				if effect.Reference != want {
					t.Fatal("wrong safe reference")
				}
			})
		}
	}
}

func TestPlanAuthorOutcomeKeepsDecisionHistory(t *testing.T) {
	decoder := newDecoder(t)
	older := testkit.EventRecord(t, "moderation-problem-rejected")
	newer := editEvent(t, older, func(event, data map[string]any) {
		event["id"] = "34d951e0-17a9-424a-a2cb-000000000005"
		event["time"] = "2026-12-07T00:00:00Z"
		data["decision_id"] = decisionID
		data["decision"] = "approved"
		delete(data, "reason_category")
	})
	latest := plan(t, decoder, newer)
	earlier := plan(t, decoder, older)
	if len(latest) != 1 || len(earlier) != 1 {
		t.Fatal("expected one effect for each decision after out-of-order delivery")
	}
	if latest[0].Reference.DecisionID == earlier[0].Reference.DecisionID ||
		latest[0].TargetID == earlier[0].TargetID || latest[0].LogicalKey == earlier[0].LogicalKey ||
		latest[0].TargetID == uuid.Nil || earlier[0].TargetID == uuid.Nil ||
		latest[0].LogicalKey == "" || earlier[0].LogicalKey == "" {
		t.Fatal("historical decisions must have distinct decision and effect identities")
	}
	older.Offset++
	if !slices.Equal(plan(t, decoder, older), earlier) {
		t.Fatal("redelivery at another offset changed the effect plan")
	}
}

func TestPlanAuthorOutcomeIgnoresUnknownPrivateFields(t *testing.T) {
	decoder := newDecoder(t)
	for _, example := range []string{"pre-check-quiz-failed", "moderation-quiz-rejected"} {
		t.Run(example, func(t *testing.T) {
			record := testkit.EventRecord(t, example)
			want := plan(t, decoder, record)
			record = editEvent(t, record, func(_ map[string]any, data map[string]any) {
				for _, key := range []string{"comment", "diagnostics", "title", "email", "url", "premium_content"} {
					data[key] = "synthetic value"
				}
				data["future_shape"] = map[string]any{"data": []any{true, json.Number("9223372036854775808")}}
			})
			if got := plan(t, decoder, record); len(got) != 1 || !slices.Equal(got, want) {
				t.Fatal("unknown fields changed the safe effect plan")
			}
		})
	}
}

func TestPlanAuthorOutcomeUsesFoundationSelection(t *testing.T) {
	decoder := newDecoder(t)
	decision := testkit.EventRecord(t, "moderation-problem-rejected")
	wrongKey := decision
	wrongKey.Key = "18"
	wrongTopic := decision
	wrongTopic.Topic = "astracode.contest.events"
	wrongSource := editEvent(t, decision, func(event, _ map[string]any) {
		event["source"] = "astracode/contest-service"
	})
	malformed := editEvent(t, decision, func(_ map[string]any, data map[string]any) {
		data["reason_category"] = "uncontrolled text"
	})
	unsupported := editEvent(t, decision, func(event, _ map[string]any) {
		event["type"] = "astracode.problem.moderation-decided.v2"
	})
	for _, test := range []struct {
		name, category string
		record         base.Record
	}{
		{"wrong key", "routing_mismatch", wrongKey},
		{"wrong topic", "routing_mismatch", wrongTopic},
		{"wrong source", "routing_mismatch", wrongSource},
		{"uncontrolled category", "malformed", malformed},
		{"unknown version", "unsupported", unsupported},
		{"unselected type", "unselected", testkit.EventRecord(t, "content-submitted")},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := decoder.Decode(test.record)
			if result.Category != test.category || result.Fact != nil {
				t.Fatalf("decoder category = %s, want %s with no fact", result.Category, test.category)
			}
		})
	}
	reminder := decoder.Decode(testkit.EventRecord(t, "reminder-first"))
	if reminder.Category != "accepted" || reminder.Fact == nil {
		t.Fatal("expected a valid reminder fact from the decoder")
	}
	if effects, selected := moderation.PlanAuthorOutcome(*reminder.Fact, reminder.Data); selected || len(effects) != 0 {
		t.Fatal("moderation selected a reminder fact")
	}
}

func newDecoder(t *testing.T) *base.Decoder {
	t.Helper()
	decoder, err := base.NewDecoder(os.DirFS(testkit.EventAssets()))
	if err != nil {
		t.Fatal(err)
	}
	return decoder
}

func editEvent(t *testing.T, record base.Record, edit func(event, data map[string]any)) base.Record {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(record.Value))
	decoder.UseNumber()
	var event map[string]any
	if err := decoder.Decode(&event); err != nil {
		t.Fatal(err)
	}
	edit(event, event["data"].(map[string]any))
	var err error
	if record.Value, err = json.Marshal(event); err != nil {
		t.Fatal(err)
	}
	return record
}

func plan(t *testing.T, decoder *base.Decoder, record base.Record) []entity.Effect {
	t.Helper()
	result := decoder.Decode(record)
	if result.Category != "accepted" || result.Fact == nil {
		t.Fatalf("decoder category = %s, want accepted fact", result.Category)
	}
	effects, selected := moderation.PlanAuthorOutcome(*result.Fact, result.Data)
	if !selected {
		t.Fatal("expected a selected moderation fact")
	}
	return effects
}
