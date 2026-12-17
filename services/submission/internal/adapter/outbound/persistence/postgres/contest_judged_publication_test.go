package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/outbox"
	"go-judge-system/pkg/requestctx"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
)

func judgedFixtureRow(t *testing.T) contestJudgedRow {
	t.Helper()
	binding := op.Binding{OperationID: uuid.NewString(), ContestID: uuid.NewString(), UserID: uuid.NewString(), ProblemID: 42, SubmissionID: 101}
	admitted := time.Date(2026, 12, 11, 0, 0, 1, 987654321, time.UTC)
	admission := op.Admission{Binding: binding, RegistrationID: uuid.NewString(), ScheduleRevision: 9, AdmittedAt: admitted}
	raw, err := json.Marshal(admission)
	if err != nil {
		t.Fatal(err)
	}
	return contestJudgedRow{OperationID: binding.OperationID, ContestID: binding.ContestID, UserID: binding.UserID, ProblemID: 42, SubmissionID: 101, State: op.Committed, Admission: raw, OriginalAttemptID: uuid.NewString(), OriginalAttemptRevision: 71, AttemptID: uuid.NewString(), AttemptRevision: 319, Status: string(entity.StatusWrongAnswer), AttemptStatus: string(entity.StatusWrongAnswer), SubmittedAt: admitted.Add(-time.Second), CompletedAt: admitted.Add(time.Minute)}
}

func TestContestJudgedPublicationMappingMetadataAndPrivacy(t *testing.T) {
	registry, err := outbox.NewRegistry("contest-judged-test.v1", []outbox.Mapping{ContestJudgedMapping()})
	if err != nil {
		t.Fatal(err)
	}
	row := judgedFixtureRow(t)
	correlation := uuid.NewString()
	for _, provenance := range []string{"gateway", "propagated", "internal_generated", "legacy_attempt", "", "unknown"} {
		ctx := requestctx.WithCorrelation(context.Background(), correlation, provenance)
		prepared, err := prepareContestJudged(ctx, registry, row, row.SubmissionID, row.AttemptID)
		if err != nil {
			t.Fatal(err)
		}
		records := prepared.Records()
		if len(records) != 1 {
			t.Fatal("wrong publication count")
		}
		record := records[0]
		if record.Fact.Kind != "submission" || record.Fact.Producer != "submission" || record.Fact.Source != "astracode/submission-service" || record.Input.Destination != "astracode.submission.events" || record.Input.Key != "101" || record.Input.Lane != "submission-verdict.v1" || record.Input.Type != "astracode.submission.judged.v1" || !record.Fact.Time.Equal(row.CompletedAt) {
			t.Fatal("wrong accepted mapping")
		}
		var envelope map[string]json.RawMessage
		if err := json.Unmarshal(record.Input.Payload, &envelope); err != nil {
			t.Fatal(err)
		}
		var data map[string]json.RawMessage
		if err := json.Unmarshal(envelope["data"], &data); err != nil {
			t.Fatal(err)
		}
		expected := []string{"user_id", "submission_id", "problem_id", "attempt_id", "submitted_at", "verdict", "attempt_revision", "completed_at", "track", "contest_id", "admitted_at"}
		if len(data) != len(expected) {
			t.Fatal("privacy-minimized data allowlist changed")
		}
		for _, key := range expected {
			if _, ok := data[key]; !ok {
				t.Fatal("missing required permanent-schema property", key)
			}
		}
		var event contestJudgedEnvelope
		if err := json.Unmarshal(record.Input.Payload, &event); err != nil {
			t.Fatal(err)
		}
		if event.Data.AttemptRevision != "319" || event.Data.Verdict != "wrong_answer" || event.Data.Track != "dsa" || event.Data.SubmittedAt != row.SubmittedAt.Format(time.RFC3339Nano) || event.Data.CompletedAt != row.CompletedAt.Format(time.RFC3339Nano) || event.Data.AdmittedAt != "2026-12-11T00:00:01.987654321Z" || event.ID != record.Fact.EventID || event.Time != event.Data.CompletedAt {
			t.Fatal("metadata not from original binding/current attempt")
		}
		wantCorrelation := correlation
		if provenance == "" || provenance == "unknown" || provenance == "legacy_attempt" {
			wantCorrelation = ""
		}
		if event.CorrelationID != wantCorrelation {
			t.Fatal("incorrect request provenance")
		}
	}
}

