package application

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/contest/internal/domain"
)

type accountEvidenceFunc func(context.Context, domain.RatingEligibilityRequest) (domain.RatingAccountEvidence, error)

func (f accountEvidenceFunc) Snapshot(c context.Context, r domain.RatingEligibilityRequest) (domain.RatingAccountEvidence, error) {
	return f(c, r)
}

type scopedCapabilityFunc func(context.Context, domain.RatingEligibilityRequest) (domain.RatingCapabilityEvidence, error)

func (f scopedCapabilityFunc) Snapshot(c context.Context, r domain.RatingEligibilityRequest) (domain.RatingCapabilityEvidence, error) {
	return f(c, r)
}

type flagsEvidenceFunc func(context.Context, domain.RatingEligibilityRequest) (domain.RatingFlagEvidence, error)

func (f flagsEvidenceFunc) Snapshot(c context.Context, r domain.RatingEligibilityRequest) (domain.RatingFlagEvidence, error) {
	return f(c, r)
}

type dqEvidenceFunc func(context.Context, string, domain.RatingEligibilityRequest) (domain.RatingDisqualificationEvidence, error)

func (f dqEvidenceFunc) Snapshot(c context.Context, s string, r domain.RatingEligibilityRequest) (domain.RatingDisqualificationEvidence, error) {
	return f(c, s, r)
}

type compositeFixture struct {
	request    domain.RatingEligibilityRequest
	accounts   domain.RatingAccountEvidence
	capability domain.RatingCapabilityEvidence
	proof      domain.RatingDisqualificationEvidence
	flags      domain.RatingFlagEvidence
}

