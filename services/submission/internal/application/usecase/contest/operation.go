// Package contest composes contest admission with the existing submission pipeline.
package contest

import (
	"context"
	"errors"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/application/usecase/submissionwrite"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
)

type Operations struct {
	operations  outbound.ContestOperationRepository
	tx          outbound.TransactionManager
	submissions outbound.SubmissionRepository
	attempts    outbound.SubmissionAttemptRepository
	publisher   outbound.JudgePublisher
	ids         outbound.AttemptIDGenerator
	problems    outbound.ContestProblemReader
	admission   outbound.ContestAdmissionClient
}

func NewOperations(operations outbound.ContestOperationRepository, tx outbound.TransactionManager, submissions outbound.SubmissionRepository, attempts outbound.SubmissionAttemptRepository, publisher outbound.JudgePublisher, ids outbound.AttemptIDGenerator, problems outbound.ContestProblemReader, admission outbound.ContestAdmissionClient) *Operations {
	return &Operations{operations, tx, submissions, attempts, publisher, ids, problems, admission}
}

func authorize(claims auth.Claims, req op.Request) error {
	if !op.CanonicalUUID(claims.UserID) || !claims.Role.AtLeast(rbac.RoleUser) || claims.UserID != req.UserID {
		return op.ErrUnauthorized
	}
	return req.Validate()
}
func safe(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		return nil
	}
	for _, known := range []error{op.ErrInvalid, op.ErrConflict, op.ErrAborted, op.ErrUnauthorized} {
		if errors.Is(err, known) {
			return known
		}
	}
	return op.ErrUnavailable
}

