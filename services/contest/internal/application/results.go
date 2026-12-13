package application

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"math"
	"reflect"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

type ResultsTx interface {
	AdmissionTx
	Admissions() ([]domain.Admission, error)
	Participants() ([]string, error)
	Projections() ([]domain.StandingSubmission, error)
	Projection(int64) (*domain.StandingSubmission, error)
	SaveProjection(domain.StandingSubmission) error
	ReceivedFact(string) (*domain.JudgedFact, error)
	SaveFact(domain.JudgedFact) error
	SaveCorrection(domain.ResultCorrection) error
	FrozenOperation(string) (*domain.ReconciledOperation, error)
	Facts() ([]domain.JudgedFact, error)
	Corrections(int, int) ([]domain.ResultCorrection, int64, error)
	ResultState() (domain.ResultState, error)
	SaveResultState(domain.ResultState) error
	SaveReconciliation(string, domain.ReconciledOperation) error
	PublishFinalization(domain.FinalizationPublication) error
}

type SubmissionReconciler interface {
	Reconcile(context.Context, string, []domain.Admission) (domain.ReconciliationBatch, error)
}

// SubmissionFinalizer is deliberately separate from bounded live reconciliation.
// Native composition stays with Codex1; Submission implements the owning snapshot.
type SubmissionFinalizer interface {
	FinalizationSnapshot(context.Context, string, string, []domain.Admission) (domain.FinalizationSnapshot, error)
}

type Results struct {
	store       Store
	newID       NewID
	submissions SubmissionReconciler
}

func NewResults(store Store, newID NewID, submissions SubmissionReconciler) *Results {
	return &Results{store, newID, submissions}
}

// Apply atomically records a decoded fact and its projection or post-finalization
// correction. The Kafka adapter must validate source/envelope before calling it.
func (r *Results) Apply(ctx context.Context, fact domain.JudgedFact) error {
	if !domain.IsCanonicalUUID(fact.ID) || !validAdmissionBinding(fact.Binding) {
		return ErrInvalid
	}
	fact.Submission.AdmittedAt = fact.Submission.AdmittedAt.UTC()
	err := r.store.Transact(ctx, fact.Binding.ContestID, func(base Tx) error {
		tx, ok := base.(ResultsTx)
		if !ok {
			return ErrUnavailable
		}
		admission, err := tx.Admission(fact.Binding.OperationID)
		if err != nil {
			return err
		}
		if admission == nil || admission.Binding != fact.Binding || !matchesAdmitted(*admission, fact.Submission) {
			return ErrConflict
		}
		if _, _, err := domain.ReconcileStandingAttempt(nil, fact.Submission); err != nil {
			return ErrConflict
		}
		state, err := tx.ResultState()
		if err != nil {
			return err
		}
		old, err := tx.ReceivedFact(fact.ID)
		if err != nil {
			return err
		}
		if old != nil {
			if reflect.DeepEqual(*old, fact) {
				return nil
			}
			if state.Finalized {
				return saveFactCorrection(tx, state, fact, "contradictory_fact")
			}
			return ErrConflict
		}
		if state.Finalized {
			frozen, err := tx.FrozenOperation(fact.Binding.OperationID)
			if err != nil {
				return err
			}
			if frozen == nil {
				return ErrUnavailable
			}
			if needsCorrection(*frozen, fact.Submission) {
				if err := saveFactCorrection(tx, state, fact, "post_cutoff_attempt"); err != nil {
					return err
				}
			}
		} else {
			current, err := tx.Projection(fact.Submission.SubmissionID)
			if err != nil {
				return err
			}
			next, changed, err := domain.ReconcileStandingAttempt(current, fact.Submission)
			if err != nil {
				return ErrConflict
			}
			if changed {
				if state.Revision == math.MaxInt64 {
					return ErrUnavailable
				}
				if err := tx.SaveProjection(next); err != nil {
					return err
				}
				state.Revision++
				if err := tx.SaveResultState(state); err != nil {
					return err
				}
			}
		}
		return tx.SaveFact(fact)
	})
	if err != nil {
		return coreError(err)
	}
	return nil
}

func matchesAdmitted(a domain.Admission, s domain.StandingSubmission) bool {
	return a.Binding.SubmissionID == s.SubmissionID && a.Binding.ProblemID == s.ProblemID && a.Binding.UserID == s.UserID && a.AdmittedAt.Equal(s.AdmittedAt)
}

