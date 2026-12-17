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

type HistoricalAccountSource interface {
	Snapshot(context.Context, domain.RatingEligibilityRequest) (domain.RatingAccountEvidence, error)
}
type DisqualificationSource interface {
	Snapshot(context.Context, string, domain.RatingEligibilityRequest) (domain.RatingDisqualificationEvidence, error)
}
type RatingCapabilitySource interface {
	Snapshot(context.Context, domain.RatingEligibilityRequest) (domain.RatingCapabilityEvidence, error)
}
type FlagEvidenceSource interface {
	Snapshot(context.Context, domain.RatingEligibilityRequest) (domain.RatingFlagEvidence, error)
}

type EligibilityProvider struct {
	accounts          HistoricalAccountSource
	disqualifications DisqualificationSource
	capabilities      RatingCapabilitySource
	flags             FlagEvidenceSource
}

func NewEligibilityProvider(accounts HistoricalAccountSource, disqualifications DisqualificationSource, capabilities RatingCapabilitySource, flags FlagEvidenceSource) *EligibilityProvider {
	return &EligibilityProvider{accounts, disqualifications, capabilities, flags}
}

// Snapshot requires every authority. No account-only response, missing service,
// transport failure or current-account lookup can complete historical eligibility.
func (p *EligibilityProvider) Snapshot(ctx context.Context, request domain.RatingEligibilityRequest) (domain.RatingEligibility, error) {
	scope, err := canonicalRatingRequest(request)
	if err != nil {
		return domain.RatingEligibility{}, err
	}
	if p == nil || p.accounts == nil || p.disqualifications == nil || p.capabilities == nil || p.flags == nil {
		return domain.RatingEligibility{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	accounts, err := p.accounts.Snapshot(ctx, cloneRatingRequest(scope))
	if err != nil {
		return domain.RatingEligibility{}, ErrUnavailable
	}
	accounts, err = checkedAccounts(accounts, scope)
	if err != nil {
		return domain.RatingEligibility{}, err
	}
	capability, err := p.capabilities.Snapshot(ctx, cloneRatingRequest(scope))
	if err != nil {
		return domain.RatingEligibility{}, ErrUnavailable
	}
	capability, err = checkedCapability(capability, scope)
	if err != nil {
		return domain.RatingEligibility{}, err
	}
	proof, err := p.disqualifications.Snapshot(ctx, RatingDisqualificationCaller, cloneRatingRequest(scope))
	if err != nil {
		return domain.RatingEligibility{}, ErrUnavailable
	}
	proof.Scope, err = matchingScope(proof.Scope, scope)
	if err != nil {
		return domain.RatingEligibility{}, err
	}
	if !proof.Complete || !domain.IsCanonicalUUID(proof.ID) || proof.Capability != capability.Capability || proof.Policy != capability.Policy {
		return domain.RatingEligibility{}, ErrUnavailable
	}
	disqualified, err := checkedSubset(proof.DisqualifiedUserIDs, scope)
	if err != nil {
		return domain.RatingEligibility{}, err
	}
	proof.DisqualifiedUserIDs = disqualified
	proof.DeclaredAt = proof.DeclaredAt.UTC()
	if capability.Capability == domain.DisqualificationNotImplemented {
		if capability.Policy != domain.UnsupportedDisqualificationPolicy || len(disqualified) != 0 {
			return domain.RatingEligibility{}, ErrUnavailable
		}
		// Reuse the accepted proof identity. Rating.Apply also verifies this against
		// owning creation metadata inside the existing application path.
		expected, e := unsupportedDisqualificationEvidence(scope, &domain.DisqualificationDeclaration{Policy: proof.Policy, RecordedAt: proof.DeclaredAt})
		if e != nil || !reflect.DeepEqual(expected, proof) {
			return domain.RatingEligibility{}, ErrUnavailable
		}
	} else if capability.Policy == domain.UnsupportedDisqualificationPolicy {
		return domain.RatingEligibility{}, ErrUnavailable
	}
	flags, err := p.flags.Snapshot(ctx, cloneRatingRequest(scope))
	if err != nil {
		return domain.RatingEligibility{}, ErrUnavailable
	}
	flags.Capability, err = checkedCapability(flags.Capability, scope)
	if err != nil {
		return domain.RatingEligibility{}, err
	}
	flags.FlaggedUserIDs, err = checkedSubset(flags.FlaggedUserIDs, scope)
	if err != nil {
		return domain.RatingEligibility{}, err
	}
	if flags.Capability.Capability == domain.DisqualificationNotImplemented && len(flags.FlaggedUserIDs) != 0 {
		return domain.RatingEligibility{}, ErrUnavailable
	}
	result := domain.RatingEligibility{ContestID: scope.ContestID, RatingInputID: scope.RatingInputID, SnapshotID: scope.SnapshotID, Cutoff: scope.Cutoff, Complete: true, FlagsAvailable: flags.Capability.Capability == domain.DisqualificationAvailable, Disqualifications: &proof, Participants: []domain.RatingEligibilityEntry{}, Provenance: &domain.RatingEligibilityProvenance{Accounts: accounts, DisqualificationCapability: capability, Flags: flags}}
	for _, account := range accounts.Accounts {
		result.Participants = append(result.Participants, domain.RatingEligibilityEntry{UserID: account.UserID, Known: true, Active: account.Present && account.Active, Suspended: account.Suspended, Disqualified: slices.Contains(disqualified, account.UserID), Flagged: slices.Contains(flags.FlaggedUserIDs, account.UserID)})
	}
	raw, err := json.Marshal(result)
	if err != nil || ctx.Err() != nil {
		return domain.RatingEligibility{}, ErrUnavailable
	}
	result.ID = uuid.NewSHA1(uuid.NameSpaceOID, raw).String()
	return result, nil
}
func matchingScope(actual, expected domain.RatingEligibilityRequest) (domain.RatingEligibilityRequest, error) {
	actual, err := canonicalRatingRequest(actual)
	if err != nil || !reflect.DeepEqual(actual, expected) {
		return domain.RatingEligibilityRequest{}, ErrUnavailable
	}
	return actual, nil
}
func checkedCapability(value domain.RatingCapabilityEvidence, scope domain.RatingEligibilityRequest) (domain.RatingCapabilityEvidence, error) {
	var err error
	value.Scope, err = matchingScope(value.Scope, scope)
	if err != nil || !value.Complete || !domain.IsCanonicalUUID(value.ID) || value.Policy == "" || value.CoverageStartedAt.IsZero() || scope.Cutoff.Before(value.CoverageStartedAt) {
		return domain.RatingCapabilityEvidence{}, ErrUnavailable
	}
	if value.Capability != domain.DisqualificationAvailable && value.Capability != domain.DisqualificationNotImplemented {
		return domain.RatingCapabilityEvidence{}, ErrUnavailable
	}
	value.CoverageStartedAt = value.CoverageStartedAt.UTC()
	if value.CoverageEndedAt != nil {
		end := value.CoverageEndedAt.UTC()
		if !end.After(value.CoverageStartedAt) || !scope.Cutoff.Before(end) {
			return domain.RatingCapabilityEvidence{}, ErrUnavailable
		}
		value.CoverageEndedAt = &end
	}
	return value, nil
}
func checkedAccounts(value domain.RatingAccountEvidence, scope domain.RatingEligibilityRequest) (domain.RatingAccountEvidence, error) {
	var err error
	value.Request, err = matchingScope(value.Request, scope)
	if err != nil || !value.AccountsComplete || !domain.IsCanonicalUUID(value.ID) || value.CoverageStartedAt.IsZero() || scope.Cutoff.Before(value.CoverageStartedAt) || len(value.Accounts) != len(scope.Participants) {
		return domain.RatingAccountEvidence{}, ErrUnavailable
	}
	value.CoverageStartedAt = value.CoverageStartedAt.UTC()
	value.Accounts = slices.Clone(value.Accounts)
	slices.SortFunc(value.Accounts, func(a, b domain.RatingAccountProof) int {
		if a.UserID < b.UserID {
			return -1
		}
		if a.UserID > b.UserID {
			return 1
		}
		return 0
	})
	for i, account := range value.Accounts {
		if account.UserID != scope.Participants[i] || !account.Known || account.Revision < 0 || !account.Present && account.Active {
			return domain.RatingAccountEvidence{}, ErrUnavailable
		}
		if account.Revision == 0 {
			if account.Present || account.Active || account.Suspended || account.EffectiveAt != nil {
				return domain.RatingAccountEvidence{}, ErrUnavailable
			}
		} else {
			if account.EffectiveAt == nil || account.EffectiveAt.Before(value.CoverageStartedAt) || account.EffectiveAt.After(scope.Cutoff) {
				return domain.RatingAccountEvidence{}, ErrUnavailable
			}
			timestamp := account.EffectiveAt.UTC()
			value.Accounts[i].EffectiveAt = &timestamp
		}
	}
	return value, nil
}
func checkedSubset(values []string, scope domain.RatingEligibilityRequest) ([]string, error) {
	if values == nil {
		return nil, ErrUnavailable
	}
	values = slices.Clone(values)
	slices.Sort(values)
	for i, user := range values {
		if !slices.Contains(scope.Participants, user) || i > 0 && values[i-1] == user {
			return nil, ErrUnavailable
		}
	}
	return values, nil
}
