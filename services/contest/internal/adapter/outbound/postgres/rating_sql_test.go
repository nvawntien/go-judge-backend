//go:build contest_sql

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	inbound "go-judge-system/services/contest/internal/adapter/inbound/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

type eligibilityReply func(domain.RatingEligibilityRequest) domain.RatingEligibility

func (f eligibilityReply) Snapshot(_ context.Context, r domain.RatingEligibilityRequest) (domain.RatingEligibility, error) {
	return f(r), nil
}
func knownEligibility(r domain.RatingEligibilityRequest) domain.RatingEligibility {
	result := domain.RatingEligibility{ID: uuid.NewString(), ContestID: r.ContestID, RatingInputID: r.RatingInputID, SnapshotID: r.SnapshotID, Cutoff: r.Cutoff, Complete: true, FlagsAvailable: true, Participants: []domain.RatingEligibilityEntry{}}
	result.Disqualifications = &domain.RatingDisqualificationEvidence{ID: uuid.NewString(), Scope: r, Complete: true, Capability: domain.DisqualificationAvailable, DisqualifiedUserIDs: []string{}}
	for _, user := range r.Participants {
		result.Participants = append(result.Participants, domain.RatingEligibilityEntry{UserID: user, Known: true, Active: true})
	}
	return result
}

func newRatingFixture(t *testing.T, count int) (context.Context, *sql.DB, *Store, string, []string) {
	t.Helper()
	ctx, db, _ := newContestSQLFixture(t, true)
	db.SetMaxOpenConns(8)
	ddl, err := os.ReadFile("../../../../migrations/00002_rating.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, strings.Split(string(ddl), "-- +goose Down")[0]); err != nil {
		t.Fatal(err)
	}
	publisher, err := NewPublisher(db, newUUID)
	if err != nil {
		t.Fatal(err)
	}
	store := NewLifecycleStore(db, publisher)
	id, users := seedRatingContest(t, ctx, store, count)
	return ctx, db, store, id, users
}

// Historical fixture state is installed only inside the authorized disposable
// database. Finalization still executes its actual application and Outbox path;
// private snapshot/account evidence here is controlled test evidence, not RPC.
func seedRatingContest(t *testing.T, ctx context.Context, store *Store, count int) (string, []string) {
	return seedRatingContestAt(t, ctx, store, count, nil)
}

func seedRatingContestAt(t *testing.T, ctx context.Context, store *Store, count int, at *time.Time) (string, []string) {
	return seedRatingContestPolicy(t, ctx, store, count, at, false)
}