// Finalize durably closes admission, releases the owning lock for the remote
// snapshot and atomically freezes its exact inputs. Newer observations become
// correction work; they do not rewrite the authoritative cutoff.
func (r *Results) Finalize(ctx context.Context, id string) (domain.ResultState, error) {
	if !domain.IsCanonicalUUID(id) {
		return domain.ResultState{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var admissions []domain.Admission
	var captured domain.ResultState
	var requestID string
	err := r.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(ResultsTx)
		if !ok {
			return ErrUnavailable
		}
		state, err := tx.ResultState()
		if err != nil {
			return err
		}
		captured = state
		if state.Finalized {
			return nil
		}
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil || contest.CurrentRevision == 0 {
			return ErrConflict
		}
		schedule, err := tx.Schedule(contest.CurrentRevision)
		if err != nil {
			return err
		}
		if schedule == nil {
			return ErrUnavailable
		}
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if now.Before(schedule.EndsAt) {
			return ErrConflict
		}
		if contest.AdmissionClosedAt.IsZero() {
			requestID, err = r.newID()
			if err != nil || !domain.IsCanonicalUUID(requestID) {
				return ErrUnavailable
			}
			contest.AdmissionClosedAt = now.UTC()
			contest.FinalizationRequestID = requestID
			if err := tx.SaveContest(*contest); err != nil {
				return err
			}
		}
		requestID = contest.FinalizationRequestID
		if !domain.IsCanonicalUUID(requestID) {
			return ErrUnavailable
		}
		admissions, err = tx.Admissions()
		return err
	})
	if err != nil {
		return domain.ResultState{}, coreError(err)
	}
	if captured.Finalized {
		return captured, nil
	}
	finalizer, available := r.submissions.(SubmissionFinalizer)
	if !available {
		return domain.ResultState{}, r.refreshPending(ctx, id, captured.Revision, admissions)
	}

	snapshot, err := finalizer.FinalizationSnapshot(ctx, requestID, id, admissions)
	if err != nil {
		return domain.ResultState{}, ErrUnavailable
	}
	if snapshot.RequestID != requestID || snapshot.ContestID != id {
		return domain.ResultState{}, ErrConflict
	}
	if !snapshot.Complete {
		return domain.ResultState{}, r.refreshPending(ctx, id, captured.Revision, admissions)
	}
	if !domain.IsCanonicalUUID(snapshot.SnapshotID) || snapshot.Cutoff.IsZero() || len(snapshot.Operations) != len(admissions) {
		return domain.ResultState{}, ErrUnavailable
	}
	byOperation := make(map[string]domain.ReconciledOperation, len(snapshot.Operations))
	for _, op := range snapshot.Operations {
		if _, duplicate := byOperation[op.Binding.OperationID]; duplicate {
			return domain.ResultState{}, ErrConflict
		}
		byOperation[op.Binding.OperationID] = op
	}
	for _, a := range admissions {
		op, ok := byOperation[a.Binding.OperationID]
		if !ok || op.Binding != a.Binding {
			return domain.ResultState{}, ErrConflict
		}
		switch op.Status {
		case "COMMITTED":
			if op.Submission == nil || !matchesAdmitted(a, *op.Submission) {
				return domain.ResultState{}, ErrConflict
			}
			if op.Submission.Verdict == "" {
				return domain.ResultState{}, ErrUnavailable
			}
			if _, _, err := domain.ReconcileStandingAttempt(nil, *op.Submission); err != nil {
				return domain.ResultState{}, ErrConflict
			}
		case "ABORTED":
			if op.Submission != nil || !domain.IsCanonicalUUID(op.FenceID) {
				return domain.ResultState{}, ErrUnavailable
			}
		default:
			return domain.ResultState{}, ErrUnavailable
		}
	}
	var result domain.ResultState
	err = r.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(ResultsTx)
		if !ok {
			return ErrUnavailable
		}
		state, err := tx.ResultState()
		if err != nil {
			return err
		}
		if state.Finalized {
			result = state
			return nil
		}
		if state.Revision == math.MaxInt64 {
			return ErrConflict
		}
		currentAdmissions, err := tx.Admissions()
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(currentAdmissions, admissions) {
			return ErrConflict
		}
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil || contest.AdmissionClosedAt.IsZero() || contest.FinalizationRequestID != requestID {
			return ErrConflict
		}
		schedule, err := tx.Schedule(contest.CurrentRevision)
		if err != nil {
			return err
		}
		if schedule == nil {
			return ErrUnavailable
		}
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if now.Before(schedule.EndsAt) {
			return ErrConflict
		}
		participants, err := tx.Participants()
		if err != nil {
			return err
		}
		var snapshots []domain.StandingSubmission
		for _, a := range admissions {
			op := byOperation[a.Binding.OperationID]
			if op.Status == "COMMITTED" {
				snapshots = append(snapshots, *op.Submission)
			}
			if err := tx.SaveReconciliation(snapshot.SnapshotID, op); err != nil {
				return err
			}
		}
		rows, err := domain.CalculateStandings(domain.StandingsInput{StartsAt: schedule.StartsAt, EndsAt: schedule.EndsAt, ProblemIDs: schedule.ProblemIDs, Participants: participants, Submissions: snapshots})
		if err != nil {
			return ErrConflict
		}
		state.Revision++
		state.Rows = rows
		state.Finalized = true
		state.SnapshotID = snapshot.SnapshotID
		state.FinalizationID = snapshot.SnapshotID
		state.SourceSnapshotIDs = []string{snapshot.SnapshotID}
		state.SnapshotCutoff = snapshot.Cutoff.UTC()
		state.FinalizedAt = now.UTC()
		for _, target := range []*string{&state.RatingInputID, &state.FactID, &state.PublicationID} {
			value, err := r.newID()
			if err != nil || !domain.IsCanonicalUUID(value) {
				return ErrUnavailable
			}
			*target = value
		}
		// Retain facts already observed after the owner cutoff, including revisions
		// overtaken by another local projection while the remote snapshot was in flight.
		facts, err := tx.Facts()
		if err != nil {
			return err
		}
		known := make(map[string]bool, len(facts))
		for _, fact := range facts {
			raw, _ := json.Marshal(fact.Submission)
			known[string(raw)] = true
			frozen, ok := byOperation[fact.Binding.OperationID]
			if !ok {
				return ErrConflict
			}
			if needsCorrection(frozen, fact.Submission) {
				if err := saveFactCorrection(tx, state, fact, "post_cutoff_attempt"); err != nil {
					return err
				}
			}
		}
		projections, err := tx.Projections()
		if err != nil {
			return err
		}
		bindings := make(map[int64]domain.AdmissionBinding, len(admissions))
		for _, a := range admissions {
			bindings[a.Binding.SubmissionID] = a.Binding
		}
		for _, observed := range projections {
			binding, ok := bindings[observed.SubmissionID]
			if !ok {
				return ErrConflict
			}
			body, _ := json.Marshal(observed)
			if known[string(body)] || !needsCorrection(byOperation[binding.OperationID], observed) {
				continue
			}
			op := domain.ReconciledOperation{Binding: binding, Status: "COMMITTED", Submission: &observed}
			raw, _ := json.Marshal(op)
			correction := correctionFor(state, uuid.NewSHA1(uuid.NameSpaceOID, raw).String(), "post_cutoff_observation")
			correction.Observation = &op
			if err := tx.SaveCorrection(correction); err != nil {
				return err
			}
		}
		if err := tx.SaveResultState(state); err != nil {
			return err
		}
		if err := tx.PublishFinalization(domain.FinalizationPublication{ContestID: id, State: state}); err != nil {
			return err
		}
		result = state
		return ctx.Err()
	})
	if err != nil {
		return domain.ResultState{}, coreError(err)
	}
	return result, nil
}

