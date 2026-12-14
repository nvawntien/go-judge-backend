package application

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/contest/internal/domain"
)

const RatingDisqualificationCaller = "contest-rating-eligibility"

// Capability must explicitly resolve this cutoff/scope. Nil, failure and unknown
// are NOT evidence that a capability is intentionally unimplemented.
type DisqualificationCapabilitySource interface {
	CoversCreation(domain.Metadata) bool
	Capability(context.Context, domain.RatingEligibilityRequest) (string, error)
}

type Disqualifications struct {
	store      Store
	capability DisqualificationCapabilitySource
}

func NewDisqualifications(store Store, capability DisqualificationCapabilitySource) *Disqualifications {
	return &Disqualifications{store, capability}
}

// Snapshot implements only the approved conditional release proof, not a new
// disqualification subsystem. Introduced capabilities use actual owning evidence.
// Native transport authenticates the caller; the method label is not a credential.
func (d *Disqualifications) Snapshot(ctx context.Context, caller string, request domain.RatingEligibilityRequest) (domain.RatingDisqualificationEvidence, error) {
	if caller != RatingDisqualificationCaller {
		return domain.RatingDisqualificationEvidence{}, ErrInvalid
	}
	scope, err := canonicalRatingRequest(request)
	if err != nil {
		return domain.RatingDisqualificationEvidence{}, err
	}
	if d == nil || d.store == nil || d.capability == nil {
		return domain.RatingDisqualificationEvidence{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	capability, err := d.capability.Capability(ctx, cloneRatingRequest(scope))
	if err != nil || capability != domain.DisqualificationNotImplemented {
		return domain.RatingDisqualificationEvidence{}, ErrUnavailable
	}
	var result domain.RatingDisqualificationEvidence
	err = d.store.Transact(ctx, scope.ContestID, func(base Tx) error {
		tx, ok := base.(RatingTx)
		if !ok {
			return ErrUnavailable
		}
		state, err := tx.ResultState()
		if err != nil {
			return err
		}
		if !state.Finalized {
			return ErrUnavailable
		}
		participants, err := frozenRatingParticipants(tx, state)
		if err != nil {
			return err
		}
		expected := domain.RatingEligibilityRequest{ContestID: scope.ContestID, RatingInputID: state.RatingInputID, SnapshotID: state.SnapshotID, Cutoff: state.SnapshotCutoff.UTC(), Participants: participants}
		expected, err = canonicalRatingRequest(expected)
		if err != nil {
			return ErrUnavailable
		}
		if !reflect.DeepEqual(scope, expected) {
			return ErrConflict
		}
		metadata, err := tx.Metadata()
		if err != nil {
			return err
		}
		if metadata == nil || metadata.DisqualificationPolicy == nil || !metadata.DisqualificationPolicy.RecordedAt.Equal(metadata.CreatedAt) {
			return ErrUnavailable
		}
		if !d.capability.CoversCreation(*metadata) {
			return ErrUnavailable
		}
		result, err = unsupportedDisqualificationEvidence(scope, metadata.DisqualificationPolicy)
		if err != nil {
			return err
		}
		return ctx.Err()
	})
	if err != nil {
		return domain.RatingDisqualificationEvidence{}, coreError(err)
	}
	if ctx.Err() != nil {
		return domain.RatingDisqualificationEvidence{}, ErrUnavailable
	}
	return result, nil
}

func cloneRatingRequest(request domain.RatingEligibilityRequest) domain.RatingEligibilityRequest {
	request.Participants = slices.Clone(request.Participants)
	return request
}
func canonicalRatingRequest(request domain.RatingEligibilityRequest) (domain.RatingEligibilityRequest, error) {
	if !domain.IsCanonicalUUID(request.ContestID) || !domain.IsCanonicalUUID(request.RatingInputID) || !domain.IsCanonicalUUID(request.SnapshotID) || request.Cutoff.IsZero() || request.Cutoff.UTC().Year() < 1 || request.Cutoff.UTC().Year() > 9999 {
		return domain.RatingEligibilityRequest{}, ErrInvalid
	}
	request = cloneRatingRequest(request)
	request.Cutoff = request.Cutoff.UTC()
	slices.Sort(request.Participants)
	for i, user := range request.Participants {
		if !domain.IsCanonicalUUID(user) || i > 0 && request.Participants[i-1] == user {
			return domain.RatingEligibilityRequest{}, ErrInvalid
		}
	}
	if request.Participants == nil {
		request.Participants = []string{}
	}
	return request, nil
}
func unsupportedDisqualificationEvidence(scope domain.RatingEligibilityRequest, declaration *domain.DisqualificationDeclaration) (domain.RatingDisqualificationEvidence, error) {
	if declaration == nil || declaration.Policy != domain.UnsupportedDisqualificationPolicy || declaration.RecordedAt.IsZero() || declaration.RecordedAt.After(scope.Cutoff) {
		return domain.RatingDisqualificationEvidence{}, ErrUnavailable
	}
	result := domain.RatingDisqualificationEvidence{Scope: scope, Complete: true, Capability: domain.DisqualificationNotImplemented, Policy: declaration.Policy, DeclaredAt: declaration.RecordedAt.UTC(), DisqualifiedUserIDs: []string{}}
	raw, err := json.Marshal(result)
	if err != nil {
		return domain.RatingDisqualificationEvidence{}, ErrUnavailable
	}
	result.ID = uuid.NewSHA1(uuid.NameSpaceOID, raw).String()
	return result, nil
}
func validateDisqualificationEvidence(eligibility domain.RatingEligibility, request domain.RatingEligibilityRequest, declaration *domain.DisqualificationDeclaration) error {
	proof := eligibility.Disqualifications
	if proof == nil || !proof.Complete || !domain.IsCanonicalUUID(proof.ID) || proof.DisqualifiedUserIDs == nil {
		return ErrUnavailable
	}
	scope, err := canonicalRatingRequest(proof.Scope)
	if err != nil {
		return ErrConflict
	}
	expected, err := canonicalRatingRequest(request)
	if err != nil {
		return ErrInvalid
	}
	if !reflect.DeepEqual(scope, expected) {
		return ErrConflict
	}
	switch proof.Capability {
	case domain.DisqualificationNotImplemented:
		frozen, err := unsupportedDisqualificationEvidence(expected, declaration)
		if err != nil {
			return err
		}
		normalized := *proof
		normalized.Scope = scope
		normalized.DeclaredAt = normalized.DeclaredAt.UTC()
		if !reflect.DeepEqual(normalized, frozen) {
			return ErrConflict
		}
	case domain.DisqualificationAvailable:
		if proof.Policy == domain.UnsupportedDisqualificationPolicy {
			return ErrConflict
		}
	default:
		return ErrUnavailable
	}
	excluded := map[string]bool{}
	for _, user := range proof.DisqualifiedUserIDs {
		if excluded[user] || !slices.Contains(expected.Participants, user) {
			return ErrConflict
		}
		excluded[user] = true
	}
	for _, entry := range eligibility.Participants {
		if entry.Disqualified != excluded[entry.UserID] {
			return ErrConflict
		}
	}
	return nil
}