func seedRatingContestPolicy(t *testing.T, ctx context.Context, store *Store, count int, at *time.Time, releasePolicy bool, releases ...application.UnsupportedRelease) (string, []string) {
	t.Helper()
	id := uuid.NewString()
	var previousSubmission int64
	if err := store.db.QueryRowContext(ctx, `SELECT COALESCE(max(submission_id),0) FROM contest_admissions`).Scan(&previousSubmission); err != nil {
		t.Fatal(err)
	}
	users := []string{}
	for i := 0; i < count; i++ {
		users = append(users, fmt.Sprintf("b0000000-0000-4000-8000-%012d", i+1))
	}
	if err := store.Transact(ctx, id, func(base application.Tx) error {
		tx := base.(application.ResultsTx)
		now, err := tx.Now()
		if err != nil {
			return err
		}
		schedule := domain.Schedule{Revision: 1, StartsAt: now.Add(-3 * time.Hour), EndsAt: now.Add(-90 * time.Minute), ProblemIDs: []int64{1, 2, 3, 4}}
		if err := tx.SaveContest(domain.Contest{ID: id, CurrentRevision: 1, SchedulerEvidenceComplete: true, SchedulerIDs: []string{sqlIDPrefix + "91"}}); err != nil {
			return err
		}
		if err := tx.InsertSchedule(schedule); err != nil {
			return err
		}
		metadata := domain.Metadata{Title: "Historical rating fixture", CreatorID: sqlIDPrefix + "90", Draft: schedule, CreatedAt: now.Add(-4 * time.Hour)}
		if releasePolicy {
			if len(releases) > 0 {
				metadata.TabSwitchRule = releases[0].TabSwitches
				metadata.RatingReleaseID = releases[0].Binding(metadata.CreatedAt)
			}
			metadata.DisqualificationPolicy = &domain.DisqualificationDeclaration{Policy: domain.UnsupportedDisqualificationPolicy, RecordedAt: metadata.CreatedAt}
		}
		if err := base.(application.MetadataTx).SaveMetadata(metadata); err != nil {
			return err
		}
		for i, user := range users {
			registration := domain.Registration{ID: uuid.NewString(), UserID: user}
			if err := tx.InsertRegistration(registration); err != nil {
				return err
			}
			admission := domain.Admission{Binding: domain.AdmissionBinding{ContestID: id, OperationID: uuid.NewString(), UserID: user, ProblemID: 1, SubmissionID: previousSubmission + int64(i+1)}, RegistrationID: registration.ID, ScheduleRevision: 1, AdmittedAt: schedule.StartsAt.Add(time.Duration(i+1) * time.Minute)}
			if err := tx.InsertAdmission(admission); err != nil {
				return err
			}
		}
		if err := tx.InsertRegistration(domain.Registration{ID: uuid.NewString(), UserID: "b0000000-0000-4000-8000-000000009999"}); err != nil {
			return err
		} // no committed submission: never a rating candidate

		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reply := finalizationFunc(func(_ context.Context, request, contest string, ads []domain.Admission) (domain.FinalizationSnapshot, error) {
		result := domain.FinalizationSnapshot{RequestID: request, ContestID: contest, SnapshotID: request, Cutoff: time.Now().UTC(), Complete: true}
		for _, a := range ads {
			verdict := "accepted"
			if a.Binding.SubmissionID%2 == 0 {
				verdict = "wrong_answer"
			} // zero solves still qualifies
			snapshot := domain.StandingSubmission{SubmissionID: a.Binding.SubmissionID, ProblemID: a.Binding.ProblemID, UserID: a.Binding.UserID, AttemptID: uuid.NewString(), AttemptRevision: 1, AdmittedAt: a.AdmittedAt, Verdict: verdict}
			result.Operations = append(result.Operations, domain.ReconciledOperation{Binding: a.Binding, Status: "COMMITTED", Submission: &snapshot})
		}
		return result, nil
	})
	var finalizationStore application.Store = store
	if at != nil {
		finalizationStore = fixedRatingFinalizationStore{Store: store, now: *at}
	}
	if _, err := application.NewResults(finalizationStore, newUUID, reply).Finalize(ctx, id); err != nil {
		t.Fatal(err)
	}
	return id, users
}

func TestRatingPostgreSQLAtomicRetryHistoryAndOutbox(t *testing.T) {
	ctx, db, store, id, users := newRatingFixture(t, 2)
	broken := *store
	broken.publishRating = func(context.Context, *sql.Tx, domain.RatingApplication) error { return application.ErrUnavailable }
	if _, err := application.NewRatings(&broken, newUUID, eligibilityReply(knownEligibility)).Apply(ctx, id); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("publication failure %v", err)
	}
	for _, table := range []string{"contest_user_ratings", "contest_rating_history", "contest_rating_applications"} {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("partial %s=%d %v", table, n, err)
		}
	}
	ratings := application.NewRatings(store, newUUID, eligibilityReply(knownEligibility))
	var wg sync.WaitGroup
	applications := make(chan domain.RatingApplication, 12)
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := ratings.Apply(ctx, id)
			if err != nil {
				t.Errorf("concurrent rating: %v", err)
				return
			}
			applications <- v
		}()
	}
	wg.Wait()
	close(applications)
	var first domain.RatingApplication
	for v := range applications {
		if first.ID == "" {
			first = v
		} else if !reflect.DeepEqual(first, v) {
			t.Fatal("retry changed immutable application")
		}
	}
	if first.Algorithm != domain.RatingAlgorithm || len(first.Changes) != 2 || first.Changes[0].Delta != 96 || first.Changes[1].Delta != -98 {
		t.Fatalf("rated pool %+v", first)
	}
	var histories, completed int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_rating_history WHERE contest_id=$1`, id).Scan(&histories); err != nil || histories != 2 {
		t.Fatalf("history%d %v", histories, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_publications WHERE message_key=$1 AND full_type='astracode.contest.finished.v1'`, id).Scan(&completed); err != nil || completed != 1 {
		t.Fatalf("completion%d %v", completed, err)
	}
	recovered, err := application.NewRatings(store, newUUID, nil).Apply(ctx, id)
	if err != nil || !reflect.DeepEqual(recovered, first) {
		t.Fatalf("source-free recovery %+v %v", recovered, err)
	}
	for _, table := range []string{"contest_rating_history", "contest_rating_applications"} {
		if _, err := db.ExecContext(ctx, "DELETE FROM "+table+" WHERE contest_id=$1", id); err == nil {
			t.Fatalf("mutable %s", table)
		}
	}
	var final domain.ResultState
	if err := store.Transact(ctx, id, func(base application.Tx) error {
		var err error
		final, err = base.(application.ResultsTx).ResultState()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Later facts remain correction-only, even after normal rating completion.
	var admission domain.Admission
	var raw []byte
	if err := db.QueryRowContext(ctx, `SELECT body FROM contest_admissions WHERE contest_id=$1 AND user_id=$2`, id, users[0]).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &admission); err != nil {
		t.Fatal(err)
	}
	fact := domain.JudgedFact{ID: uuid.NewString(), Binding: admission.Binding, Submission: domain.StandingSubmission{SubmissionID: admission.Binding.SubmissionID, UserID: users[0], ProblemID: 1, AdmittedAt: admission.AdmittedAt, AttemptID: uuid.NewString(), AttemptRevision: 2, Verdict: "wrong_answer"}}
	if err := application.NewResults(store, newUUID, nil).Apply(ctx, fact); err != nil {
		t.Fatal(err)
	}
	again, err := ratings.Apply(ctx, id)
	if err != nil || !reflect.DeepEqual(again, first) {
		t.Fatalf("post-cutoff rerating %+v %v", again, err)
	}
	var correction domain.ResultCorrection
	if err := db.QueryRowContext(ctx, `SELECT body FROM contest_result_corrections WHERE contest_id=$1`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &correction); err != nil {
		t.Fatal(err)
	}
	if correction.RatingInputID != first.RatingInputID || correction.StandingsRevision != final.Revision {
		t.Fatal("unlinked correction")
	}
}

