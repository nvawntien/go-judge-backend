package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"go-judge-system/pkg/contenttrack"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/submission/internal/application/port/outbound"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/gorm"
)

const (
	ContestJudgedType   = "astracode.submission.judged.v1"
	ContestJudgedTopic  = "astracode.submission.events"
	ContestJudgedLane   = "submission-verdict.v1"
	contestJudgedSource = "astracode/submission-service"
)

// ContestJudgedMapping composes with the accepted shared registry. It changes no
// event schema or registry core and does not register/activate a runtime sender.
func ContestJudgedMapping() outbox.Mapping {
	return outbox.Mapping{Producer: "submission", Kind: "submission", Type: ContestJudgedType, Source: contestJudgedSource, Destination: ContestJudgedTopic, Lane: ContestJudgedLane, Cohort: "submission-verdict", KeyFormat: outbox.DecimalKey, ValidateData: validateContestJudgedData}
}

// PracticeJudgedMapping preserves the permanent wire type and lane. Use a
// distinct registry version because the accepted data variants have expanded.
func PracticeJudgedMapping() outbox.Mapping {
	m := ContestJudgedMapping()
	m.ValidateData = validateJudgedData
	return m
}

type contestJudgedData struct {
	UserID          string `json:"user_id"`
	SubmissionID    int64  `json:"submission_id"`
	ProblemID       int64  `json:"problem_id"`
	AttemptID       string `json:"attempt_id"`
	SubmittedAt     string `json:"submitted_at"`
	Verdict         string `json:"verdict"`
	AttemptRevision string `json:"attempt_revision"`
	CompletedAt     string `json:"completed_at"`
	Track           string `json:"track"`
	ContestID       string `json:"contest_id,omitempty"`
	AdmittedAt      string `json:"admitted_at,omitempty"`
}

func judgedTime(s string) bool {
	t, err := time.Parse(time.RFC3339Nano, s)
	return err == nil && !t.IsZero() && t.Year() >= 1 && t.Year() <= 9999 && strings.HasSuffix(s, "Z")
}
func validateContestJudgedData(raw json.RawMessage) error {
	var d contestJudgedData
	if json.Unmarshal(raw, &d) != nil || d.ContestID == "" {
		return outbox.ErrInvalid
	}
	return validateJudgedData(raw)
}
func validateJudgedData(raw json.RawMessage) error {
	var data contestJudgedData
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&data) != nil {
		return outbox.ErrInvalid
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return outbox.ErrInvalid
	}
	revision, err := strconv.ParseInt(data.AttemptRevision, 10, 64)
	status := entity.Status(strings.ToUpper(data.Verdict))
	if !op.CanonicalUUID(data.UserID) || !op.CanonicalUUID(data.AttemptID) || data.SubmissionID <= 0 || data.ProblemID <= 0 || err != nil || revision <= 0 || strconv.FormatInt(revision, 10) != data.AttemptRevision || !entity.IsTerminalStatus(status) || strings.ToLower(string(status)) != data.Verdict || !contenttrack.Track(data.Track).Valid() || !judgedTime(data.SubmittedAt) || !judgedTime(data.CompletedAt) {
		return outbox.ErrInvalid
	}
	if data.ContestID == "" && data.AdmittedAt == "" {
		// Neither null nor empty Contest fields are evidence of practice.
		var fields map[string]json.RawMessage
		if status != entity.StatusAccepted || json.Unmarshal(raw, &fields) != nil {
			return outbox.ErrInvalid
		}
		for key := range fields {
			if strings.EqualFold(key, "contest_id") || strings.EqualFold(key, "admitted_at") {
				return outbox.ErrInvalid
			}
		}
	} else if data.Track != "dsa" || !op.CanonicalUUID(data.ContestID) || !judgedTime(data.AdmittedAt) {
		return outbox.ErrInvalid
	}
	return nil
}

type contestJudgedEnvelope struct {
	SpecVersion     string            `json:"specversion"`
	ID              string            `json:"id"`
	Source          string            `json:"source"`
	Type            string            `json:"type"`
	Subject         string            `json:"subject"`
	Time            string            `json:"time"`
	DataContentType string            `json:"datacontenttype"`
	CorrelationID   string            `json:"correlationid,omitempty"`
	Data            contestJudgedData `json:"data"`
}

