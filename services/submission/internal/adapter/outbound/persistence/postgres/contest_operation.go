package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go-judge-system/services/submission/internal/application/port/outbound"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type contestOperationDAO struct {
	OperationID  string `gorm:"primaryKey"`
	ContestID    string
	UserID       string
	ProblemID    int64
	SubmissionID int64
	RequestHash  string
	AttemptID    string
	ProblemTitle string
	ProblemSlug  string
	Username     string
	PreparedAt   time.Time
	State        op.State
	Admission    []byte `gorm:"type:jsonb"`
}

func (contestOperationDAO) TableName() string { return "contest_submission_operations" }

type contestOperationRepository struct{ primary *gorm.DB }

// NewContestOperationRepository must receive the owning write-primary connection,
// never a replica. Candidate SQL must be installed by the migration/fixture owner.
func NewContestOperationRepository(primary *gorm.DB) outbound.ContestOperationRepository {
	return &contestOperationRepository{primary: primary}
}
func contestDBError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return op.ErrUnavailable
	}
	return nil
}
func contestOperationEntity(d contestOperationDAO) (*op.Operation, error) {
	o := &op.Operation{Binding: op.Binding{OperationID: d.OperationID, ContestID: d.ContestID, UserID: d.UserID, ProblemID: d.ProblemID, SubmissionID: d.SubmissionID}, RequestHash: d.RequestHash, AttemptID: d.AttemptID, Metadata: op.Metadata{ProblemTitle: d.ProblemTitle, ProblemSlug: d.ProblemSlug, Username: d.Username}, PreparedAt: d.PreparedAt, State: d.State}
	if o.Binding.Validate() != nil || !op.CanonicalUUID(o.AttemptID) || o.PreparedAt.IsZero() || len(o.RequestHash) != 64 {
		return nil, op.ErrUnavailable
	}
	if len(d.Admission) > 0 {
		var a op.Admission
		if json.Unmarshal(d.Admission, &a) != nil || a.Validate(o.Binding) != nil {
			return nil, op.ErrUnavailable
		}
		o.Admission = &a
	}
	if o.State != op.Prepared && o.State != op.Committed && o.State != op.Aborted {
		return nil, op.ErrUnavailable
	}
	if (o.State == op.Committed) != (o.Admission != nil) || (o.State == op.Committed && o.Metadata.Validate() != nil) {
		return nil, op.ErrUnavailable
	}
	return o, nil
}
func (r *contestOperationRepository) read(ctx context.Context, id string, lock bool) (*op.Operation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !op.CanonicalUUID(id) {
		return nil, op.ErrInvalid
	}
	if lock {
		if _, ok := ctx.Value(txKey{}).(*gorm.DB); !ok {
			return nil, op.ErrUnavailable
		}
	}
	db := getDB(ctx, r.primary).WithContext(ctx)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var d contestOperationDAO
	err := db.Where("operation_id = ?", id).Take(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, contestDBError(ctx, nil)
	}
	if err != nil {
		return nil, contestDBError(ctx, err)
	}
	result, err := contestOperationEntity(d)
	if err != nil {
		return nil, err
	}
	return result, contestDBError(ctx, nil)
}
func (r *contestOperationRepository) Get(ctx context.Context, id string) (*op.Operation, error) {
	return r.read(ctx, id, false)
}
func (r *contestOperationRepository) Lock(ctx context.Context, id string) (*op.Operation, error) {
	return r.read(ctx, id, true)
}

func (r *contestOperationRepository) Prepare(ctx context.Context, req op.Request, username string, attemptID string) (*op.Operation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	hash, err := req.Hash()
	if err != nil {
		return nil, err
	}
	if len(username) > 255 {
		return nil, op.ErrInvalid
	}
	if !op.CanonicalUUID(attemptID) {
		return nil, op.ErrInvalid
	}
	// Prepare must commit independently before any external admission call.
	if _, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return nil, op.ErrUnavailable
	}
	err = r.primary.WithContext(ctx).Exec(`INSERT INTO contest_submission_operations
 (operation_id,contest_id,user_id,problem_id,submission_id,request_hash,attempt_id,username,prepared_at,state)
 VALUES (?, ?, ?, ?, nextval(pg_get_serial_sequence('submissions','id')), ?, ?, ?, clock_timestamp(), 'PREPARED')
 ON CONFLICT (operation_id) DO NOTHING`, req.OperationID, req.ContestID, req.UserID, req.ProblemID, hash, attemptID, username).Error
	if err != nil {
		return nil, contestDBError(ctx, err)
	}
	result, err := r.Get(ctx, req.OperationID)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, op.ErrUnavailable
	}
	if err := result.Check(req); err != nil {
		return nil, err
	}
	return result, contestDBError(ctx, nil)
}

