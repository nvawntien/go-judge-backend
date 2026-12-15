package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"go-judge-system/pkg/practicehistory"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"strconv"
)

// ReadContestActivity uses the sparse attempt revision, including later judged
// attempts. It never advances the separate, gap-free practice cursor.
func (h *PracticeHistory) ReadContestActivity(ctx context.Context, after int64, limit int) ([]practicehistory.Row, error) {
	if after < 0 || limit < 1 || limit > 100 {
		return nil, op.ErrInvalid
	}
	if h == nil || h.primary == nil {
		return nil, op.ErrUnavailable
	}
	type observation struct {
		ContestRow contestJudgedRow `gorm:"embedded"`
		EventID    string
		Payload    []byte
	}
	var results []observation
	err := h.primary.WithContext(ctx).Raw(`SELECT o.operation_id,o.contest_id,o.user_id,o.problem_id,o.submission_id,o.state,o.admission,
 o.attempt_id AS original_attempt_id,oa.id AS original_attempt_revision,
 a.attempt_id,a.id AS attempt_revision,a.status,a.status AS attempt_status,
 s.created_at AS submitted_at,a.updated_at AS completed_at,f.event_id,p.payload
 FROM contest_submission_operations o
 JOIN submissions s ON s.id=o.submission_id AND s.user_id=o.user_id::text AND s.problem_id=o.problem_id
 JOIN submission_attempts oa ON oa.submission_id=s.id AND oa.attempt_id=o.attempt_id::text
 JOIN submission_attempts a ON a.submission_id=s.id
 JOIN outbox_facts f ON f.aggregate_key=s.id::text AND f.producer='submission' AND f.kind='submission' AND f.source=?
 JOIN outbox_publications p ON p.fact_id=f.id AND p.message_key=f.aggregate_key AND p.destination=? AND p.lane=? AND p.full_type=?
 AND convert_from(p.payload,'UTF8')::jsonb->'data'->>'attempt_id'=a.attempt_id
 WHERE o.state='COMMITTED' AND a.id>? ORDER BY a.id LIMIT ?`, contestJudgedSource, ContestJudgedTopic, ContestJudgedLane, ContestJudgedType, after, limit).Scan(&results).Error
	if err != nil {
		return nil, op.ErrUnavailable
	}
	rows := make([]practicehistory.Row, 0, len(results))
	for _, o := range results {
		r := o.ContestRow
		expected, err := r.data(r.SubmissionID, r.AttemptID)
		var event contestJudgedEnvelope
		key := strconv.FormatInt(r.SubmissionID, 10)
		if err != nil || r.AttemptRevision <= after || json.Unmarshal(o.Payload, &event) != nil ||
			event.ID != o.EventID || event.Subject != key || event.SpecVersion != "1.0" || event.Source != contestJudgedSource || event.Type != ContestJudgedType ||
			event.Time != expected.CompletedAt || event.DataContentType != "application/json" || event.Data != expected {
			return nil, op.ErrUnavailable
		}
		digest := sha256.Sum256(o.Payload)
		rows = append(rows, practicehistory.Row{Position: r.AttemptRevision, Key: key, EventID: o.EventID, AttemptID: r.AttemptID, Value: o.Payload, Digest: digest[:]})
		after = r.AttemptRevision
	}
	return rows, ctx.Err()
}