type contestJudgedRow struct {
	PracticeTrack           string
	OperationID             string
	ContestID               string
	UserID                  string
	ProblemID               int64
	SubmissionID            int64
	State                   op.State
	Admission               []byte
	OriginalAttemptID       string
	OriginalAttemptRevision int64
	AttemptID               string
	AttemptRevision         int64
	Status                  string
	AttemptStatus           string
	SubmittedAt             time.Time
	CompletedAt             time.Time
}

func (r contestJudgedRow) data(submissionID int64, attemptID string) (contestJudgedData, error) {
	if r.SubmissionID != submissionID || r.AttemptID != attemptID || r.Status != r.AttemptStatus {
		return contestJudgedData{}, outbox.ErrInvalid
	}
	data := contestJudgedData{
		UserID: r.UserID, SubmissionID: r.SubmissionID, ProblemID: r.ProblemID,
		AttemptID: r.AttemptID, AttemptRevision: strconv.FormatInt(r.AttemptRevision, 10),
		SubmittedAt: r.SubmittedAt.UTC().Format(time.RFC3339Nano),
		CompletedAt: r.CompletedAt.UTC().Format(time.RFC3339Nano),
		Verdict:     strings.ToLower(r.Status),
	}
	if r.PracticeTrack != "" {
		if !contenttrack.Track(r.PracticeTrack).Valid() || r.Status != string(entity.StatusAccepted) || r.OperationID != "" || r.ContestID != "" || r.State != "" || len(r.Admission) != 0 || r.OriginalAttemptID != "" || r.OriginalAttemptRevision != 0 {
			return contestJudgedData{}, outbox.ErrInvalid
		}
		data.Track = r.PracticeTrack
	} else {
		binding := op.Binding{OperationID: r.OperationID, ContestID: r.ContestID, UserID: r.UserID, ProblemID: r.ProblemID, SubmissionID: r.SubmissionID}
		var admission op.Admission
		if binding.Validate() != nil || r.State != op.Committed || json.Unmarshal(r.Admission, &admission) != nil || admission.Validate(binding) != nil || !op.CanonicalUUID(r.OriginalAttemptID) || r.OriginalAttemptRevision <= 0 || r.AttemptRevision < r.OriginalAttemptRevision || !entity.IsTerminalStatus(entity.Status(r.Status)) {
			return contestJudgedData{}, outbox.ErrInvalid
		}
		data.Track = "dsa"
		data.ContestID = r.ContestID
		data.AdmittedAt = admission.AdmittedAt.UTC().Format(time.RFC3339Nano)
	}
	raw, err := json.Marshal(data)
	if err != nil || validateJudgedData(raw) != nil {
		return contestJudgedData{}, outbox.ErrInvalid
	}
	return data, nil
}

type contestJudgedPublisher struct {
	store    *shared.Store
	registry *outbox.Registry
	practice bool
}

// NewContestJudgedPublisher requires a store and the exact same shared registry
// containing ContestJudgedMapping. The caller opts in via the result constructor;
// this function installs no schema, listener, producer registration or relay.
func NewContestJudgedPublisher(store *shared.Store, registry *outbox.Registry) outbound.JudgedPublisher {
	return &contestJudgedPublisher{store: store, registry: registry}
}

// NewPracticeAwareJudgedPublisher requires the practice evidence schema.
// The Contest-only constructor remains usable before that migration.
func NewPracticeAwareJudgedPublisher(store *shared.Store, registry *outbox.Registry) outbound.JudgedPublisher {
	return &contestJudgedPublisher{store: store, registry: registry, practice: true}
}

