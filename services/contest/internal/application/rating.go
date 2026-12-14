package application

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"math"
	"reflect"
	"slices"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

// RatingTx uses the existing Contest transaction and owning Outbox. User rows are
// locked in canonical UUID order after the Contest anchor; no cross-service lock.
type RatingTx interface {
	MetadataTx
	ResultState() (domain.ResultState, error)
	Admissions() ([]domain.Admission, error)
	FrozenOperations(string) ([]domain.ReconciledOperation, error)
	RatingApplication() (*domain.RatingApplication, error)
	LockRatings([]string) ([]domain.UserRating, error)
	SaveRatingApplication(domain.RatingApplication) error
	SaveRating(domain.UserRating, domain.RatingChange) error
	PublishRatingCompletion(domain.RatingApplication) error
}

// The private adapter verifies complete owning account/flag/disqualification
// evidence at this exact frozen cutoff; neither body roles nor current guesses
// authorize rating. Missing historical evidence keeps the application pending.
type RatingEligibilitySource interface {
	Snapshot(context.Context, domain.RatingEligibilityRequest) (domain.RatingEligibility, error)
}

type Ratings struct {
	store       Store
	newID       NewID
	eligibility RatingEligibilitySource
}

func NewRatings(store Store, newID NewID, eligibility RatingEligibilitySource) *Ratings {
	return &Ratings{store: store, newID: newID, eligibility: eligibility}
}

// Apply recovers an existing application before reading new evidence. Computation
// and all normal effects commit atomically under contest then sorted user locks.
func (r *Ratings) Apply(ctx context.Context, id string) (domain.RatingApplication, error) {
	if !domain.IsCanonicalUUID(id) {
		return domain.RatingApplication{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var final domain.ResultState
	var creator string
	var schedulers []string
	var declaration *domain.DisqualificationDeclaration
	var candidates []string
	var recovered *domain.RatingApplication
	err := r.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(RatingTx)
		if !ok {
			return ErrUnavailable
		}
		var err error
		recovered, err = tx.RatingApplication()
		if err != nil {
			return err
		}
		if recovered != nil {
			return nil
		}
		final, err = tx.ResultState()
		if err != nil {
			return err
		}
		if !final.Finalized || final.Revision <= 0 || !domain.IsCanonicalUUID(final.RatingInputID) || !domain.IsCanonicalUUID(final.SnapshotID) || final.SnapshotCutoff.IsZero() {
			return ErrUnavailable
		}
		candidates, err = frozenRatingParticipants(tx, final)
		if err != nil {
			return err
		}
		if len(candidates) > 0 {
			metadata, err := tx.Metadata()
			if err != nil {
				return err
			}
			contest, err := tx.Contest()
			if err != nil {
				return err
			}
			if metadata == nil || !domain.IsCanonicalUUID(metadata.CreatorID) || contest == nil || !contest.SchedulerEvidenceComplete {
				return ErrUnavailable
			}
			if metadata.DisqualificationPolicy != nil && metadata.DisqualificationPolicy.RecordedAt.Equal(metadata.CreatedAt) {
				copy := *metadata.DisqualificationPolicy
				declaration = &copy
			}
			creator = metadata.CreatorID
			schedulers = slices.Clone(contest.SchedulerIDs)
		}
		return nil
	})
	if err != nil {
		return domain.RatingApplication{}, coreError(err)
	}
	if recovered != nil {
		return *recovered, nil
	}
	request := domain.RatingEligibilityRequest{ContestID: id, RatingInputID: final.RatingInputID, SnapshotID: final.SnapshotID, Cutoff: final.SnapshotCutoff, Participants: candidates}
	var eligibility domain.RatingEligibility
	if len(candidates) == 0 {
		value, err := r.newID()
		if err != nil || !domain.IsCanonicalUUID(value) {
			return domain.RatingApplication{}, ErrUnavailable
		}
		eligibility = domain.RatingEligibility{ID: value, ContestID: id, RatingInputID: final.RatingInputID, SnapshotID: final.SnapshotID, Cutoff: final.SnapshotCutoff, Complete: true, Participants: []domain.RatingEligibilityEntry{}}
	} else {
		if r.eligibility == nil {
			return domain.RatingApplication{}, ErrUnavailable
		}
		callCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		eligibility, err = r.eligibility.Snapshot(callCtx, cloneRatingRequest(request))
		cancel()
		if err != nil {
			return domain.RatingApplication{}, ErrUnavailable
		}
	}
	if !eligibility.Complete || !domain.IsCanonicalUUID(eligibility.ID) {
		return domain.RatingApplication{}, ErrUnavailable
	}
	if eligibility.ContestID != id || eligibility.RatingInputID != final.RatingInputID || eligibility.SnapshotID != final.SnapshotID || !eligibility.Cutoff.Equal(final.SnapshotCutoff) || len(eligibility.Participants) != len(candidates) {
		return domain.RatingApplication{}, ErrConflict
	}
	entries := map[string]domain.RatingEligibilityEntry{}
	for _, entry := range eligibility.Participants {
		if _, duplicate := entries[entry.UserID]; duplicate || !slices.Contains(candidates, entry.UserID) {
			return domain.RatingApplication{}, ErrConflict
		}
		if !entry.Known {
			return domain.RatingApplication{}, ErrUnavailable
		}
		entries[entry.UserID] = entry
	}
	if len(candidates) > 0 {
		if err := validateDisqualificationEvidence(eligibility, request, declaration); err != nil {
			return domain.RatingApplication{}, err
		}
	}
	eligible := []string{}
	for _, user := range candidates {
		entry, ok := entries[user]
		if !ok {
			return domain.RatingApplication{}, ErrUnavailable
		}
		if user != creator && !slices.Contains(schedulers, user) && entry.Active && !entry.Suspended && !entry.Disqualified && !(eligibility.FlagsAvailable && entry.Flagged) {
			eligible = append(eligible, user)
		}
	}
	var result domain.RatingApplication
	err = r.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(RatingTx)
		if !ok {
			return ErrUnavailable
		}
		existing, err := tx.RatingApplication()
		if err != nil {
			return err
		}
		if existing != nil {
			result = *existing
			return nil
		}
		current, err := tx.ResultState()
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, final) {
			return ErrConflict
		}
		old, err := tx.LockRatings(eligible)
		if err != nil {
			return err
		}
		standings := map[string]domain.Standing{}
		for _, row := range final.Rows {
			standings[row.UserID] = row
		}
		pool := make([]domain.RatingContestant, 0, len(old))
		if len(old) != len(eligible) {
			return ErrUnavailable
		}
		for _, rating := range old {
			row, ok := standings[rating.UserID]
			if !ok || !slices.Contains(eligible, rating.UserID) || rating.Revision == math.MaxInt64 {
				return ErrConflict
			}
			pool = append(pool, domain.RatingContestant{Standing: row, Old: rating})
		}
		changes, err := domain.CalculateRatings(pool)
		if err != nil {
			return ErrConflict
		}
		now, err := tx.Now()
		if err != nil {
			return err
		}
		result = domain.RatingApplication{ContestID: id, RatingInputID: final.RatingInputID, StandingsRevision: final.Revision, SnapshotID: final.SnapshotID, SnapshotCutoff: final.SnapshotCutoff, Algorithm: domain.RatingAlgorithm, CreatorID: creator, SchedulerIDs: schedulers, Eligibility: eligibility, Changes: changes, AppliedAt: now.UTC()}
		for _, target := range []*string{&result.ID, &result.FactID, &result.PublicationID} {
			value, err := r.newID()
			if err != nil || !domain.IsCanonicalUUID(value) {
				return ErrUnavailable
			}
			*target = value
		}
		if err := tx.SaveRatingApplication(result); err != nil {
			return err
		}
		byUser := map[string]domain.UserRating{}
		for _, rating := range old {
			byUser[rating.UserID] = rating
		}
		for _, change := range changes {
			if err := tx.SaveRating(byUser[change.UserID], change); err != nil {
				return err
			}
		}
		if err := tx.PublishRatingCompletion(result); err != nil {
			return err
		}
		return ctx.Err()
	})
	if err != nil {
		return domain.RatingApplication{}, coreError(err)
	}
	return result, nil
}

