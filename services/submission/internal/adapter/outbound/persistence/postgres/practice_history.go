package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"go-judge-system/pkg/contenttrack"
	"strconv"

	"go-judge-system/pkg/outbox"
	"go-judge-system/pkg/practicehistory"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"gorm.io/gorm"
)

// Called after Enqueue on the very same managed transaction. No network work
// follows this short serialization point. Only qualifying transitions contend.
func insertPracticeFact(ctx context.Context, managed *gorm.DB, submissionID int64, attemptID, eventID string) error {
	result := managed.WithContext(ctx).Exec(`WITH next AS (
 UPDATE submission_practice_cursor SET last_position=last_position+1 WHERE singleton RETURNING last_position
 )
 INSERT INTO submission_practice_facts(position,event_id,attempt_id,publication_id,digest)
 SELECT next.last_position,f.event_id,?,p.id,sha256(p.payload)
 FROM next CROSS JOIN outbox_facts f JOIN outbox_publications p ON p.fact_id=f.id
 WHERE f.event_id=? AND f.aggregate_key=? AND f.source=? AND p.destination=? AND p.full_type=? AND p.lane=?`,
		attemptID, eventID, strconv.FormatInt(submissionID, 10), contestJudgedSource, ContestJudgedTopic, ContestJudgedType, ContestJudgedLane)
	if result.Error != nil {
		return outbox.ErrStorage
	}
	if result.RowsAffected != 1 {
		return outbox.ErrInvalid
	}
	return ctx.Err()
}

// QualifiedPracticeFact contains the exact Kafka value. Consumers deduplicate
// by source and event ID and compare the digest on live/recovery overlap.
type QualifiedPracticeFact = practicehistory.Row

type PracticeHistory struct{ primary *gorm.DB }

func NewPracticeHistory(primary *gorm.DB) *PracticeHistory { return &PracticeHistory{primary} }

// Start at zero. Advance only through the last successfully applied position.
// An empty page indicates the current tail, never historical completeness.
func (h *PracticeHistory) ReadQualifiedPracticeFacts(ctx context.Context, after int64, limit int) ([]QualifiedPracticeFact, error) {
	if after < 0 || limit < 1 || limit > 100 {
		return nil, op.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if h == nil || h.primary == nil {
		return nil, op.ErrUnavailable
	}
	type observed struct {
		ValidFact bool
		QualifiedPracticeFact
		Last                  int64
		UserID                string
		ProblemID             int64
		StoredSubmissionID    int64
		StoredAttemptID       string
		Status                string
		Topic, Lane, FullType string
	}
	var observations []observed
	// One PostgreSQL statement observes the committed cursor and retained evidence
	// together. LEFT JOINs preserve corrupt references for explicit rejection.
	// The inner sort selects the page. The joins can reorder it before validation.
	result := h.primary.WithContext(ctx).Raw(`SELECT c.last_position AS last,q.position,q.event_id,q.attempt_id,q.digest,
 p.message_key AS key,p.payload AS value,p.destination AS topic,p.lane,p.full_type,
 s.user_id,s.problem_id,s.id AS stored_submission_id,a.attempt_id AS stored_attempt_id,a.status,
 (f.event_id=q.event_id AND f.producer='submission' AND f.kind='submission' AND f.aggregate_key=p.message_key AND f.source='astracode/submission-service') AS valid_fact
 FROM submission_practice_cursor c
 LEFT JOIN LATERAL (SELECT * FROM submission_practice_facts WHERE position>? OR (position=? AND c.last_position=? AND ?>0) ORDER BY position LIMIT ?) q ON true
 LEFT JOIN outbox_publications p ON p.id=q.publication_id
 LEFT JOIN outbox_facts f ON f.id=p.fact_id
 LEFT JOIN submission_attempts a ON a.attempt_id=q.attempt_id
 LEFT JOIN submissions s ON s.id=a.submission_id
 WHERE c.singleton ORDER BY q.position`, after, after, after, after, limit).Scan(&observations)
	if result.Error != nil || len(observations) == 0 {
		return nil, op.ErrUnavailable
	}
	last := observations[0].Last
	if last < after {
		return nil, op.ErrUnavailable
	}
	tailOnly := after == last && last > 0
	start := after
	expected := last - after
	if tailOnly {
		expected = 1
		start--
	}
	if expected > int64(limit) {
		expected = int64(limit)
	}
	rows := make([]QualifiedPracticeFact, 0, len(observations))
	for _, o := range observations {
		if o.Position == 0 {
			if expected != 0 {
				return nil, op.ErrUnavailable
			}
			continue
		}
		if !o.ValidFact || o.Topic != ContestJudgedTopic || o.Lane != ContestJudgedLane || o.FullType != ContestJudgedType || o.StoredAttemptID != o.AttemptID || o.Status != "ACCEPTED" {
			return nil, op.ErrUnavailable
		}
		var e contestJudgedEnvelope
		if json.Unmarshal(o.Value, &e) != nil || e.Data.UserID != o.UserID || e.Data.ProblemID != o.ProblemID || e.Data.SubmissionID != o.StoredSubmissionID {
			return nil, op.ErrUnavailable
		}
		rows = append(rows, o.QualifiedPracticeFact)
	}
	if int64(len(rows)) != expected {
		return nil, op.ErrUnavailable
	}
	for i, row := range rows {
		var event contestJudgedEnvelope
		if row.Position != start+int64(i)+1 || len(row.Digest) != sha256.Size || sha256.Sum256(row.Value) != [sha256.Size]byte(row.Digest) ||
			json.Unmarshal(row.Value, &event) != nil || event.ID != row.EventID || event.Source != contestJudgedSource || event.Type != ContestJudgedType ||
			event.SpecVersion != "1.0" || event.DataContentType != "application/json" || validateJudgedData(mustPracticeData(event.Data)) != nil || event.Subject != row.Key || strconv.FormatInt(event.Data.SubmissionID, 10) != row.Key || event.Data.AttemptID != row.AttemptID ||
			event.Data.ContestID != "" || event.Data.AdmittedAt != "" || event.Data.Verdict != "accepted" || !contenttrack.Track(event.Data.Track).Valid() {
			return nil, op.ErrUnavailable
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if tailOnly {
		return []QualifiedPracticeFact{}, nil
	}
	return rows, nil
}

func mustPracticeData(d contestJudgedData) []byte { b, _ := json.Marshal(d); return b }
