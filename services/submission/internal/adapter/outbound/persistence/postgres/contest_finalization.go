package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/submission/internal/application/port/outbound"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/gorm"
)

type contestFinalizationRepository struct{ primary *gorm.DB }

// NewContestFinalizationRepository requires the owning write primary and the
// separately installed candidate schema. It never installs schema at runtime.
func NewContestFinalizationRepository(primary *gorm.DB) outbound.ContestFinalizationRepository {
	return &contestFinalizationRepository{primary: primary}
}

func (r *contestFinalizationRepository) FinalizationSnapshot(ctx context.Context, request op.FinalizationRequest) (op.FinalizationSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return op.FinalizationSnapshot{}, err
	}
	request, err := op.NewFinalizationRequest(request.RequestID, request.ContestID, request.Admissions)
	if err != nil {
		return op.FinalizationSnapshot{}, err
	}
	digest, err := request.Digest()
	if err != nil {
		return op.FinalizationSnapshot{}, err
	}
	if _, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return op.FinalizationSnapshot{}, op.ErrUnavailable
	}
	if r == nil || r.primary == nil {
		return op.FinalizationSnapshot{}, op.ErrUnavailable
	}
	// Also reject a transaction supplied as the primary: neither a savepoint nor
	// an enclosing commit can establish the independently durable anchor.
	if _, ok := r.primary.Statement.ConnPool.(gorm.TxCommitter); ok {
		return op.FinalizationSnapshot{}, op.ErrUnavailable
	}
	db := r.primary.WithContext(ctx)
	// Deliberately autocommit, before the observation transaction. Context bounds
	// this insert's unique-key wait as well as all subsequent work.
	err = db.Exec(`INSERT INTO contest_submission_finalizations (request_id,contest_id,manifest_digest)
 VALUES (?,?,?) ON CONFLICT DO NOTHING`, request.RequestID, request.ContestID, digest).Error
	if err != nil {
		return op.FinalizationSnapshot{}, contestDBError(ctx, err)
	}
	var result op.FinalizationSnapshot
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`SET LOCAL lock_timeout = '2s'`).Error; err != nil {
			return err
		}
		if err := tx.Exec(`SET LOCAL statement_timeout = '2s'`).Error; err != nil {
			return err
		}
		var saved struct {
			ContestID      string
			ManifestDigest string
			Result         []byte
			Cutoff         time.Time
		}
		// This is the first snapshot-taking statement. The cutoff therefore belongs
		// to the same observation used by every resolver chunk, including empty sets.
		locked := tx.Raw(`SELECT contest_id,manifest_digest,result,statement_timestamp() AS cutoff
 FROM contest_submission_finalizations WHERE request_id=? FOR UPDATE`, request.RequestID).Scan(&saved)
		if locked.Error != nil {
			return locked.Error
		}
		if locked.RowsAffected != 1 || saved.ContestID != request.ContestID || saved.ManifestDigest != digest {
			return op.ErrConflict
		}
		if len(saved.Result) != 0 {
			if json.Unmarshal(saved.Result, &result) != nil || !result.Complete || result.Validate(request) != nil {
				return op.ErrUnavailable
			}
			return ctx.Err()
		}
		result = op.FinalizationSnapshot{RequestID: request.RequestID, ContestID: request.ContestID}
		operations := make([]op.FinalizedOperation, 0, len(request.Admissions))
		ready := true
		resolver := &contestOperationRepository{primary: r.primary}
		for start := 0; start < len(request.Admissions); start += op.MaxBatch {
			end := min(start+op.MaxBatch, len(request.Admissions))
			bindings := make([]op.Binding, end-start)
			for i := range bindings {
				bindings[i] = request.Admissions[start+i].Binding
			}
			rows, err := resolver.resolveBatch(ctx, bindings, tx, nil)
			if err != nil {
				return err
			}
			for i, row := range rows {
				item := op.FinalizedOperation{Snapshot: row}
				switch row.State {
				case op.Aborted:
					item.FenceID = bindings[i].OperationID
				case op.Committed:
					if row.Admission == nil || !row.Admission.Equal(request.Admissions[start+i]) {
						return op.ErrConflict
					}
					if !entity.IsTerminalStatus(row.Status) {
						ready = false
					}
				default:
					ready = false
				}
				operations = append(operations, item)
			}
		}
		if !ready {
			return ctx.Err()
		}
		snapshotID, err := uuid.NewRandom()
		if err != nil {
			return op.ErrUnavailable
		}
		result.SnapshotID = snapshotID.String()
		result.Cutoff, result.Complete, result.Operations = saved.Cutoff.UTC(), true, operations
		if result.Validate(request) != nil {
			return op.ErrUnavailable
		}
		payload, err := json.Marshal(result)
		if err != nil {
			return op.ErrUnavailable
		}
		updated := tx.Exec(`UPDATE contest_submission_finalizations SET result=?::jsonb WHERE request_id=? AND result IS NULL`, string(payload), request.RequestID)
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return op.ErrUnavailable
		}
		return ctx.Err()
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		if ctx.Err() == nil && errors.Is(err, op.ErrConflict) {
			return op.FinalizationSnapshot{}, op.ErrConflict
		}
		return op.FinalizationSnapshot{}, contestDBError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return op.FinalizationSnapshot{}, err
	}
	return result, nil
}