// RecordEligibilityChange appends owning evidence after finalization without
// changing the frozen pool or normal application. There is no public write route.
func (r *Ratings) RecordEligibilityChange(ctx context.Context, id string, change domain.EligibilityChange) error {
	if !domain.IsCanonicalUUID(id) || !domain.IsCanonicalUUID(change.ID) || !domain.IsCanonicalUUID(change.UserID) || !domain.IsCanonicalUUID(change.SourceSnapshotID) || change.ObservedAt.IsZero() || change.Evidence.UserID != change.UserID {
		return ErrInvalid
	}
	change.ObservedAt = change.ObservedAt.UTC()
	err := r.store.Transact(ctx, id, func(base Tx) error {
		results, ok := base.(ResultsTx)
		if !ok {
			return ErrUnavailable
		}
		state, err := results.ResultState()
		if err != nil {
			return err
		}
		if !state.Finalized {
			return ErrConflict
		}
		registered, err := results.Registration(change.UserID)
		if err != nil {
			return err
		}
		if registered == nil {
			return ErrNotFound
		}
		raw, err := json.Marshal(change)
		if err != nil {
			return err
		}
		correction := correctionFor(state, uuid.NewSHA1(uuid.NameSpaceOID, raw).String(), "post_cutoff_eligibility")
		correction.EligibilityChange = &change
		if tx, ok := base.(RatingTx); ok {
			application, err := tx.RatingApplication()
			if err != nil {
				return err
			}
			if application != nil {
				correction.RatingApplicationID = application.ID
			}
		}
		return results.SaveCorrection(correction)
	})
	if err != nil {
		return coreError(err)
	}
	return nil
}

func frozenRatingParticipants(tx RatingTx, final domain.ResultState) ([]string, error) {
	var candidates []string
	admissions, err := tx.Admissions()
	if err != nil {
		return nil, err
	}
	operations, err := tx.FrozenOperations(final.SnapshotID)
	if err != nil {
		return nil, err
	}
	if len(admissions) != len(operations) {
		return nil, ErrUnavailable
	}
	manifest := make(map[string]domain.Admission, len(admissions))
	for _, a := range admissions {
		manifest[a.Binding.OperationID] = a
	}
	users := map[string]bool{}
	for _, op := range operations {
		a, exists := manifest[op.Binding.OperationID]
		if !exists || a.Binding != op.Binding {
			return nil, ErrConflict
		}
		delete(manifest, op.Binding.OperationID)
		switch op.Status {
		case "COMMITTED":
			if op.Submission == nil || !matchesAdmitted(a, *op.Submission) || op.Submission.Verdict == "" {
				return nil, ErrUnavailable
			}
			users[op.Binding.UserID] = true
		case "ABORTED":
			if op.Submission != nil || !domain.IsCanonicalUUID(op.FenceID) {
				return nil, ErrUnavailable
			}
		default:
			return nil, ErrUnavailable
		}
	}
	for user := range users {
		candidates = append(candidates, user)
	}
	slices.Sort(candidates)
	return candidates, nil
}