func newCompositeFixture(t *testing.T) *compositeFixture {
	t.Helper()
	cutoff := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	scope := domain.RatingEligibilityRequest{ContestID: uuid.NewString(), RatingInputID: uuid.NewString(), SnapshotID: uuid.NewString(), Cutoff: cutoff, Participants: []string{uuid.NewString(), uuid.NewString()}}
	slices.Sort(scope.Participants)
	coverage := cutoff.Add(-time.Hour)
	capability := domain.RatingCapabilityEvidence{ID: uuid.NewString(), Scope: cloneRatingRequest(scope), Complete: true, Capability: domain.DisqualificationNotImplemented, Policy: domain.UnsupportedDisqualificationPolicy, CoverageStartedAt: coverage}
	proof, err := unsupportedDisqualificationEvidence(scope, &domain.DisqualificationDeclaration{Policy: capability.Policy, RecordedAt: coverage})
	if err != nil {
		t.Fatal(err)
	}
	accounts := domain.RatingAccountEvidence{ID: uuid.NewString(), Request: cloneRatingRequest(scope), CoverageStartedAt: coverage, AccountsComplete: true, Accounts: []domain.RatingAccountProof{}}
	for _, user := range scope.Participants {
		accounts.Accounts = append(accounts.Accounts, domain.RatingAccountProof{UserID: user, Known: true, Present: true, Active: true, Revision: 1, EffectiveAt: &coverage})
	}
	flagsCapability := capability
	flagsCapability.ID = uuid.NewString()
	flagsCapability.Policy = "explicit-f22-unavailable-v1"
	return &compositeFixture{scope, accounts, capability, proof, domain.RatingFlagEvidence{Capability: flagsCapability, FlaggedUserIDs: []string{}}}
}
func (f *compositeFixture) provider() *EligibilityProvider {
	return NewEligibilityProvider(accountEvidenceFunc(func(context.Context, domain.RatingEligibilityRequest) (domain.RatingAccountEvidence, error) {
		return f.accounts, nil
	}), dqEvidenceFunc(func(_ context.Context, caller string, _ domain.RatingEligibilityRequest) (domain.RatingDisqualificationEvidence, error) {
		if caller != RatingDisqualificationCaller {
			return domain.RatingDisqualificationEvidence{}, ErrInvalid
		}
		return f.proof, nil
	}), scopedCapabilityFunc(func(context.Context, domain.RatingEligibilityRequest) (domain.RatingCapabilityEvidence, error) {
		return f.capability, nil
	}), flagsEvidenceFunc(func(context.Context, domain.RatingEligibilityRequest) (domain.RatingFlagEvidence, error) {
		return f.flags, nil
	}))
}
func TestCompositeEligibilityCanonicalRecovery(t *testing.T) {
	f := newCompositeFixture(t)
	first, err := f.provider().Snapshot(context.Background(), f.request)
	if err != nil || !first.Complete || len(first.Participants) != 2 || first.Provenance == nil || first.FlagsAvailable {
		t.Fatalf("complete %+v %v", first, err)
	}
	original := slices.Clone(f.accounts.Accounts)
	slices.Reverse(f.accounts.Accounts)
	retry := cloneRatingRequest(f.request)
	slices.Reverse(retry.Participants)
	retry.Cutoff = retry.Cutoff.In(time.FixedZone("offset", 7*3600))
	again, err := f.provider().Snapshot(context.Background(), retry)
	if err != nil || !reflect.DeepEqual(first, again) {
		t.Fatalf("unstable recovery %+v %v", again, err)
	}
	if f.accounts.Accounts[0].UserID != original[1].UserID {
		t.Fatal("source response mutated")
	}
	*first.Provenance.Accounts.Accounts[0].EffectiveAt = time.Time{}
	if f.accounts.Accounts[0].EffectiveAt.IsZero() {
		t.Fatal("account time alias")
	}
	// A historical known-absent account is resolved but ineligible, not unknown.
	f.accounts.Accounts[0] = domain.RatingAccountProof{UserID: f.accounts.Accounts[0].UserID, Known: true}
	result, err := f.provider().Snapshot(context.Background(), f.request)
	if err != nil || result.Participants[1].Active {
		t.Fatalf("known absent %+v %v", result, err)
	}
}
func TestCompositeEligibilityRejectsIncompleteAuthorities(t *testing.T) {
	cases := map[string]func(*compositeFixture){
		"accounts-only incomplete":       func(f *compositeFixture) { f.accounts.AccountsComplete = false },
		"unknown account":                func(f *compositeFixture) { f.accounts.Accounts[0].Known = false },
		"account coverage":               func(f *compositeFixture) { f.accounts.CoverageStartedAt = f.request.Cutoff.Add(time.Second) },
		"account scope":                  func(f *compositeFixture) { f.accounts.Request.SnapshotID = uuid.NewString() },
		"missing account":                func(f *compositeFixture) { f.accounts.Accounts = f.accounts.Accounts[:1] },
		"duplicate account":              func(f *compositeFixture) { f.accounts.Accounts[0] = f.accounts.Accounts[1] },
		"negative revision":              func(f *compositeFixture) { f.accounts.Accounts[0].Revision = -1 },
		"zero revision invented present": func(f *compositeFixture) { f.accounts.Accounts[0].Revision = 0 },
		"missing historical timestamp":   func(f *compositeFixture) { f.accounts.Accounts[0].EffectiveAt = nil },
		"future account fact": func(f *compositeFixture) {
			after := f.request.Cutoff.Add(time.Second)
			f.accounts.Accounts[0].EffectiveAt = &after
		},
		"precoverage fact": func(f *compositeFixture) {
			before := f.accounts.CoverageStartedAt.Add(-time.Second)
			f.accounts.Accounts[0].EffectiveAt = &before
		},
		"capability incomplete":  func(f *compositeFixture) { f.capability.Complete = false },
		"capability unknown":     func(f *compositeFixture) { f.capability.Capability = "" },
		"introduced capability":  func(f *compositeFixture) { f.capability.Capability = domain.DisqualificationAvailable },
		"capability uncovered":   func(f *compositeFixture) { f.capability.CoverageStartedAt = f.request.Cutoff.Add(time.Second) },
		"capability ended":       func(f *compositeFixture) { end := f.request.Cutoff; f.capability.CoverageEndedAt = &end },
		"capability scope":       func(f *compositeFixture) { f.capability.Scope.RatingInputID = uuid.NewString() },
		"missing proof":          func(f *compositeFixture) { f.proof = domain.RatingDisqualificationEvidence{} },
		"nil dq subset":          func(f *compositeFixture) { f.proof.DisqualifiedUserIDs = nil },
		"changed proof identity": func(f *compositeFixture) { f.proof.ID = uuid.NewString() },
		"missing flags":          func(f *compositeFixture) { f.flags = domain.RatingFlagEvidence{} },
		"flag unknown":           func(f *compositeFixture) { f.flags.Capability.Capability = "" },
		"flag coverage":          func(f *compositeFixture) { f.flags.Capability.CoverageStartedAt = f.request.Cutoff.Add(time.Second) },
		"flag scope":             func(f *compositeFixture) { f.flags.Capability.Scope.ContestID = uuid.NewString() },
		"nil flagged subset":     func(f *compositeFixture) { f.flags.FlaggedUserIDs = nil },
		"unsupported with flag":  func(f *compositeFixture) { f.flags.FlaggedUserIDs = []string{f.request.Participants[0]} },
		"foreign flag": func(f *compositeFixture) {
			f.flags.Capability.Capability = domain.DisqualificationAvailable
			f.flags.FlaggedUserIDs = []string{uuid.NewString()}
		},
		"duplicate flag": func(f *compositeFixture) {
			f.flags.Capability.Capability = domain.DisqualificationAvailable
			f.flags.FlaggedUserIDs = []string{f.request.Participants[0], f.request.Participants[0]}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f := newCompositeFixture(t)
			mutate(f)
			result, err := f.provider().Snapshot(context.Background(), f.request)
			if !errors.Is(err, ErrUnavailable) || result.Complete {
				t.Fatalf("invalid evidence completed %+v %v", result, err)
			}
		})
	}
}
func TestCompositeEligibilityExplicitAvailableFlags(t *testing.T) {
	f := newCompositeFixture(t)
	f.flags.Capability.Capability = domain.DisqualificationAvailable
	f.flags.FlaggedUserIDs = []string{f.request.Participants[0]}
	result, err := f.provider().Snapshot(context.Background(), f.request)
	if err != nil || !result.FlagsAvailable || !result.Participants[0].Flagged || result.Participants[1].Flagged {
		t.Fatalf("flagged %+v %v", result, err)
	}
	// Coverage begins inclusively; the later end is exclusive.
	f.capability.CoverageStartedAt = f.request.Cutoff
	end := f.request.Cutoff.Add(time.Second)
	f.capability.CoverageEndedAt = &end
	if _, err := f.provider().Snapshot(context.Background(), f.request); err != nil {
		t.Fatal(err)
	}
}
func TestCompositeEligibilityDependencyFailureAndCancellation(t *testing.T) {
	f := newCompositeFixture(t)
	for _, part := range []string{"accounts", "disqualifications", "capabilities", "flags", "missing"} {
		t.Run(part, func(t *testing.T) {
			p := f.provider()
			private := errors.New("private account detail must not escape")
			switch part {
			case "accounts":
				p.accounts = accountEvidenceFunc(func(context.Context, domain.RatingEligibilityRequest) (domain.RatingAccountEvidence, error) {
					return f.accounts, private
				})
			case "disqualifications":
				p.disqualifications = dqEvidenceFunc(func(context.Context, string, domain.RatingEligibilityRequest) (domain.RatingDisqualificationEvidence, error) {
					return f.proof, private
				})
			case "capabilities":
				p.capabilities = scopedCapabilityFunc(func(context.Context, domain.RatingEligibilityRequest) (domain.RatingCapabilityEvidence, error) {
					return f.capability, private
				})
			case "flags":
				p.flags = flagsEvidenceFunc(func(context.Context, domain.RatingEligibilityRequest) (domain.RatingFlagEvidence, error) {
					return f.flags, private
				})
			default:
				p.flags = nil
			}
			if _, err := p.Snapshot(context.Background(), f.request); err != ErrUnavailable {
				t.Fatalf("dependency error leaked %v", err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.provider().Snapshot(ctx, f.request); err != ErrUnavailable {
		t.Fatal(err)
	}
	// A malicious adapter cannot alter the canonical request via a shared slice.
	p := f.provider()
	p.accounts = accountEvidenceFunc(func(_ context.Context, r domain.RatingEligibilityRequest) (domain.RatingAccountEvidence, error) {
		r.Participants[0] = "invalid"
		return f.accounts, nil
	})
	if _, err := p.Snapshot(context.Background(), f.request); err != nil {
		t.Fatal(err)
	}
	if !domain.IsCanonicalUUID(f.request.Participants[0]) {
		t.Fatal("caller mutated")
	}
}