// Prepare persists stable numeric submission and attempt identities before RPC.
// Claims must originate from existing trusted gateway/session validation.
func (u *Operations) Prepare(ctx context.Context, claims auth.Claims, req op.Request) (*op.Operation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := authorize(claims, req); err != nil {
		return nil, err
	}
	existing, err := u.operations.Get(ctx, req.OperationID)
	if err != nil {
		return nil, safe(ctx, err)
	}
	if existing != nil {
		if err := existing.Check(req); err != nil {
			return nil, err
		}
		if existing.State == op.Aborted {
			return nil, op.ErrAborted
		}
		return existing, safe(ctx, nil)
	}
	attemptID := u.ids.NewAttemptID()
	if !op.CanonicalUUID(attemptID) {
		return nil, op.ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result, err := u.operations.Prepare(ctx, req, claims.Username, attemptID)
	if err != nil {
		return nil, safe(ctx, err)
	}
	if result.State == op.Aborted {
		return nil, op.ErrAborted
	}
	return result, safe(ctx, nil)
}

// Execute performs one bounded admission RPC and one commit. Uncertain replies
// never cause a replacement operation or a fallback to practice submission.
func (u *Operations) Execute(ctx context.Context, claims auth.Claims, req op.Request) (*entity.Submission, error) {
	prepared, err := u.Prepare(ctx, claims, req)
	if err != nil {
		return nil, err
	}
	if prepared.State == op.Committed && prepared.Admission != nil {
		return u.Commit(ctx, claims, req, *prepared.Admission)
	}
	rpcCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	evidence, err := u.admission.AdmitSubmission(rpcCtx, prepared.Binding)
	rpcErr := rpcCtx.Err()
	cancel()
	if rpcErr != nil {
		return nil, safe(ctx, op.ErrUnavailable)
	}
	if err != nil {
		return nil, safe(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return u.Commit(ctx, claims, req, evidence)
}

// Commit only accepts evidence from the trusted Contest adapter, never a public
// request. It preserves the original attempt even after retries and rejudging.
func (u *Operations) Commit(ctx context.Context, claims auth.Claims, req op.Request, evidence op.Admission) (*entity.Submission, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := authorize(claims, req); err != nil {
		return nil, err
	}
	// Resolve request and admission before a metadata RPC; never hold a DB
	// transaction across either Contest or Problem network calls.
	prepared, err := u.operations.Get(ctx, req.OperationID)
	if err != nil {
		return nil, safe(ctx, err)
	}
	if prepared == nil {
		return nil, op.ErrUnavailable
	}
	if err := prepared.Check(req); err != nil {
		return nil, err
	}
	if err := evidence.Validate(prepared.Binding); err != nil {
		return nil, err
	}
	if prepared.State == op.Aborted {
		return nil, op.ErrAborted
	}
	var metadata op.Metadata
	if prepared.State == op.Committed {
		if prepared.Admission == nil || !prepared.Admission.Equal(evidence) {
			return nil, op.ErrConflict
		}
	} else {
		metadataCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		problem, metadataErr := u.problems.GetContestProblem(metadataCtx, prepared.Binding, evidence)
		deadlineErr := metadataCtx.Err()
		cancel()
		if deadlineErr != nil {
			return nil, safe(ctx, op.ErrUnavailable)
		}
		if metadataErr != nil {
			return nil, safe(ctx, metadataErr)
		}
		if problem.ID != req.ProblemID || problem.Track != contenttrack.DSA {
			return nil, op.ErrInvalid
		}
		metadata = op.Metadata{ProblemTitle: problem.Title, ProblemSlug: problem.Slug, Username: prepared.Metadata.Username}
		if err := metadata.Validate(); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var result *entity.Submission
	err = u.tx.ExecuteInTx(ctx, func(txCtx context.Context) error {
		operation, err := u.operations.Lock(txCtx, req.OperationID)
		if err != nil {
			return err
		}
		if operation == nil {
			return op.ErrUnavailable
		}
		if err := operation.Check(req); err != nil {
			return err
		}
		if err := evidence.Validate(operation.Binding); err != nil {
			return err
		}
		if operation.State == op.Aborted {
			return op.ErrAborted
		}
		if operation.State == op.Committed {
			if operation.Admission == nil || !operation.Admission.Equal(evidence) {
				return op.ErrConflict
			}
			result, err = u.submissions.GetByID(txCtx, operation.SubmissionID)
			if err != nil {
				return err
			}
			if result == nil || result.ID != operation.SubmissionID || result.UserID != operation.UserID || result.ProblemID != operation.ProblemID || !op.CanonicalUUID(result.CurrentAttemptID) {
				return op.ErrUnavailable
			}
			return txCtx.Err()
		}
		if operation.State != op.Prepared {
			return op.ErrUnavailable
		}
		s := entity.NewSubmission(req.ProblemID, metadata.ProblemTitle, req.UserID, operation.Metadata.Username, req.Language, req.SourceCode, operation.AttemptID)
		s.ID = operation.SubmissionID
		s.CreatedAt = operation.PreparedAt
		if u.attempts == nil {
			return op.ErrUnavailable
		}
		// Classification reads this committed association after Persist creates the
		// submission and original attempt, all inside this same transaction.
		if err := u.operations.MarkCommitted(txCtx, *operation, evidence, metadata); err != nil {
			return err
		}
		if err := submissionwrite.Persist(txCtx, u.submissions, u.attempts, u.publisher, s, metadata.ProblemSlug); err != nil {
			return err
		}
		result = s
		return txCtx.Err() // Do not let a cancelled callback report success.
	})
	if err != nil {
		return nil, safe(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// Abort and ResolveBatch are private Contest workload entry points. Authentication
// and method ACLs belong to the future inbound private transport adapter.
func (u *Operations) Abort(ctx context.Context, binding op.Binding) (op.State, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := binding.Validate(); err != nil {
		return "", err
	}
	state, err := u.operations.Abort(ctx, binding)
	if err = safe(ctx, err); err != nil {
		return "", err
	}
	return state, nil
}
func (u *Operations) Resolve(ctx context.Context, binding op.Binding) (op.Snapshot, error) {
	rows, err := u.ResolveBatch(ctx, []op.Binding{binding})
	if err != nil {
		return op.Snapshot{}, err
	}
	return rows[0], nil
}
func (u *Operations) ResolveBatch(ctx context.Context, bindings []op.Binding) ([]op.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(bindings) == 0 || len(bindings) > op.MaxBatch {
		return nil, op.ErrInvalid
	}
	for _, b := range bindings {
		if err := b.Validate(); err != nil {
			return nil, err
		}
	}
	rows, err := u.operations.ResolveBatch(ctx, bindings)
	if err = safe(ctx, err); err != nil {
		return nil, err
	}
	return rows, nil
}

func (u *Operations) ReconcileBatch(ctx context.Context, id string, bindings []op.Binding) (op.Reconciliation, error) {
	if err := ctx.Err(); err != nil {
		return op.Reconciliation{}, err
	}
	if !op.CanonicalUUID(id) {
		return op.Reconciliation{}, op.ErrInvalid
	}
	if _, err := op.BindingDigest(bindings); err != nil {
		return op.Reconciliation{}, err
	}
	result, err := u.operations.ReconcileBatch(ctx, id, bindings)
	if err = safe(ctx, err); err != nil {
		return op.Reconciliation{}, err
	}
	return result, nil
}