// Ordinary gap reconciliation stays bounded and never authorizes finalization.
func (r *Results) reconciliation(ctx context.Context, id string, admissions []domain.Admission) (map[string]domain.ReconciledOperation, error) {
	result := make(map[string]domain.ReconciledOperation, len(admissions))
	if len(admissions) > 0 && r.submissions == nil {
		return nil, ErrUnavailable
	}
	for first := 0; first < len(admissions); first += 100 {
		last := min(first+100, len(admissions))
		callCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		batch, err := r.submissions.Reconcile(callCtx, id, admissions[first:last])
		cancel()
		if err != nil || !batch.Complete || !domain.IsCanonicalUUID(batch.SnapshotID) || len(batch.Operations) != last-first {
			return nil, ErrUnavailable
		}
		expected := make(map[string]domain.Admission, last-first)
		for _, a := range admissions[first:last] {
			expected[a.Binding.OperationID] = a
		}
		for _, op := range batch.Operations {
			a, ok := expected[op.Binding.OperationID]
			if !ok || a.Binding != op.Binding {
				return nil, ErrConflict
			}
			if op.Status == "COMMITTED" && (op.Submission == nil || !matchesAdmitted(a, *op.Submission)) {
				return nil, ErrConflict
			}
			delete(expected, op.Binding.OperationID)
			result[op.Binding.OperationID] = op
		}
	}
	return result, nil
}

