//go:build contest_sql

package postgres

import (
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

func TestRatingPostgreSQLTabSwitches(t *testing.T) {
	ctx, db, store, _, _ := newRatingFixture(t, 2)
	ddl, err := os.ReadFile("../../../../migrations-focus/00003_tab_switches.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, strings.Split(string(ddl), "-- +goose Down")[0]); err != nil {
		t.Fatal(err)
	}
	release := application.UnsupportedRelease{Standard: true, Start: time.Now().UTC().Add(-24 * time.Hour), End: time.Now().UTC().Add(24 * time.Hour), TabSwitches: true}
	f := application.NewFocus(store, release)
	user := auth.Claims{UserID: uuid.NewString(), Role: rbac.RoleUser}
	staff := auth.Claims{UserID: uuid.NewString(), Role: rbac.RoleModerator}
	live := uuid.NewString()
	err = store.Transact(ctx, live, func(base application.Tx) error {
		tx := base.(application.FocusTx)
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if err = tx.SaveContest(domain.Contest{ID: live, CurrentRevision: 1}); err != nil {
			return err
		}
		s := domain.NewSchedule(now.Add(-time.Minute), []int64{1, 2, 3, 4})
		s.Revision = 1
		if err = tx.InsertSchedule(s); err != nil {
			return err
		}
		if err = tx.SaveMetadata(domain.Metadata{Title: "Focus fixture", CreatorID: staff.UserID, CreatedAt: now, RatingReleaseID: release.Binding(now), TabSwitchRule: true, Draft: s}); err != nil {
			return err
		}
		return tx.InsertRegistration(domain.Registration{ID: uuid.NewString(), UserID: user.UserID})
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Report(ctx, live, uuid.NewString(), staff); !errors.Is(err, application.ErrForbidden) {
		t.Fatal("unregistered", err)
	}
	if _, err = f.Review(ctx, live, staff); !errors.Is(err, application.ErrConflict) {
		t.Fatal("premature review", err)
	}
	first := uuid.NewString()
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if n, err := f.Report(ctx, live, first, user); err != nil || n != 1 {
				t.Errorf("duplicate %d %v", n, err)
			}
		}()
	}
	wg.Wait()
	for _, want := range []int{2, 3, 3} {
		if n, err := f.Report(ctx, live, uuid.NewString(), user); err != nil || n != want {
			t.Fatalf("report %d %v", n, err)
		}
	}
	if n, err := f.Report(ctx, live, first, user); err != nil || n != 3 {
		t.Fatal("stale retry", n, err)
	}
	// Exercise a separate finalized fixture through the real rating application path.
	id, users := seedRatingContestPolicy(t, ctx, store, 3, nil, true, release)
	user.UserID = users[0]
	if _, err = f.Report(ctx, id, uuid.NewString(), user); !errors.Is(err, application.ErrConflict) {
		t.Fatal("late report", err)
	}
	if _, err = f.Review(ctx, id, user); !errors.Is(err, application.ErrForbidden) {
		t.Fatal("learner review", err)
	}
	for i := 1; i <= 3; i++ {
		if _, err = db.ExecContext(ctx, "INSERT INTO contest_tab_switches VALUES($1,$2,$3,$4,clock_timestamp()-interval '2 hours')", id, user.UserID, uuid.NewString(), i); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := f.Review(ctx, id, staff)
	if err != nil || len(ids) != 1 || ids[0] != user.UserID {
		t.Fatal(ids, err)
	}
	provider := application.NewEligibilityProvider(compositeSQLAccounts{}, application.NewDisqualifications(store, release), release, f)
	ratings := application.NewRatings(store, newUUID, provider)
	result, err := ratings.Apply(ctx, id)
	if err != nil || !result.Eligibility.FlagsAvailable || len(result.Changes) != 2 {
		t.Fatal("rating", err, len(result.Changes))
	}
	for _, change := range result.Changes {
		if change.UserID == user.UserID {
			t.Fatal("flagged entrant rated")
		}
	}
	if again, err := ratings.Apply(ctx, id); err != nil || again.ID != result.ID {
		t.Fatal("rating replay", err)
	}
	historical := release
	historical.TabSwitches = false
	previous, _ := seedRatingContestPolicy(t, ctx, store, 3, nil, true, historical)
	prior, err := ratings.Apply(ctx, previous)
	if err != nil || prior.Eligibility.FlagsAvailable || len(prior.Changes) != 3 {
		t.Fatal("prior policy", err)
	}
}
