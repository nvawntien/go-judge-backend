//go:build contest_sql

package postgres

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

// Controlled owning account/F22/deployment proofs are integration fixtures, not
// production adapters. The Contest disqualification source and SQL are real.
type compositeSQLAccounts struct{ unknown bool }

func (s compositeSQLAccounts) Snapshot(_ context.Context, r domain.RatingEligibilityRequest) (domain.RatingAccountEvidence, error) {
	coverage := r.Cutoff.Add(-time.Hour)
	result := domain.RatingAccountEvidence{ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("fixture-accounts"+r.RatingInputID)).String(), Request: r, CoverageStartedAt: coverage, AccountsComplete: true, Accounts: []domain.RatingAccountProof{}}
	for _, user := range r.Participants {
		result.Accounts = append(result.Accounts, domain.RatingAccountProof{UserID: user, Known: !s.unknown, Present: true, Active: true, Revision: 1, EffectiveAt: &coverage})
	}
	return result, nil
}

type compositeSQLCapability struct{ introduced bool }

func (s compositeSQLCapability) Snapshot(_ context.Context, r domain.RatingEligibilityRequest) (domain.RatingCapabilityEvidence, error) {
	capability := domain.DisqualificationNotImplemented
	if s.introduced {
		capability = domain.DisqualificationAvailable
	}
	return domain.RatingCapabilityEvidence{ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("fixture-capability"+r.RatingInputID)).String(), Scope: r, Complete: true, Capability: capability, Policy: domain.UnsupportedDisqualificationPolicy, CoverageStartedAt: r.Cutoff.Add(-time.Hour)}, nil
}

type compositeSQLFlags struct{}

func (compositeSQLFlags) Snapshot(ctx context.Context, r domain.RatingEligibilityRequest) (domain.RatingFlagEvidence, error) {
	capability, err := (compositeSQLCapability{}).Snapshot(ctx, r)
	capability.ID = uuid.NewSHA1(uuid.NameSpaceOID, []byte("fixture-flags"+r.RatingInputID)).String()
	capability.Policy = "explicit-fixture-f22-unavailable-v1"
	return domain.RatingFlagEvidence{Capability: capability, FlaggedUserIDs: []string{}}, err
}
func TestRatingPostgreSQLCompositeEligibilityApplicationRecovery(t *testing.T) {
	ctx, db, store, _, _ := newRatingFixture(t, 2)
	id, _ := seedRatingContestPolicy(t, ctx, store, 2, nil, true)
	authority := application.NewDisqualifications(store, disqualificationCapability(func(context.Context, domain.RatingEligibilityRequest) (string, error) {
		return domain.DisqualificationNotImplemented, nil
	}))
	provider := application.NewEligibilityProvider(compositeSQLAccounts{unknown: true}, authority, compositeSQLCapability{}, compositeSQLFlags{})
	if _, err := application.NewRatings(store, newUUID, provider).Apply(ctx, id); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("unknown historical accounts completed %v", err)
	}
	provider = application.NewEligibilityProvider(compositeSQLAccounts{}, authority, compositeSQLCapability{introduced: true}, compositeSQLFlags{})
	if _, err := application.NewRatings(store, newUUID, provider).Apply(ctx, id); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("introduced capability fell back %v", err)
	}
	provider = application.NewEligibilityProvider(compositeSQLAccounts{}, authority, compositeSQLCapability{}, compositeSQLFlags{})
	applied, err := application.NewRatings(store, newUUID, provider).Apply(ctx, id)
	if err != nil || len(applied.Changes) != 2 || applied.Changes[0].NewRating != 1596 || applied.Changes[1].NewRating != 1402 || applied.Eligibility.Provenance == nil {
		t.Fatalf("composite golden %+v %v", applied, err)
	}
	provenance := applied.Eligibility.Provenance
	if !provenance.Accounts.AccountsComplete || !provenance.Flags.Capability.Complete || provenance.DisqualificationCapability.Policy != domain.UnsupportedDisqualificationPolicy {
		t.Fatalf("missing provenance %+v", provenance)
	}
	// Simulate a restarted composition with all remote sources unavailable. The
	// committed application must be recovered BEFORE attempting any new evidence.
	recovered, err := application.NewRatings(store, newUUID, application.NewEligibilityProvider(nil, nil, nil, nil)).Apply(ctx, id)
	if err != nil || !reflect.DeepEqual(applied, recovered) {
		t.Fatalf("replay changed frozen provenance %+v %v", recovered, err)
	}
	var applications, histories, publications int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_rating_applications WHERE contest_id=$1`, id).Scan(&applications); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_rating_history WHERE contest_id=$1`, id).Scan(&histories); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_publications WHERE message_key=$1 AND full_type='astracode.contest.finished.v1'`, id).Scan(&publications); err != nil {
		t.Fatal(err)
	}
	if applications != 1 || histories != 2 || publications != 1 {
		t.Fatalf("duplicate effects applications=%d history=%d publications=%d", applications, histories, publications)
	}
}

func TestStandardReleasePostgreSQL(t *testing.T) {
	ctx, _, store, _, _ := newRatingFixture(t, 2)
	release := application.UnsupportedRelease{Standard: true, Start: time.Now().UTC().Add(-24 * time.Hour), End: time.Now().UTC().Add(24 * time.Hour)}
	apply := func(id string, r application.UnsupportedRelease) error {
		provider := application.NewEligibilityProvider(compositeSQLAccounts{}, application.NewDisqualifications(store, r), r, application.UnsupportedFlags{Release: r})
		_, err := application.NewRatings(store, newUUID, provider).Apply(ctx, id)
		return err
	}
	legacy, _ := seedRatingContestPolicy(t, ctx, store, 2, nil, true)
	if err := apply(legacy, release); !errors.Is(err, application.ErrUnavailable) {
		t.Fatal("legacy application", err)
	}
	id, _ := seedRatingContestPolicy(t, ctx, store, 2, nil, true, release)
	for _, contest := range []string{legacy, id} {
		err := store.Transact(ctx, contest, func(base application.Tx) error {
			tx := base.(application.MetadataTx)
			m, err := tx.Metadata()
			if err != nil {
				return err
			}
			m.RatingReleaseID = "replaced"
			return tx.SaveMetadata(*m)
		})
		if !errors.Is(err, application.ErrConflict) {
			t.Fatal("release binding changed", err)
		}
	}
	changed := release
	changed.End = changed.End.Add(time.Second)
	if err := apply(id, changed); !errors.Is(err, application.ErrUnavailable) {
		t.Fatal("changed release", err)
	}
	if err := apply(id, release); err != nil {
		t.Fatal(err)
	}
}