// A current pending rejudge must remove an older solve even while other
// operations keep finalization pending. Remote snapshots never create events.
func (r *Results) refreshReconciled(ctx context.Context, id string, revision int64, operations map[string]domain.ReconciledOperation) error {
	err := r.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(ResultsTx)
		if !ok {
			return ErrUnavailable
		}
		state, err := tx.ResultState()
		if err != nil {
			return err
		}
		if state.Finalized {
			return nil
		}
		if state.Revision != revision || state.Revision == math.MaxInt64 {
			return ErrConflict
		}
		changedAny := false
		for _, op := range operations {
			if op.Status != "COMMITTED" || op.Submission == nil {
				continue
			}
			old, err := tx.Projection(op.Binding.SubmissionID)
			if err != nil {
				return err
			}
			if old != nil && old.AttemptRevision > op.Submission.AttemptRevision {
				return ErrConflict
			}
			next, changed, err := domain.ReconcileStandingAttempt(old, *op.Submission)
			if err != nil {
				return ErrConflict
			}
			if changed {
				if err := tx.SaveProjection(next); err != nil {
					return err
				}
				changedAny = true
			}
		}
		if changedAny {
			state.Revision++
			return tx.SaveResultState(state)
		}
		return nil
	})
	if err != nil {
		return coreError(err)
	}
	return nil
}

// Compare against the frozen input, never an unrelated newer local projection.
// Historical older attempts are harmless; same-revision contradictory facts are
// retained for administrators instead of being silently dropped or rerated.
func needsCorrection(frozen domain.ReconciledOperation, incoming domain.StandingSubmission) bool {
	if frozen.Status != "COMMITTED" || frozen.Submission == nil {
		return true
	}
	if incoming.AttemptRevision < frozen.Submission.AttemptRevision {
		return false
	}
	_, changed, err := domain.ReconcileStandingAttempt(frozen.Submission, incoming)
	return err != nil || changed
}

func correctionFor(state domain.ResultState, id, kind string) domain.ResultCorrection {
	return domain.ResultCorrection{ID: id, Status: "pending", Kind: kind, StandingsRevision: state.Revision, SnapshotID: state.SnapshotID, RatingInputID: state.RatingInputID}
}

func saveFactCorrection(tx ResultsTx, state domain.ResultState, fact domain.JudgedFact, kind string) error {
	body, err := json.Marshal(fact)
	if err != nil {
		return err
	}
	// Includes the complete decoded fact, so conflicting redeliveries of one event
	// identity are retained separately and deterministic retries do not duplicate.
	correction := correctionFor(state, uuid.NewSHA1(uuid.NameSpaceOID, body).String(), kind)
	correction.Fact = &fact
	return tx.SaveCorrection(correction)
}

func (r *Results) refreshPending(ctx context.Context, id string, revision int64, admissions []domain.Admission) error {
	operations, err := r.reconciliation(ctx, id, admissions)
	if err != nil {
		return err
	}
	if err := r.refreshReconciled(ctx, id, revision, operations); err != nil {
		return err
	}
	return ErrUnavailable
}

// Corrections exposes pending work to administrators without authorizing execution.
func (r *Results) Corrections(ctx context.Context, id string, actor auth.Claims, page, size int) ([]domain.ResultCorrection, int64, error) {
	if actor.Role != rbac.RoleAdmin || !domain.IsCanonicalUUID(actor.UserID) {
		return nil, 0, ErrForbidden
	}
	if !domain.IsCanonicalUUID(id) || page < 1 || page > 1000000 || size < 1 || size > 100 {
		return nil, 0, ErrInvalid
	}
	var rows []domain.ResultCorrection
	var total int64
	err := r.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(ResultsTx)
		if !ok {
			return ErrUnavailable
		}
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil {
			return ErrNotFound
		}
		rows, total, err = tx.Corrections(size, (page-1)*size)
		return err
	})
	if err != nil {
		return nil, 0, publicError(err)
	}
	return rows, total, nil
}