func (p *contestJudgedPublisher) PublishJudged(ctx context.Context, submissionID int64, attemptID string) (err error) {
	latch, ok := ctx.Value(submissionPublicationFailureKey{}).(*submissionPublicationFailure)
	if !ok || latch == nil {
		return outbox.ErrInvalid
	}
	// Validation/query failures also poison this transaction if a future caller
	// ignores them. The existing Enqueue bridge handles the actual storage failure.
	defer func() {
		if err != nil && latch.err == nil {
			latch.err = err
		}
	}()
	if latch.err != nil {
		return latch.err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	managed, ok := ctx.Value(txKey{}).(*gorm.DB)
	if !ok || managed == nil || submissionID <= 0 || p.store == nil || p.registry == nil {
		return outbox.ErrInvalid
	}
	var row contestJudgedRow
	// The caller already locks submissions; COMMITTED operation binding is
	// immutable. Do not lock operation here and reverse Commit's lock order.
	query := managed.WithContext(ctx).Raw(`SELECT o.operation_id,o.contest_id,o.user_id,o.problem_id,o.submission_id,o.state,o.admission,
 o.attempt_id AS original_attempt_id,oa.id AS original_attempt_revision,
 s.current_attempt_id AS attempt_id,a.id AS attempt_revision,s.status,a.status AS attempt_status,
 s.created_at AS submitted_at,a.updated_at AS completed_at
 FROM contest_submission_operations o
 LEFT JOIN submissions s ON s.id=o.submission_id AND s.user_id=o.user_id::text AND s.problem_id=o.problem_id
 LEFT JOIN submission_attempts oa ON oa.submission_id=s.id AND oa.attempt_id=o.attempt_id::text
 LEFT JOIN submission_attempts a ON a.submission_id=s.id AND a.attempt_id=s.current_attempt_id
 WHERE o.submission_id=?`, submissionID).Scan(&row)
	// Only consult verified practice metadata after ruling out any Contest
	// operation under the submission lock. NULL legacy tracks cannot qualify.
	practice := p.practice && query.Error == nil && query.RowsAffected == 0
	if practice {
		query = managed.WithContext(ctx).Raw(`SELECT s.id AS submission_id,s.user_id,s.problem_id,s.practice_track,
 s.current_attempt_id AS attempt_id,a.id AS attempt_revision,s.status,a.status AS attempt_status,
 s.created_at AS submitted_at,a.updated_at AS completed_at
 FROM submissions s
 LEFT JOIN submission_attempts a ON a.submission_id=s.id AND a.attempt_id=s.current_attempt_id
 WHERE s.id=? AND s.practice_track IN ('dsa','beyond-leetcode') AND s.status=?`, submissionID, entity.StatusAccepted).Scan(&row)
	}
	if query.Error != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return outbox.ErrStorage
	}
	if query.RowsAffected == 0 {
		return ctx.Err()
	}
	prepared, err := prepareContestJudged(ctx, p.registry, row, submissionID, attemptID)
	if err != nil {
		return err
	}
	if err := EnqueueSubmissionPublication(ctx, p.store, prepared); err != nil {
		return err
	}
	if practice {
		return insertPracticeFact(ctx, managed, submissionID, attemptID, prepared.Records()[0].Fact.EventID)
	}
	return ctx.Err()
}

func prepareContestJudged(ctx context.Context, registry *outbox.Registry, row contestJudgedRow, submissionID int64, attemptID string) (outbox.Prepared, error) {
	if err := ctx.Err(); err != nil {
		return outbox.Prepared{}, err
	}
	data, err := row.data(submissionID, attemptID)
	if err != nil {
		return outbox.Prepared{}, err
	}
	eventID, publicationID, factID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	key := strconv.FormatInt(submissionID, 10)
	event := contestJudgedEnvelope{SpecVersion: "1.0", ID: eventID, Source: contestJudgedSource, Type: ContestJudgedType, Subject: key, Time: data.CompletedAt, DataContentType: "application/json", Data: data}
	// Preserve only known request provenance, never promote legacy AttemptID fallback.
	if correlation, provenance := requestctx.Correlation(ctx); provenance != "" && provenance != "legacy_attempt" && op.CanonicalUUID(correlation) {
		event.CorrelationID = correlation
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return outbox.Prepared{}, outbox.ErrInvalid
	}
	prepared, err := registry.Prepare(outbox.Fact{ID: factID, EventID: eventID, Producer: "submission", Kind: "submission", AggregateKey: key, Source: contestJudgedSource, Time: row.CompletedAt.UTC()}, []outbox.Input{{ID: publicationID, Type: ContestJudgedType, Destination: ContestJudgedTopic, Key: key, Lane: ContestJudgedLane, Payload: payload}})
	if err != nil {
		return outbox.Prepared{}, err
	}
	return prepared, ctx.Err()
}