func TestRatingPostgreSQLEmptySingletonAndUnknown(t *testing.T) {
	for _, count := range []int{0, 1} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			ctx, db, store, id, _ := newRatingFixture(t, count)
			source := eligibilityReply(knownEligibility)
			if count == 1 {
				if _, err := application.NewRatings(store, newUUID, nil).Apply(ctx, id); !errors.Is(err, application.ErrUnavailable) {
					t.Fatalf("unknown source applied: %v", err)
				}
				unknown := eligibilityReply(func(r domain.RatingEligibilityRequest) domain.RatingEligibility {
					v := knownEligibility(r)
					v.Participants[0].Known = false
					return v
				})
				if _, err := application.NewRatings(store, newUUID, unknown).Apply(ctx, id); !errors.Is(err, application.ErrUnavailable) {
					t.Fatalf("unknown participant applied: %v", err)
				}
				mismatch := eligibilityReply(func(r domain.RatingEligibilityRequest) domain.RatingEligibility {
					v := knownEligibility(r)
					v.Cutoff = v.Cutoff.Add(time.Second)
					return v
				})
				if _, err := application.NewRatings(store, newUUID, mismatch).Apply(ctx, id); !errors.Is(err, application.ErrConflict) {
					t.Fatalf("wrong cutoff applied: %v", err)
				}
			} else {
				source = nil
			}
			applied, err := application.NewRatings(store, newUUID, source).Apply(ctx, id)
			if err != nil || len(applied.Changes) != count {
				t.Fatalf("pool%d %+v %v", count, applied, err)
			}
			if count == 1 && (applied.Changes[0].Delta != 0 || applied.Changes[0].NewRating != 1500) {
				t.Fatal("singleton changed rating")
			}
			var n int
			if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_rating_history`).Scan(&n); err != nil || n != count {
				t.Fatalf("history%d %v", n, err)
			}
		})
	}
}

func TestRatingPostgreSQLOverlappingContestsAndLostCommit(t *testing.T) {
	ctx, db, store, id, _ := newRatingFixture(t, 2)
	other, _ := seedRatingContest(t, ctx, store, 2)
	var wg sync.WaitGroup
	for _, contest := range []string{id, other} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			if _, err := application.NewRatings(store, newUUID, eligibilityReply(knownEligibility)).Apply(ctx, id); err != nil {
				t.Errorf("overlap %v", err)
			}
		}(contest)
	}
	wg.Wait()
	var rows int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_user_ratings WHERE revision=2`).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("lost overlapping update %d %v", rows, err)
	}
	history, err := db.QueryContext(ctx, `SELECT user_id::text,body FROM contest_rating_history ORDER BY user_id,user_revision`)
	if err != nil {
		t.Fatal(err)
	}
	previous := map[string]int{}
	for history.Next() {
		var user string
		var raw []byte
		if err := history.Scan(&user, &raw); err != nil {
			t.Fatal(err)
		}
		var v domain.RatingChange
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		want, ok := previous[user]
		if !ok {
			want = 1500
		}
		if v.OldRating != want {
			t.Fatalf("broken serial history %+v old%d", v, want)
		}
		previous[user] = v.NewRating
	}
	if err := history.Close(); err != nil {
		t.Fatal(err)
	}
	third, _ := seedRatingContest(t, ctx, store, 2)
	lost := &loseFinalCommitReply{Store: store}
	ratings := application.NewRatings(lost, newUUID, eligibilityReply(knownEligibility))
	if _, err := ratings.Apply(ctx, third); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("lost rating commit reply: %v", err)
	}
	recovered, err := ratings.Apply(ctx, third)
	if err != nil || recovered.ID == "" {
		t.Fatalf("recover rating %+v %v", recovered, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_rating_history WHERE contest_id=$1`, third).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("duplicated recovery %d %v", rows, err)
	}
}

func TestRatingPostgreSQLEligibilityExclusionsAndZeroSolve(t *testing.T) {
	ctx, db, store, id, users := newRatingFixture(t, 8)
	if err := store.Transact(ctx, id, func(base application.Tx) error {
		tx := base.(application.MetadataTx)
		metadata, err := tx.Metadata()
		if err != nil {
			return err
		}
		metadata.CreatorID = users[0]
		if err := tx.SaveMetadata(*metadata); err != nil {
			return err
		}
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		contest.SchedulerIDs = []string{users[1]}
		return tx.SaveContest(*contest)
	}); err != nil {
		t.Fatal(err)
	}
	source := eligibilityReply(func(r domain.RatingEligibilityRequest) domain.RatingEligibility {
		v := knownEligibility(r)
		for i := range v.Participants {
			switch v.Participants[i].UserID {
			case users[2]:
				v.Participants[i].Suspended = true
			case users[3]:
				v.Participants[i].Active = false
			case users[4]:
				v.Participants[i].Disqualified = true
			case users[5]:
				v.Participants[i].Flagged = true
			}
		}
		for _, entry := range v.Participants {
			if entry.Disqualified {
				v.Disqualifications.DisqualifiedUserIDs = append(v.Disqualifications.DisqualifiedUserIDs, entry.UserID)
			}
		}
		return v
	})
	applied, err := application.NewRatings(store, newUUID, source).Apply(ctx, id)
	if err != nil || len(applied.Changes) != 2 || applied.Changes[0].UserID != users[6] || applied.Changes[1].UserID != users[7] {
		t.Fatalf("wrong eligible pool %+v %v", applied, err)
	}
	// user8 has only Wrong Answer and no solves. Its shared eligible rank is2,
	// irrespective of staff role or the higher public ranks of excluded users.
	if applied.Changes[0].Rank != 1 || applied.Changes[1].Rank != 2 || applied.Changes[1].Delta != -98 {
		t.Fatalf("zero-solve eligible participant missing %+v", applied.Changes)
	}
	if applied.CreatorID != users[0] || !reflect.DeepEqual(applied.SchedulerIDs, []string{users[1]}) {
		t.Fatal("missing immutable authoring provenance")
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_user_ratings`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("excluded user rating changed %d %v", count, err)
	}
}

