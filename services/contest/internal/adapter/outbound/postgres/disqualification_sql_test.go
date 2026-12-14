//go:build contest_sql

package postgres

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

type disqualificationCapability func(context.Context, domain.RatingEligibilityRequest) (string, error)

func (disqualificationCapability) CoversCreation(m domain.Metadata) bool {
	return m.RatingReleaseID == ""
}

func (f disqualificationCapability) Capability(ctx context.Context, r domain.RatingEligibilityRequest) (string, error) {
	return f(ctx, r)
}

type releaseEligibilitySource struct {
	authority      *application.Disqualifications
	unknownAccount bool
}

func (s releaseEligibilitySource) Snapshot(ctx context.Context, r domain.RatingEligibilityRequest) (domain.RatingEligibility, error) {
	result := knownEligibility(r) // controlled owning historical account/flag evidence only
	proof, err := s.authority.Snapshot(ctx, application.RatingDisqualificationCaller, r)
	if err != nil {
		return domain.RatingEligibility{}, err
	}
	result.Disqualifications = &proof
	if s.unknownAccount {
		result.Participants[0].Known = false
	}
	return result, nil
}

func TestRatingPostgreSQLUnsupportedDisqualificationEvidence(t *testing.T) {
	ctx, db, store, historical, _ := newRatingFixture(t, 2)
	explicitUnsupported := disqualificationCapability(func(context.Context, domain.RatingEligibilityRequest) (string, error) {
		return domain.DisqualificationNotImplemented, nil
	})
	authority := application.NewDisqualifications(store, explicitUnsupported)
	scope := func(id string) domain.RatingEligibilityRequest {
		var state domain.ResultState
		if err := store.Transact(ctx, id, func(base application.Tx) error {
			var err error
			state, err = base.(application.ResultsTx).ResultState()
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return domain.RatingEligibilityRequest{ContestID: id, RatingInputID: state.RatingInputID, SnapshotID: state.SnapshotID, Cutoff: state.SnapshotCutoff, Participants: []string{"b0000000-0000-4000-8000-000000000001", "b0000000-0000-4000-8000-000000000002"}}
	}
	if _, err := authority.Snapshot(ctx, application.RatingDisqualificationCaller, scope(historical)); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("retroactive empty policy on historical contest %v", err)
	}
	id, _ := seedRatingContestPolicy(t, ctx, store, 2, nil, true)
	request := scope(id)
	first, err := authority.Snapshot(ctx, application.RatingDisqualificationCaller, request)
	if err != nil || !first.Complete || first.Capability != domain.DisqualificationNotImplemented || first.Policy != domain.UnsupportedDisqualificationPolicy || first.DisqualifiedUserIDs == nil || len(first.DisqualifiedUserIDs) != 0 {
		t.Fatalf("explicit empty proof %+v %v", first, err)
	}
	retry := request
	retry.Participants = slices.Clone(request.Participants)
	slices.Reverse(retry.Participants)
	retry.Cutoff = retry.Cutoff.In(time.FixedZone("offset", 7*60*60))
	again, err := authority.Snapshot(ctx, application.RatingDisqualificationCaller, retry)
	if err != nil || !reflect.DeepEqual(first, again) {
		t.Fatalf("retry changed evidence %+v %v", again, err)
	}
	if retry.Participants[0] != request.Participants[1] {
		t.Fatal("source mutated caller candidate order")
	}
	for _, name := range []string{"failed", "unknown", "available", "absent"} {
		t.Run(name, func(t *testing.T) {
			var capability application.DisqualificationCapabilitySource = disqualificationCapability(func(context.Context, domain.RatingEligibilityRequest) (string, error) {
				switch name {
				case "failed":
					return "", errors.New("private evidence unavailable")
				case "unknown":
					return "", nil
				default:
					return domain.DisqualificationAvailable, nil
				}
			})
			if name == "absent" {
				capability = nil
			}
			unavailable := application.NewDisqualifications(store, capability)
			if proof, err := unavailable.Snapshot(ctx, application.RatingDisqualificationCaller, request); !errors.Is(err, application.ErrUnavailable) || proof.Complete {
				t.Fatalf("%s became empty evidence %+v %v", name, proof, err)
			}
			if _, err := application.NewRatings(store, newUUID, releaseEligibilitySource{authority: unavailable}).Apply(ctx, id); !errors.Is(err, application.ErrUnavailable) {
				t.Fatalf("%s silently fell back while applying %v", name, err)
			}
		})
	}
	// Missing proof is not an empty set even when a creation marker exists.
	missing := eligibilityReply(func(r domain.RatingEligibilityRequest) domain.RatingEligibility {
		v := knownEligibility(r)
		v.Disqualifications = nil
		return v
	})
	if _, err := application.NewRatings(store, newUUID, missing).Apply(ctx, id); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("missing data defaulted false %v", err)
	}
	if _, err := application.NewRatings(store, newUUID, releaseEligibilitySource{authority: authority, unknownAccount: true}).Apply(ctx, id); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("empty dq proof substituted historical Auth %v", err)
	}
	for _, mutate := range []func(*domain.RatingEligibilityRequest){func(r *domain.RatingEligibilityRequest) { r.SnapshotID = uuid.NewString() }, func(r *domain.RatingEligibilityRequest) { r.RatingInputID = uuid.NewString() }, func(r *domain.RatingEligibilityRequest) { r.Cutoff = r.Cutoff.Add(time.Second) }, func(r *domain.RatingEligibilityRequest) { r.Participants = r.Participants[:1] }} {
		changed := request
		changed.Participants = slices.Clone(request.Participants)
		mutate(&changed)
		if _, err := authority.Snapshot(ctx, application.RatingDisqualificationCaller, changed); !errors.Is(err, application.ErrConflict) {
			t.Fatalf("mismatched scope granted %+v %v", changed, err)
		}
	}
	// A native adapter cannot rewrite the protected full candidate set through an
	// aliased request slice. Such a response must fail without a normal effect.
	mutating := eligibilityReply(func(r domain.RatingEligibilityRequest) domain.RatingEligibility {
		r.Participants[0] = "b0000000-0000-4000-8000-000000000999"
		return knownEligibility(r)
	})
	if _, err := application.NewRatings(store, newUUID, mutating).Apply(ctx, id); !errors.Is(err, application.ErrConflict) {
		t.Fatalf("adapter rewrote canonical pool %v", err)
	}
	guardedCapability := disqualificationCapability(func(_ context.Context, r domain.RatingEligibilityRequest) (string, error) {
		r.Participants[0] = "invalid"
		return domain.DisqualificationNotImplemented, nil
	})
	protected, err := application.NewDisqualifications(store, guardedCapability).Snapshot(ctx, application.RatingDisqualificationCaller, request)
	if err != nil || !reflect.DeepEqual(protected, first) {
		t.Fatalf("capability adapter changed frozen scope %+v %v", protected, err)
	}

	rated, err := application.NewRatings(store, newUUID, releaseEligibilitySource{authority: authority}).Apply(ctx, id)
	if err != nil || len(rated.Changes) != 2 || rated.Changes[0].Delta != 96 || rated.Changes[1].Delta != -98 || !reflect.DeepEqual(rated.Eligibility.Disqualifications, &first) {
		t.Fatalf("rated proof not persisted %+v %v", rated, err)
	}
	recovered, err := application.NewRatings(store, newUUID, nil).Apply(ctx, id)
	if err != nil || !reflect.DeepEqual(rated, recovered) {
		t.Fatalf("normal replay changed frozen evidence %+v %v", recovered, err)
	}
	var history int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_rating_history WHERE contest_id=$1`, id).Scan(&history); err != nil || history != 2 {
		t.Fatalf("duplicate history%d %v", history, err)
	}
}

func TestRatingPostgreSQLNewCreationDeclarationNotBackfilled(t *testing.T) {
	ctx, db, _ := newContestSQLFixture(t, true)
	publisher, err := NewPublisher(db, newUUID)
	if err != nil {
		t.Fatal(err)
	}
	store := NewLifecycleStore(db, publisher)
	management := application.NewManagement(store, application.NewCore(store, newUUID), nil)
	var now time.Time
	if err := db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		t.Fatal(err)
	}
	draft := domain.Schedule{StartsAt: now.Add(time.Hour), EndsAt: now.Add(150 * time.Minute), ProblemIDs: []int64{1, 2, 3, 4}}
	actor := auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin}
	id := uuid.NewString()
	created, err := management.Create(ctx, id, "release declaration", draft, actor)
	if err != nil || created.DisqualificationPolicy == nil || created.DisqualificationPolicy.Policy != domain.UnsupportedDisqualificationPolicy || !created.DisqualificationPolicy.RecordedAt.Equal(created.CreatedAt) {
		t.Fatalf("new declaration %+v %v", created, err)
	}
	// Explicitly seed a pre-enrollment record, then exercise a genuine API retry.
	legacy := created
	legacy.DisqualificationPolicy = nil
	if err := store.Transact(ctx, id, func(tx application.Tx) error { return tx.(application.MetadataTx).SaveMetadata(legacy) }); err != nil {
		t.Fatal(err)
	}
	retry, err := management.Create(ctx, id, "release declaration", draft, actor)
	if err != nil || retry.DisqualificationPolicy != nil {
		t.Fatalf("historical create retry backfilled policy %+v %v", retry, err)
	}
}