func TestContestJudgedPublicationRejectsPartialOrForeignAuthority(t *testing.T) {
	row := judgedFixtureRow(t)
	for _, change := range []func(*contestJudgedRow){
		func(r *contestJudgedRow) { r.State = op.Prepared }, func(r *contestJudgedRow) { r.UserID = uuid.NewString() }, func(r *contestJudgedRow) { r.ProblemID++ }, func(r *contestJudgedRow) { r.ContestID = uuid.NewString() }, func(r *contestJudgedRow) { r.Admission = []byte(`{}`) }, func(r *contestJudgedRow) { r.AttemptRevision = 0 }, func(r *contestJudgedRow) { r.OriginalAttemptRevision = 0 }, func(r *contestJudgedRow) { r.AttemptRevision = r.OriginalAttemptRevision - 1 }, func(r *contestJudgedRow) { r.AttemptStatus = "ACCEPTED" }, func(r *contestJudgedRow) { r.Status = "JUDGING"; r.AttemptStatus = "JUDGING" }, func(r *contestJudgedRow) { r.CompletedAt = time.Time{} }, func(r *contestJudgedRow) { r.SubmittedAt = time.Time{} },
	} {
		changed := row
		change(&changed)
		if _, err := changed.data(row.SubmissionID, row.AttemptID); err != outbox.ErrInvalid {
			t.Fatal("invalid authority accepted")
		}
	}
	if _, err := row.data(row.SubmissionID, uuid.NewString()); err != outbox.ErrInvalid {
		t.Fatal("stale attempt accepted")
	}
	data, err := row.data(row.SubmissionID, row.AttemptID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(data)
	for _, extra := range []string{`,"source_code":"private"}`, `,"input":"private"}`, `,"expected_output":"private"}`, `,"email":"private"}`} {
		extended := strings.TrimSuffix(string(raw), "}") + extra
		if validateContestJudgedData([]byte(extended)) != outbox.ErrInvalid {
			t.Fatal("private extra field accepted")
		}
	}
	changed := data
	changed.AttemptRevision = "9223372036854775808"
	raw, _ = json.Marshal(changed)
	if validateContestJudgedData(raw) != outbox.ErrInvalid {
		t.Fatal("overflow revision")
	}
	p := NewContestJudgedPublisher(nil, nil)
	if p.PublishJudged(context.Background(), row.SubmissionID, row.AttemptID) != outbox.ErrInvalid {
		t.Fatal("publisher allowed outside managed transaction")
	}
}

func TestContestJudgedPublicationOmitsZeroCorrelation(t *testing.T) {
	registry, err := outbox.NewRegistry("contest-judged-test.v1", []outbox.Mapping{ContestJudgedMapping()})
	if err != nil {
		t.Fatal(err)
	}
	row := judgedFixtureRow(t)
	ctx := requestctx.WithCorrelation(context.Background(), uuid.Nil.String(), "gateway")
	prepared, err := prepareContestJudged(ctx, registry, row, row.SubmissionID, row.AttemptID)
	if err != nil {
		t.Fatalf("optional nil UUID correlation blocked valid verdict: %v", err)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(prepared.Records()[0].Input.Payload, &envelope); err != nil {
		t.Fatal(err)
	}
	if _, exists := envelope["correlationid"]; exists {
		t.Fatal("nil UUID correlation must be omitted")
	}
}

func TestContestJudgedPublicationRejectsYearZeroTimes(t *testing.T) {
	valid := judgedFixtureRow(t)
	for _, field := range []string{"submitted_at", "completed_at", "admitted_at"} {
		data, err := valid.data(valid.SubmissionID, valid.AttemptID)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(data)
		var values map[string]any
		if err := json.Unmarshal(encoded, &values); err != nil {
			t.Fatal(err)
		}
		values[field] = "0000-12-11T00:00:01Z"
		encoded, _ = json.Marshal(values)
		if validateContestJudgedData(encoded) != outbox.ErrInvalid {
			t.Fatalf("year zero accepted for %s", field)
		}
	}
}

func TestPracticeJudgedPublication(t *testing.T) {
	registry, err := outbox.NewRegistry("submission-judged.v2", []outbox.Mapping{PracticeJudgedMapping()})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	row := contestJudgedRow{
		PracticeTrack: "dsa", SubmissionID: 101, UserID: uuid.NewString(), ProblemID: 42,
		AttemptID: uuid.NewString(), AttemptRevision: 319, Status: "ACCEPTED", AttemptStatus: "ACCEPTED",
		SubmittedAt: now.Add(-time.Minute), CompletedAt: now,
	}
	paid := row
	paid.PracticeTrack = "beyond-leetcode"
	earned, err := prepareContestJudged(context.Background(), registry, paid, paid.SubmissionID, paid.AttemptID)
	if err != nil {
		t.Fatal(err)
	}
	var fact contestJudgedEnvelope
	if json.Unmarshal(earned.Records()[0].Input.Payload, &fact) != nil || fact.Data.Track != paid.PracticeTrack || fact.Data.ContestID != "" {
		t.Fatal("wrong paid verdict classification")
	}
	prepared, err := prepareContestJudged(context.Background(), registry, row, row.SubmissionID, row.AttemptID)
	if err != nil {
		t.Fatal(err)
	}
	records := prepared.Records()
	if len(records) != 1 {
		t.Fatal("expected one judged event")
	}
	record := records[0]
	var event contestJudgedEnvelope
	if err := json.Unmarshal(record.Input.Payload, &event); err != nil {
		t.Fatal(err)
	}
	if event.ID != record.Fact.EventID || event.Data.AttemptID != row.AttemptID || event.Data.AttemptRevision != "319" || event.Data.Track != "dsa" || event.Data.Verdict != "accepted" || record.Input.Lane != ContestJudgedLane || record.Input.Destination != ContestJudgedTopic || record.Input.Type != ContestJudgedType {
		t.Fatal("practice identity or mapping changed")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(record.Input.Payload, &fields); err != nil {
		t.Fatal(err)
	}
	raw := string(fields["data"])
	if validateContestJudgedData(fields["data"]) == nil {
		t.Fatal("legacy mapping accepted practice")
	}
	if strings.Contains(raw, "contest_id") || strings.Contains(raw, "admitted_at") {
		t.Fatal("practice included contest metadata")
	}
	for _, suffix := range []string{`,"contest_id":null}`, `,"admitted_at":""}`, `,"contest_id":"` + uuid.NewString() + `"}`, `,"admitted_at":"2026-12-12T00:00:00Z"}`} {
		if validateJudgedData([]byte(strings.TrimSuffix(raw, "}")+suffix)) != outbox.ErrInvalid {
			t.Fatal("partial contest binding accepted")
		}
	}
	for _, change := range []func(*contestJudgedRow){
		func(r *contestJudgedRow) { r.PracticeTrack = "" },
		func(r *contestJudgedRow) { r.PracticeTrack = "beyond_leetcode" },
		func(r *contestJudgedRow) { r.AttemptStatus = "PENDING" },
		func(r *contestJudgedRow) { r.Status = "WRONG_ANSWER"; r.AttemptStatus = r.Status },
		func(r *contestJudgedRow) { r.OperationID = uuid.NewString() },
		func(r *contestJudgedRow) { r.AttemptID = uuid.NewString() },
		func(r *contestJudgedRow) { r.AttemptRevision = 0 },
		func(r *contestJudgedRow) { r.SubmissionID++ },
	} {
		changed := row
		change(&changed)
		if _, err := changed.data(row.SubmissionID, row.AttemptID); err != outbox.ErrInvalid {
			t.Fatal("ineligible practice fact prepared")
		}
	}
}