type ratingVisibility func(context.Context, string) (bool, error)

func (f ratingVisibility) Visible(ctx context.Context, id string) (bool, error) { return f(ctx, id) }

func TestRatingPostgreSQLReadContractsAndEligibilityCorrections(t *testing.T) {
	ctx, db, store, id, users := newRatingFixture(t, 2)
	visibility := ratingVisibility(func(context.Context, string) (bool, error) { return true, nil })
	queries := application.NewRatingQueries(store, visibility)
	service := inbound.Services{RatingQueries: queries}
	router := inbound.NewRouter(service, nil, db.PingContext)
	call := func(router *gin.Engine, path string) (int, map[string]any) {
		writer := httptest.NewRecorder()
		request := httptest.NewRequest("GET", path, nil).WithContext(ctx)
		router.ServeHTTP(writer, request)
		var body map[string]any
		if err := json.Unmarshal(writer.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return writer.Code, body
	}
	status, body := call(router, "/api/v1/contests/"+id+"/ratings")
	if status != 200 || body["data"].(map[string]any)["state"] != "pending" {
		t.Fatalf("pending response %d %+v", status, body)
	}
	status, body = call(router, "/api/v1/contest-ratings/users/"+users[0])
	if status != 200 || body["data"].(map[string]any)["rating"] != float64(1500) || body["data"].(map[string]any)["rating_revision"] != "0" {
		t.Fatalf("visible unrated user %d %+v", status, body)
	}
	guarded := inbound.NewRouter(inbound.Services{RatingQueries: application.NewRatingQueries(store, nil)}, nil, db.PingContext)
	if status, _ := call(guarded, "/api/v1/contest-ratings/users/"+users[0]); status != 503 {
		t.Fatalf("missing Auth visibility bypass %d", status)
	}
	hidden := inbound.NewRouter(inbound.Services{RatingQueries: application.NewRatingQueries(store, ratingVisibility(func(context.Context, string) (bool, error) { return false, nil }))}, nil, db.PingContext)
	if status, _ := call(hidden, "/api/v1/contest-ratings/users/"+users[0]+"/history"); status != 404 {
		t.Fatalf("hidden history exposed %d", status)
	}
	ratings := application.NewRatings(store, newUUID, eligibilityReply(knownEligibility))
	app, err := ratings.Apply(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	status, body = call(router, "/api/v1/contests/"+id+"/ratings")
	data := body["data"].(map[string]any)
	if status != 200 || data["state"] != "applied" {
		t.Fatalf("applied response %d %+v", status, body)
	}
	applied := data["application"].(map[string]any)
	if applied["rating_application_id"] != app.ID || applied["algorithm"] != domain.RatingAlgorithm || len(applied["entries"].([]any)) != 2 {
		t.Fatalf("applied DTO %+v", applied)
	}
	if _, exposed := applied["eligibility"]; exposed {
		t.Fatal("raw eligibility exposed")
	}
	status, body = call(router, "/api/v1/contest-ratings/users/"+users[0]+"/history?page_size=1")
	history := body["data"].(map[string]any)
	if status != 200 || history["total"] != float64(1) || len(history["items"].([]any)) != 1 {
		t.Fatalf("history DTO %d %+v", status, body)
	}
	changeDTO := history["items"].([]any)[0].(map[string]any)["change"].(map[string]any)
	if changeDTO["rating_revision"] != "1" || changeDTO["new_rating"] != float64(1596) {
		t.Fatalf("lossy history DTO %+v", changeDTO)
	}
	if status, _ := call(router, "/api/v1/contest-ratings/users/"+users[0]+"/history?page_size=101"); status != 400 {
		t.Fatalf("history pagination %d", status)
	}
	changed := domain.EligibilityChange{ID: uuid.NewString(), UserID: users[0], SourceSnapshotID: uuid.NewString(), ObservedAt: time.Now().UTC(), Evidence: domain.RatingEligibilityEntry{UserID: users[0], Known: true, Active: false, Suspended: true}}
	for range 2 {
		if err := ratings.RecordEligibilityChange(ctx, id, changed); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_result_corrections WHERE contest_id=$1`, id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("correction retry%d %v", count, err)
	}
	var raw []byte
	if err := db.QueryRowContext(ctx, `SELECT body FROM contest_result_corrections WHERE contest_id=$1`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var correction domain.ResultCorrection
	if err := json.Unmarshal(raw, &correction); err != nil {
		t.Fatal(err)
	}
	if correction.RatingApplicationID != app.ID || correction.RatingInputID != app.RatingInputID || correction.EligibilityChange == nil || correction.Status != "pending" {
		t.Fatalf("unreferenced eligibility correction %+v", correction)
	}
	// A contradiction under the same owning source ID remains separate evidence.
	changed.Evidence.Active = true
	if err := ratings.RecordEligibilityChange(ctx, id, changed); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_result_corrections WHERE contest_id=$1`, id).Scan(&count); err != nil || count != 2 {
		t.Fatalf("contradictory eligibility lost%d %v", count, err)
	}
	recovered, err := ratings.Apply(ctx, id)
	if err != nil || !reflect.DeepEqual(app, recovered) {
		t.Fatalf("eligibility change rerated %+v %v", recovered, err)
	}
}

// Controlled owning clock only for equal-timestamp keyset fixtures. Final rows
// are still created once through the actual application/transaction/Outbox path.
type fixedRatingFinalizationStore struct {
	application.Store
	now time.Time
}
type fixedRatingFinalizationTx struct {
	application.ResultsTx
	now time.Time
}

func (t fixedRatingFinalizationTx) Now() (time.Time, error) { return t.now, nil }
func (s fixedRatingFinalizationStore) Transact(ctx context.Context, id string, f func(application.Tx) error) error {
	return s.Store.Transact(ctx, id, func(tx application.Tx) error {
		return f(fixedRatingFinalizationTx{ResultsTx: tx.(application.ResultsTx), now: s.now})
	})
}

func TestRatingPostgreSQLFairCursorSweepAndRecovery(t *testing.T) {
	ctx, db, store, _, _ := newRatingFixture(t, 0)
	// The empty fixture application is completed so the exact pending set below
	// contains25contests, all at one equal timestamp with distinct canonical IDs.
	var fixtureID string
	if err := db.QueryRowContext(ctx, `SELECT contest_id::text FROM contest_result_states WHERE finalized`).Scan(&fixtureID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.NewRatings(store, newUUID, nil).Apply(ctx, fixtureID); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	ids := make([]string, 25)
	for i := range ids {
		ids[i], _ = seedRatingContestAt(t, ctx, store, 2, &at)
	}
	slices.Sort(ids)
	available := map[string]bool{}
	for _, id := range ids[20:] {
		available[id] = true
	}
	source := eligibilityReply(func(r domain.RatingEligibilityRequest) domain.RatingEligibility {
		result := knownEligibility(r)
		result.Complete = available[r.ContestID]
		return result
	})
	ratings := application.NewRatings(store, newUUID, source)
	var cursor application.RatingCursor
	batches := []int{}
	step := func() {
		batch, err := store.DueRatings(ctx, cursor, 20)
		if err != nil {
			t.Fatal(err)
		}
		batches = append(batches, len(batch))
		if len(batch) == 0 {
			cursor = application.RatingCursor{}
			return
		}
		for _, candidate := range batch {
			if !candidate.FinalizedAt.Equal(at) {
				t.Fatalf("timestamp cursor mismatch %+v", candidate)
			}
			_, err := ratings.Apply(ctx, candidate.ContestID)
			if available[candidate.ContestID] && err != nil {
				t.Fatalf("eligible application %v", err)
			}
			if !available[candidate.ContestID] && !errors.Is(err, application.ErrUnavailable) {
				t.Fatalf("unknown eligibility was not pending %v", err)
			}
			cursor = candidate
		}
	}
	step()
	if cursor.ContestID != ids[19] {
		t.Fatalf("equal-time first batch cursor %+v", cursor)
	}
	step()
	var applied int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_rating_applications WHERE contest_id<>$1`, fixtureID).Scan(&applied); err != nil || applied != 5 {
		t.Fatalf("later5starved: applied%d %v", applied, err)
	}
	if cursor.ContestID != ids[24] {
		t.Fatalf("equal-time later batch cursor %+v", cursor)
	}
	step()
	if cursor != (application.RatingCursor{}) {
		t.Fatal("end did not reset")
	}
	for _, id := range ids[:20] {
		available[id] = true
	}
	step()
	step()
	if cursor != (application.RatingCursor{}) || !reflect.DeepEqual(batches, []int{20, 5, 0, 20, 0}) {
		t.Fatalf("cursor recovery %+v batches%v", cursor, batches)
	}
	// Restart/replay with no owning source recovers the same25normal applications.
	recovery := application.NewRatings(store, newUUID, nil)
	for _, id := range ids {
		if _, err := recovery.Apply(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	for table, want := range map[string]int{"contest_rating_applications": 26, "contest_rating_history": 50} {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != want {
			t.Fatalf("duplicate effects %s=%d want%d %v", table, n, want, err)
		}
	}
	var publications int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_publications WHERE full_type='astracode.contest.finished.v1'`).Scan(&publications); err != nil || publications != 26 {
		t.Fatalf("completion count%d %v", publications, err)
	}
	var users int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_user_ratings WHERE revision=25`).Scan(&users); err != nil || users != 2 {
		t.Fatalf("history chain lost updates: users%d %v", users, err)
	}
	for _, invalid := range []application.RatingCursor{{ContestID: ids[0]}, {FinalizedAt: at}, {FinalizedAt: at, ContestID: "invalid"}} {
		if _, err := store.DueRatings(ctx, invalid, 20); !errors.Is(err, application.ErrInvalid) {
			t.Fatalf("malformed keyset accepted %+v %v", invalid, err)
		}
	}
	if _, err := store.DueRatings(ctx, application.RatingCursor{}, 0); !errors.Is(err, application.ErrInvalid) {
		t.Fatalf("invalid limit accepted %v", err)
	}
	empty, err := store.DueRatings(ctx, application.RatingCursor{}, 20)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty/restart query %+v %v", empty, err)
	}
}