func (r *contestOperationRepository) MarkCommitted(ctx context.Context, operation op.Operation, evidence op.Admission, metadata op.Metadata) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := evidence.Validate(operation.Binding); err != nil {
		return err
	}
	locked, err := r.Lock(ctx, operation.OperationID)
	if err != nil {
		return err
	}
	if locked == nil {
		return op.ErrUnavailable
	}
	if locked.Binding != operation.Binding || locked.RequestHash != operation.RequestHash || locked.AttemptID != operation.AttemptID {
		return op.ErrConflict
	}
	if locked.State == op.Aborted {
		return op.ErrAborted
	}
	if locked.State == op.Committed {
		if locked.Admission == nil || !locked.Admission.Equal(evidence) {
			return op.ErrConflict
		}
		return ctx.Err()
	}
	if err := metadata.Validate(); err != nil {
		return err
	}
	if metadata.Username != locked.Metadata.Username {
		return op.ErrConflict
	}
	payload, err := json.Marshal(evidence)
	if err != nil {
		return op.ErrInvalid
	}
	result := getDB(ctx, r.primary).WithContext(ctx).Model(&contestOperationDAO{}).Where("operation_id = ? AND state = 'PREPARED'", operation.OperationID).Updates(map[string]any{"state": op.Committed, "admission": string(payload), "problem_title": metadata.ProblemTitle, "problem_slug": metadata.ProblemSlug})
	if result.Error != nil {
		return contestDBError(ctx, result.Error)
	}
	if result.RowsAffected != 1 {
		return op.ErrUnavailable
	}
	return ctx.Err()
}

func (r *contestOperationRepository) Abort(ctx context.Context, binding op.Binding) (op.State, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := binding.Validate(); err != nil {
		return "", err
	}
	// An outer transaction cannot authorize terminal evidence before its commit.
	if _, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return "", op.ErrUnavailable
	}
	state := op.Unknown
	err := NewTransactionManager(r.primary).ExecuteInTx(ctx, func(txCtx context.Context) error {
		row, err := r.Lock(txCtx, binding.OperationID)
		if err != nil {
			return err
		}
		if row == nil {
			return txCtx.Err()
		}
		if row.Binding != binding {
			return op.ErrConflict
		}
		state = row.State
		if row.State == op.Prepared {
			result := getDB(txCtx, r.primary).WithContext(txCtx).Model(&contestOperationDAO{}).Where("operation_id = ? AND state = 'PREPARED'", binding.OperationID).Update("state", op.Aborted)
			if result.Error != nil {
				return op.ErrUnavailable
			}
			if result.RowsAffected != 1 {
				return op.ErrUnavailable
			}
			state = op.Aborted
		}
		return txCtx.Err()
	})
	if err != nil {
		if errors.Is(err, op.ErrConflict) {
			return "", op.ErrConflict
		}
		return "", contestDBError(ctx, err)
	}
	return state, contestDBError(ctx, nil)
}

func (r *contestOperationRepository) ResolveBatch(ctx context.Context, bindings []op.Binding) ([]op.Snapshot, error) {
	return r.resolveBatch(ctx, bindings, r.primary, nil)
}
func (r *contestOperationRepository) resolveBatch(ctx context.Context, bindings []op.Binding, db *gorm.DB, observed *time.Time) ([]op.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(bindings) == 0 || len(bindings) > op.MaxBatch {
		return nil, op.ErrInvalid
	}
	values := make([]string, len(bindings))
	args := make([]any, 0, len(bindings)*2)
	for i, b := range bindings {
		if err := b.Validate(); err != nil {
			return nil, err
		}
		values[i] = "(?::integer, ?::uuid)"
		args = append(args, i, b.OperationID)
	}
	type row struct {
		ObservedAt              time.Time
		Ordinal                 int
		OperationID             *string
		ContestID               string
		UserID                  string
		ProblemID               int64
		SubmissionID            int64
		State                   op.State
		Admission               []byte
		ReceivedAt              *time.Time
		AttemptID               *string
		AttemptRevision         *int64
		OriginalAttemptRevision *int64
		Status                  string
		AttemptStatus           string
		AttemptUpdatedAt        *time.Time
	}
	var rows []row
	// A single statement gives a coherent snapshot of every operation, current
	// attempt and result state, including while rejudge/result transactions commit.
	query := fmt.Sprintf(`WITH wanted(ordinal,operation_id) AS (VALUES %s)
 SELECT statement_timestamp() AS observed_at,w.ordinal,o.operation_id,o.contest_id,o.user_id,o.problem_id,o.submission_id,o.state,o.admission,
 s.created_at AS received_at,s.current_attempt_id AS attempt_id,a.id AS attempt_revision,oa.id AS original_attempt_revision,
 COALESCE(s.status,'') AS status,COALESCE(a.status,'') AS attempt_status,a.updated_at AS attempt_updated_at
 FROM wanted w LEFT JOIN contest_submission_operations o ON o.operation_id=w.operation_id
 LEFT JOIN submissions s ON o.state='COMMITTED' AND s.id=o.submission_id AND s.user_id=o.user_id::text AND s.problem_id=o.problem_id
 LEFT JOIN submission_attempts oa ON oa.submission_id=s.id AND oa.attempt_id=o.attempt_id::text
 LEFT JOIN submission_attempts a ON a.submission_id=s.id AND a.attempt_id=s.current_attempt_id
 ORDER BY w.ordinal`, strings.Join(values, ","))
	if err := db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, contestDBError(ctx, err)
	}
	if len(rows) != len(bindings) {
		return nil, op.ErrUnavailable
	}
	if observed != nil {
		*observed = rows[0].ObservedAt.UTC()
	}
	result := make([]op.Snapshot, len(rows))
	for i, row := range rows {
		b := bindings[i]
		snapshot := op.Snapshot{Binding: b, State: op.Unknown}
		if row.Ordinal != i {
			return nil, op.ErrUnavailable
		}
		if row.OperationID != nil {
			stored := op.Binding{OperationID: *row.OperationID, ContestID: row.ContestID, UserID: row.UserID, ProblemID: row.ProblemID, SubmissionID: row.SubmissionID}
			if stored != b {
				return nil, op.ErrConflict
			}
			switch row.State {
			case op.Prepared:
				snapshot.State = op.InFlight
			case op.Aborted:
				snapshot.State = op.Aborted
			case op.Committed:
				var admission op.Admission
				if json.Unmarshal(row.Admission, &admission) != nil || admission.Validate(b) != nil || row.ReceivedAt == nil || row.AttemptID == nil || !op.CanonicalUUID(*row.AttemptID) || row.AttemptRevision == nil || *row.AttemptRevision <= 0 || row.OriginalAttemptRevision == nil || *row.OriginalAttemptRevision <= 0 || *row.AttemptRevision < *row.OriginalAttemptRevision || row.AttemptUpdatedAt == nil {
					return nil, op.ErrUnavailable
				}
				status, ok := entity.ParseStatus(row.Status)
				if !ok {
					return nil, op.ErrUnavailable
				}
				snapshot.State = op.Committed
				snapshot.Admission = &admission
				snapshot.ReceivedAt = row.ReceivedAt.UTC()
				snapshot.AttemptID = *row.AttemptID
				snapshot.AttemptRevision = *row.AttemptRevision
				snapshot.Status = status
				if entity.IsTerminalStatus(status) {
					if row.AttemptStatus != row.Status {
						return nil, op.ErrUnavailable
					}
					snapshot.Verdict = status
					completed := row.AttemptUpdatedAt.UTC()
					snapshot.CompletedAt = &completed
				}
			default:
				return nil, op.ErrUnavailable
			}
		}
		if err := snapshot.Validate(b); err != nil {
			return nil, err
		}
		result[i] = snapshot
	}
	return result, contestDBError(ctx, nil)
}

