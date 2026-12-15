package postgres

import (
	"context"
	"database/sql"
	"encoding/json"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

type FinalizationPublisher func(context.Context, *sql.Tx, domain.FinalizationPublication) error

func NewLifecycleStore(db *sql.DB, p *Publisher) *Store {
	return &Store{db: db, publishRegistration: p.Registration, publishReminder: p.Reminder, publishFinalization: p.Finalization, publishRating: p.RatingCompletion}
}

var _ application.ResultsTx = (*transaction)(nil)
var _ application.MetadataTx = (*transaction)(nil)

func (t *transaction) Metadata() (*domain.Metadata, error) {
	return readBody[domain.Metadata](t, `SELECT body FROM contest_metadata WHERE contest_id=$1`, t.contestID)
}
func (t *transaction) SaveMetadata(v domain.Metadata) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	result, err := t.tx.ExecContext(t.ctx, `INSERT INTO contest_metadata(contest_id,body) VALUES($1,$2::jsonb)
 ON CONFLICT(contest_id) DO UPDATE SET body=EXCLUDED.body
 WHERE (contest_metadata.body->'RatingReleaseID') IS NOT DISTINCT FROM (EXCLUDED.body->'RatingReleaseID')
 AND (contest_metadata.body->'TabSwitchRule') IS NOT DISTINCT FROM (EXCLUDED.body->'TabSwitchRule')
 AND (contest_metadata.body->'CreatedAt') IS NOT DISTINCT FROM (EXCLUDED.body->'CreatedAt')`, t.contestID, string(raw))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return application.ErrConflict
	}
	return nil
}
func (t *transaction) Admissions() ([]domain.Admission, error) {
	return readBodies[domain.Admission](t, `SELECT body FROM contest_admissions WHERE contest_id=$1 ORDER BY operation_id`, t.contestID)
}
func (t *transaction) Participants() ([]string, error) {
	rows, err := t.tx.QueryContext(t.ctx, `SELECT user_id::text FROM contest_registrations WHERE contest_id=$1 ORDER BY user_id`, t.contestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}
func (t *transaction) Projections() ([]domain.StandingSubmission, error) {
	return readBodies[domain.StandingSubmission](t, `SELECT body FROM contest_submission_projections WHERE contest_id=$1 ORDER BY submission_id`, t.contestID)
}
func (t *transaction) Projection(id int64) (*domain.StandingSubmission, error) {
	return readBody[domain.StandingSubmission](t, `SELECT body FROM contest_submission_projections WHERE contest_id=$1 AND submission_id=$2`, t.contestID, id)
}
func (t *transaction) SaveProjection(v domain.StandingSubmission) error {
	return t.writeBody(v, `INSERT INTO contest_submission_projections(contest_id,submission_id,body) VALUES($1,$2,$3::jsonb) ON CONFLICT(contest_id,submission_id) DO UPDATE SET body=EXCLUDED.body`, t.contestID, v.SubmissionID)
}
func (t *transaction) ReceivedFact(id string) (*domain.JudgedFact, error) {
	return readBody[domain.JudgedFact](t, `SELECT body FROM contest_judged_receipts WHERE event_id=$1`, id)
}
func (t *transaction) SaveFact(v domain.JudgedFact) error {
	return t.writeBody(v, `INSERT INTO contest_judged_receipts(event_id,contest_id,body) VALUES($1,$2,$3::jsonb)`, v.ID, t.contestID)
}
func (t *transaction) SaveCorrection(v domain.ResultCorrection) error {
	return t.writeBody(v, `INSERT INTO contest_result_corrections(event_id,contest_id,body) VALUES($1,$2,$3::jsonb) ON CONFLICT(event_id) DO NOTHING`, v.ID, t.contestID)
}
func (t *transaction) FrozenOperation(id string) (*domain.ReconciledOperation, error) {
	return readBody[domain.ReconciledOperation](t, `SELECT body FROM contest_admission_reconciliations WHERE contest_id=$1 AND operation_id=$2`, t.contestID, id)
}
func (t *transaction) Facts() ([]domain.JudgedFact, error) {
	return readBodies[domain.JudgedFact](t, `SELECT body FROM contest_judged_receipts WHERE contest_id=$1 ORDER BY event_id`, t.contestID)
}
func (t *transaction) Corrections(limit, offset int) ([]domain.ResultCorrection, int64, error) {
	var total int64
	if err := t.tx.QueryRowContext(t.ctx, `SELECT count(*) FROM contest_result_corrections WHERE contest_id=$1`, t.contestID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := readBodies[domain.ResultCorrection](t, `SELECT body FROM contest_result_corrections WHERE contest_id=$1 ORDER BY event_id LIMIT $2 OFFSET $3`, t.contestID, limit, offset)
	return rows, total, err
}
func (t *transaction) ResultState() (domain.ResultState, error) {
	state, err := readBody[domain.ResultState](t, `SELECT body FROM contest_result_states WHERE contest_id=$1`, t.contestID)
	if state == nil {
		return domain.ResultState{}, err
	}
	return *state, err
}
func (t *transaction) SaveResultState(v domain.ResultState) error {
	return t.writeBody(v, `INSERT INTO contest_result_states(contest_id,finalized,body) VALUES($1,$2,$3::jsonb) ON CONFLICT(contest_id) DO UPDATE SET finalized=EXCLUDED.finalized,body=EXCLUDED.body`, t.contestID, v.Finalized)
}
func (t *transaction) SaveReconciliation(snapshot string, v domain.ReconciledOperation) error {
	return t.writeBody(v, `INSERT INTO contest_admission_reconciliations(contest_id,operation_id,snapshot_id,body) VALUES($1,$2,$3,$4::jsonb)`, t.contestID, v.Binding.OperationID, snapshot)
}
func (t *transaction) PublishFinalization(v domain.FinalizationPublication) error {
	if t.publishFinalization == nil {
		return application.ErrUnavailable
	}
	return t.publishFinalization(t.ctx, t.tx, v)
}

func readBodies[T any](t *transaction, query string, args ...any) ([]T, error) {
	rows, err := t.tx.QueryContext(t.ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []T{}
	for rows.Next() {
		var raw []byte
		var value T
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}