// ReconcileBatch serializes equal request UUIDs through a unique row, then saves
// a single-statement snapshot and its primary statement timestamp atomically.
func (r *contestOperationRepository) ReconcileBatch(ctx context.Context, id string, bindings []op.Binding) (op.Reconciliation, error) {
	if err := ctx.Err(); err != nil {
		return op.Reconciliation{}, err
	}
	if !op.CanonicalUUID(id) {
		return op.Reconciliation{}, op.ErrInvalid
	}
	digest, err := op.BindingDigest(bindings)
	if err != nil {
		return op.Reconciliation{}, err
	}
	if _, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return op.Reconciliation{}, op.ErrUnavailable
	}
	var result op.Reconciliation
	err = NewTransactionManager(r.primary).ExecuteInTx(ctx, func(txCtx context.Context) error {
		db := getDB(txCtx, r.primary).WithContext(txCtx)
		if err := db.Exec(`INSERT INTO contest_submission_reconciliations (request_id,binding_digest) VALUES (?,?) ON CONFLICT (request_id) DO NOTHING`, id, digest).Error; err != nil {
			return op.ErrUnavailable
		}
		var saved struct {
			BindingDigest string
			Result        []byte
		}
		if err := db.Raw(`SELECT binding_digest,result FROM contest_submission_reconciliations WHERE request_id=? FOR UPDATE`, id).Scan(&saved).Error; err != nil {
			return op.ErrUnavailable
		}
		if saved.BindingDigest != digest {
			return op.ErrConflict
		}
		if len(saved.Result) != 0 {
			if json.Unmarshal(saved.Result, &result) != nil || result.EvidenceID != id || result.ObservedAt.IsZero() || len(result.Items) != len(bindings) {
				return op.ErrUnavailable
			}
			for i, item := range result.Items {
				if item.Validate(bindings[i]) != nil {
					return op.ErrUnavailable
				}
			}
			return txCtx.Err()
		}
		result.EvidenceID = id
		result.Items, err = r.resolveBatch(txCtx, bindings, db, &result.ObservedAt)
		if err != nil {
			return err
		}
		payload, err := json.Marshal(result)
		if err != nil {
			return op.ErrUnavailable
		}
		updated := db.Exec(`UPDATE contest_submission_reconciliations SET result=?::jsonb WHERE request_id=? AND result IS NULL`, string(payload), id)
		if updated.Error != nil || updated.RowsAffected != 1 {
			return op.ErrUnavailable
		}
		return txCtx.Err()
	})
	if err != nil {
		if errors.Is(err, op.ErrConflict) {
			return op.Reconciliation{}, op.ErrConflict
		}
		return op.Reconciliation{}, contestDBError(ctx, err)
	}
	return result, contestDBError(ctx, nil)
}
