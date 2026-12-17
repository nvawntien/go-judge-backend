//go:build contest_sql

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	inbound "go-judge-system/services/contest/internal/adapter/inbound/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/google/uuid"
	judged "go-judge-system/services/contest/internal/adapter/inbound/kafka"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

type reservationReply struct{}

func (reservationReply) Reserve(_ context.Context, id string, intent domain.Intent, _ auth.Claims) (domain.ReservationEvidence, error) {
	return domain.ReservationEvidence{ContestID: id, OperationID: intent.OperationID, Revision: intent.Schedule.Revision, StartsAt: intent.Schedule.StartsAt, EndsAt: intent.Schedule.EndsAt, ConfirmedProblemIDs: intent.Schedule.ProblemIDs}, nil
}

type reconciliationReply struct {
	snapshot domain.StandingSubmission
	status   string
	fence    string
}

func (r reconciliationReply) Reconcile(_ context.Context, id string, admissions []domain.Admission) (domain.ReconciliationBatch, error) {
	result := domain.ReconciliationBatch{SnapshotID: uuid.NewString(), Complete: true, FinalizationID: id}
	for _, a := range admissions {
		op := domain.ReconciledOperation{Binding: a.Binding, Status: r.status, FenceID: r.fence}
		if r.status == "COMMITTED" {
			snapshot := r.snapshot
			op.Submission = &snapshot
		}
		result.Operations = append(result.Operations, op)
	}
	return result, nil
}

// Owning snapshot test evidence is intentionally distinct from ordinary batches;
// this adapter is never used by the runtime or claimed as Submission integration.
func (r reconciliationReply) FinalizationSnapshot(ctx context.Context, requestID, id string, ads []domain.Admission) (domain.FinalizationSnapshot, error) {
	return (owningSnapshotReply{SubmissionReconciler: r}).FinalizationSnapshot(ctx, requestID, id, ads)
}

type owningSnapshotReply struct {
	application.SubmissionReconciler
}

func (r owningSnapshotReply) FinalizationSnapshot(ctx context.Context, requestID, id string, ads []domain.Admission) (domain.FinalizationSnapshot, error) {
	batch, err := r.Reconcile(ctx, id, ads)
	cutoff := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	for _, a := range ads {
		if a.AdmittedAt.After(cutoff) {
			cutoff = a.AdmittedAt
		}
	}
	complete := batch.Complete
	for _, op := range batch.Operations {
		if op.Status != "ABORTED" && (op.Status != "COMMITTED" || op.Submission == nil || op.Submission.Verdict == "") {
			complete = false
		}
	}
	return domain.FinalizationSnapshot{RequestID: requestID, ContestID: id, SnapshotID: requestID, Cutoff: cutoff, Complete: complete, Operations: batch.Operations}, err
}

type finalizationFunc func(context.Context, string, string, []domain.Admission) (domain.FinalizationSnapshot, error)

func (f finalizationFunc) FinalizationSnapshot(ctx context.Context, request, id string, a []domain.Admission) (domain.FinalizationSnapshot, error) {
	return f(ctx, request, id, a)
}
func (f finalizationFunc) Reconcile(context.Context, string, []domain.Admission) (domain.ReconciliationBatch, error) {
	return domain.ReconciliationBatch{}, application.ErrUnavailable
}

func TestLifecyclePostgreSQLAdmissionClosureAndSnapshotRecovery(t *testing.T) {
	ctx, db, store, _, admission, end := runningLifecycle(t)
	afterEnd(t, ctx, db, end)
	var requestID string
	fence := uuid.NewString()
	frozenID := uuid.NewString()
	cutoff := time.Now().UTC()
	calls := 0
	reply := finalizationFunc(func(_ context.Context, request, id string, ads []domain.Admission) (domain.FinalizationSnapshot, error) {
		calls++
		var raw []byte
		if err := db.QueryRowContext(ctx, `SELECT body FROM contests WHERE id=$1`, id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var closed domain.Contest
		if err := json.Unmarshal(raw, &closed); err != nil {
			t.Fatal(err)
		}
		if closed.AdmissionClosedAt.IsZero() || closed.FinalizationRequestID != request {
			t.Fatal("snapshot called before committed admission closure")
		}
		if requestID == "" {
			requestID = request
		} else if request != requestID {
			t.Fatal("retry replaced snapshot request identity")
		}
		if len(ads) != 1 || ads[0] != admission {
			t.Fatalf("incomplete/changed manifest %+v", ads)
		}
		if calls == 1 {
			return domain.FinalizationSnapshot{}, application.ErrUnavailable
		}
		return domain.FinalizationSnapshot{RequestID: request, ContestID: id, SnapshotID: frozenID, Cutoff: cutoff, Complete: true, Operations: []domain.ReconciledOperation{{Binding: admission.Binding, Status: "ABORTED", FenceID: fence}}}, nil
	})
	results := application.NewResults(store, newUUID, reply)
	if _, err := results.Finalize(ctx, admission.Binding.ContestID); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("uncertain snapshot finalized: %v", err)
	}
	recovered, err := application.NewAdmissions(store).Admit(ctx, application.SubmissionAdmissionCaller, admission.Binding)
	if err != nil || recovered != admission {
		t.Fatalf("closed admission recovery %+v %v", recovered, err)
	}
	next := admission.Binding
	next.OperationID = uuid.NewString()
	next.SubmissionID++
	if _, err := application.NewAdmissions(store).Admit(ctx, application.SubmissionAdmissionCaller, next); !errors.Is(err, application.ErrConflict) {
		t.Fatalf("new admission after closure: %v", err)
	}
	final, err := results.Finalize(ctx, admission.Binding.ContestID)
	if err != nil || !final.Finalized || final.SnapshotID != frozenID || !final.SnapshotCutoff.Equal(cutoff) {
		t.Fatalf("did not preserve exact owner cutoff %+v %v", final, err)
	}
	again, err := results.Finalize(ctx, admission.Binding.ContestID)
	if err != nil || !reflect.DeepEqual(final, again) || calls != 2 {
		t.Fatalf("immutable final retry %+v calls%d %v", again, calls, err)
	}
}

func TestLifecyclePostgreSQLManagementRegistrationAndAdmission(t *testing.T) {
	ctx, db, _ := newContestSQLFixture(t, true)
	publisher, err := NewPublisher(db, newUUID)
	if err != nil {
		t.Fatal(err)
	}
	store := NewLifecycleStore(db, publisher)
	core := application.NewCore(store, newUUID)
	var now time.Time
	if err := db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	draft := domain.Schedule{StartsAt: now.Add(time.Hour), EndsAt: now.Add(time.Hour + 90*time.Minute), ProblemIDs: []int64{1, 2, 3, 4}}
	management := application.NewManagement(store, core, nil)
	first, err := management.Create(ctx, id, "Round", draft, auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	second, err := management.Create(ctx, id, "Round", draft, auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin})
	if err != nil || !first.CreatedAt.Equal(second.CreatedAt) {
		t.Fatalf("create recovery: %+v %v", second, err)
	}
	if _, err := store.Detail(ctx, id, false); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("public draft exposed: %v", err)
	}
	if _, err := management.Schedule(ctx, id, 0, auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin}); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("missing Problem faked: %v", err)
	}
	management = application.NewManagement(store, core, reservationReply{})
	if _, err := management.Schedule(ctx, id, 0, auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	if _, err := management.Schedule(ctx, id, 0, auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin}); err != nil {
		t.Fatalf("lost schedule reply: %v", err)
	}
	secondScheduler := sqlIDPrefix + "91"
	if _, err := management.Schedule(ctx, id, 0, auth.Claims{UserID: secondScheduler, Role: rbac.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	if err := store.Transact(ctx, id, func(tx application.Tx) error {
		metadata, err := tx.(application.MetadataTx).Metadata()
		if err != nil {
			return err
		}
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if metadata.DisqualificationPolicy == nil || metadata.DisqualificationPolicy.Policy != domain.UnsupportedDisqualificationPolicy || !metadata.DisqualificationPolicy.RecordedAt.Equal(metadata.CreatedAt) {
			t.Fatal("new contest lacks explicit release policy declaration")
		}
		if metadata.CreatorID != sqlIDPrefix+"90" || !contest.SchedulerEvidenceComplete || !reflect.DeepEqual(contest.SchedulerIDs, []string{sqlIDPrefix + "90", secondScheduler}) {
			t.Fatalf("lost author/scheduler provenance %+v %+v", metadata, contest)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	user := uuid.NewString()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := core.Register(ctx, id, user); err != nil {
				t.Errorf("registration: %v", err)
			}
		}()
	}
	wg.Wait()
	var registrations, publications int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_registrations WHERE contest_id=$1`, id).Scan(&registrations); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_publications WHERE message_key=$1`, id).Scan(&publications); err != nil {
		t.Fatal(err)
	}
	if registrations != 1 || publications != 1 {
		t.Fatalf("registration/outbox %d/%d", registrations, publications)
	}
	if _, err := application.NewAdmissions(store).Admit(ctx, application.SubmissionAdmissionCaller, domain.AdmissionBinding{ContestID: id, OperationID: uuid.NewString(), UserID: user, ProblemID: 1, SubmissionID: 1}); !errors.Is(err, application.ErrConflict) {
		t.Fatalf("early admission: %v", err)
	}
	if err := management.Rename(ctx, id, "Updated", 1, auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	nextStart := draft.StartsAt.Add(time.Hour)
	if err := management.Edit(ctx, id, "Updated", 1, &nextStart, auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	before, err := store.Detail(ctx, id, false)
	if err != nil || !before.Schedule.StartsAt.Equal(draft.StartsAt) {
		t.Fatalf("unconfirmed reschedule replaced current %+v %v", before, err)
	}
	if _, err := management.Schedule(ctx, id, 1, auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin}); err != nil {
		t.Fatalf("reschedule %v", err)
	}
	view, err := store.Detail(ctx, id, false)
	if err != nil || view.Metadata.Title != "Updated" || view.State() != "upcoming" {
		t.Fatalf("view %+v %v", view, err)
	}
}

func newUUID() (string, error) { return uuid.NewString(), nil }

func runningLifecycle(t *testing.T) (context.Context, *sql.DB, *Store, *Publisher, domain.Admission, time.Time) {
	t.Helper()
	ctx, db, _ := newContestSQLFixture(t, true)
	publisher, err := NewPublisher(db, newUUID)
	if err != nil {
		t.Fatal(err)
	}
	store := NewLifecycleStore(db, publisher)
	id, user := uuid.NewString(), uuid.NewString()
	var end time.Time
	if err := store.Transact(ctx, id, func(tx application.Tx) error {
		now, err := tx.Now()
		if err != nil {
			return err
		}
		end = now.Add(3 * time.Second)
		if err := tx.SaveContest(domain.Contest{ID: id, CurrentRevision: 1}); err != nil {
			return err
		}
		schedule := domain.Schedule{Revision: 1, StartsAt: end.Add(-90 * time.Minute), EndsAt: end, ProblemIDs: []int64{1, 2, 3, 4}}
		if err := tx.InsertSchedule(schedule); err != nil {
			return err
		}
		return tx.(application.MetadataTx).SaveMetadata(domain.Metadata{Title: "Running fixture", Draft: schedule, CreatedAt: now})
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := application.NewCore(store, newUUID).Register(ctx, id, user); err != nil {
		t.Fatal(err)
	}
	admission, err := application.NewAdmissions(store).Admit(ctx, application.SubmissionAdmissionCaller, domain.AdmissionBinding{ContestID: id, OperationID: uuid.NewString(), UserID: user, ProblemID: 1, SubmissionID: 1})
	if err != nil {
		t.Fatal(err)
	}
	return ctx, db, store, publisher, admission, end
}

func afterEnd(t *testing.T, ctx context.Context, db *sql.DB, end time.Time) {
	t.Helper()
	for {
		var done bool
		if err := db.QueryRowContext(ctx, `SELECT clock_timestamp()>$1`, end).Scan(&done); err != nil {
			t.Fatal(err)
		}
		if done {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("window wait timed out")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func TestLifecyclePostgreSQLProjectionRollbackFinalizationAndCorrection(t *testing.T) {
	ctx, db, store, publisher, admission, end := runningLifecycle(t)
	fact := domain.JudgedFact{ID: uuid.NewString(), Binding: admission.Binding, Submission: domain.StandingSubmission{SubmissionID: 1, ProblemID: 1, UserID: admission.Binding.UserID, AttemptID: uuid.NewString(), AttemptRevision: 1, AdmittedAt: admission.AdmittedAt, Verdict: "wrong_answer"}}
	results := application.NewResults(store, newUUID, nil)
	if err := results.Apply(ctx, fact); err != nil {
		t.Fatal(err)
	}
	if err := results.Apply(ctx, fact); err != nil {
		t.Fatal(err)
	}
	accepted := fact
	accepted.ID = uuid.NewString()
	accepted.Submission.AttemptID = uuid.NewString()
	accepted.Submission.AttemptRevision = 2
	accepted.Submission.Verdict = "accepted"
	if err := results.Apply(ctx, accepted); err != nil {
		t.Fatal(err)
	}
	stale := fact
	stale.ID = uuid.NewString()
	if err := results.Apply(ctx, stale); err != nil {
		t.Fatal(err)
	}
	conflict := accepted
	conflict.Submission.Verdict = "wrong_answer"
	if err := results.Apply(ctx, conflict); !errors.Is(err, application.ErrConflict) {
		t.Fatalf("same fact conflict %v", err)
	}
	live, err := results.Read(ctx, admission.Binding.ContestID)
	if err != nil || live.Finalized || len(live.Rows) != 1 || live.Rows[0].Solved != 1 {
		t.Fatalf("live %+v %v", live, err)
	}
	afterEnd(t, ctx, db, end)
	if _, err := results.Finalize(ctx, admission.Binding.ContestID); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("missing reconciliation finalized: %v", err)
	}
	reply := reconciliationReply{snapshot: accepted.Submission, status: "COMMITTED"}
	broken := NewLifecycleStore(db, publisher)
	broken.publishFinalization = func(ctx context.Context, tx *sql.Tx, p domain.FinalizationPublication) error {
		if err := publisher.Finalization(ctx, tx, p); err != nil {
			return err
		}
		return errors.New("injected after outbox write")
	}
	if _, err := application.NewResults(broken, newUUID, reply).Finalize(ctx, admission.Binding.ContestID); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("publication failure: %v", err)
	}
	var finalized, reconciled, publications int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_result_states WHERE contest_id=$1 AND finalized`, admission.Binding.ContestID).Scan(&finalized); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_admission_reconciliations WHERE contest_id=$1`, admission.Binding.ContestID).Scan(&reconciled); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_publications WHERE message_key=$1 AND full_type='astracode.contest.standings-finalized.v1'`, admission.Binding.ContestID).Scan(&publications); err != nil {
		t.Fatal(err)
	}
	if finalized != 0 || reconciled != 0 || publications != 0 {
		t.Fatalf("atomic rollback %d/%d/%d", finalized, reconciled, publications)
	}
	results = application.NewResults(store, newUUID, reply)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := results.Finalize(ctx, admission.Binding.ContestID); err != nil {
				t.Errorf("finalize retry: %v", err)
			}
		}()
	}
	wg.Wait()
	final, err := results.Finalize(ctx, admission.Binding.ContestID)
	if err != nil || !final.Finalized || final.RatingInputID == "" || final.FactID == "" {
		t.Fatalf("final %+v %v", final, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_publications WHERE message_key=$1 AND full_type='astracode.contest.standings-finalized.v1'`, admission.Binding.ContestID).Scan(&publications); err != nil || publications != 1 {
		t.Fatalf("final event count %d %v", publications, err)
	}
	newer := accepted
	newer.ID = uuid.NewString()
	newer.Submission.AttemptID = uuid.NewString()
	newer.Submission.AttemptRevision = 3
	newer.Submission.Verdict = "wrong_answer"
	if err := results.Apply(ctx, newer); err != nil {
		t.Fatal(err)
	}
	recovered, err := results.Read(ctx, admission.Binding.ContestID)
	if err != nil || recovered.FactID != final.FactID || recovered.Rows[0].Solved != 1 {
		t.Fatalf("frozen results changed %+v %v", recovered, err)
	}
	var corrections int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_result_corrections WHERE contest_id=$1`, admission.Binding.ContestID).Scan(&corrections); err != nil || corrections != 1 {
		t.Fatalf("correction not retained %d %v", corrections, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE contest_result_states SET finalized=false WHERE contest_id=$1`, admission.Binding.ContestID); err == nil {
		t.Fatal("database allowed final result mutation")
	}
}

func TestLifecyclePostgreSQLUnknownPendingAndFencedAborted(t *testing.T) {
	ctx, db, store, _, admission, end := runningLifecycle(t)
	afterEnd(t, ctx, db, end)
	for _, status := range []string{"UNKNOWN", "IN_FLIGHT", "COMMITTED", "ABORTED"} {
		reply := reconciliationReply{status: status, snapshot: domain.StandingSubmission{}}
		if _, err := application.NewResults(store, newUUID, reply).Finalize(ctx, admission.Binding.ContestID); err == nil {
			t.Fatalf("unproven %s finalized", status)
		}
	}
	fenced := reconciliationFunc(func(ctx context.Context, id string, ads []domain.Admission) (domain.ReconciliationBatch, error) {
		batch, err := (reconciliationReply{status: "ABORTED", fence: uuid.NewString()}).Reconcile(ctx, id, ads)
		batch.FinalizationID = ""
		return batch, err
	})
	if _, err := application.NewResults(store, newUUID, fenced).Finalize(ctx, admission.Binding.ContestID); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("ordinary all-aborted batch authorized finality: %v", err)
	}
	final, err := application.NewResults(store, newUUID, owningSnapshotReply{fenced}).Finalize(ctx, admission.Binding.ContestID)
	if err != nil || !final.Finalized || len(final.Rows) != 1 || final.Rows[0].Solved != 0 {
		t.Fatalf("fenced absent operation %+v %v", final, err)
	}
}

func TestLifecyclePostgreSQLHTTPContractAndRoleBoundaries(t *testing.T) {
	ctx, db, _ := newContestSQLFixture(t, true)
	publisher, err := NewPublisher(db, newUUID)
	if err != nil {
		t.Fatal(err)
	}
	store := NewLifecycleStore(db, publisher)
	core := application.NewCore(store, newUUID)
	queries := application.NewQueries(store, store)
	management := application.NewManagement(store, core, nil)
	results := application.NewResults(store, newUUID, nil)
	user := uuid.NewString()
	authenticate := func(c *gin.Context) {
		role := c.GetHeader("X-Test-Role")
		if role == "" {
			response.Error(c, response.CodeUnauthorized, "session required")
			return
		}
		auth.SetClaims(c, auth.Claims{UserID: user, Role: rbac.Role(role)})
		c.Next()
	}
	router := inbound.NewRouter(inbound.Services{Queries: queries, Management: management, Core: core, Results: results, ProtectedReady: true}, authenticate, db.PingContext)
	call := func(method, path, role, body string) (int, map[string]any) {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request = request.WithContext(ctx)
		if role != "" {
			request.Header.Set("X-Test-Role", role)
		}
		writer := httptest.NewRecorder()
		router.ServeHTTP(writer, request)
		var payload map[string]any
		if err := json.Unmarshal(writer.Body.Bytes(), &payload); err != nil {
			t.Fatalf("HTTP JSON: %s", writer.Body.String())
		}
		return writer.Code, payload
	}
	var now time.Time
	if err := db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	body := fmt.Sprintf(`{"contest_id":%q,"title":"API round","starts_at":%q,"problem_ids":["1","2","3","9223372036854775807"]}`, id, now.Add(time.Hour).UTC().Format(time.RFC3339Nano))
	status, payload := call("POST", "/api/v1/admin/contests", "admin", body)
	if status != 201 {
		t.Fatalf("create %d %+v", status, payload)
	}
	if code, _ := call("GET", "/api/v1/admin/contests/"+id+"/corrections", "user", ""); code != 403 {
		t.Fatalf("correction role boundary %d", code)
	}
	if code, reply := call("GET", "/api/v1/admin/contests/"+id+"/corrections", "admin", ""); code != 200 || len(reply["data"].(map[string]any)["items"].([]any)) != 0 {
		t.Fatalf("admin correction list %d %+v", code, reply)
	}
	if code, _ := call("GET", "/api/v1/admin/contests/"+id+"/corrections?page_size=101", "admin", ""); code != 400 {
		t.Fatalf("correction pagination limit %d", code)
	}

	data := payload["data"].(map[string]any)
	ids := data["problem_ids"].([]any)
	if ids[3] != "9223372036854775807" || data["state"] != "draft" {
		t.Fatalf("lossy/admin DTO %+v", data)
	}
	// Typed HTTP extraction must still delegate the fixed window to the owner.
	editedStart := now.Add(2 * time.Hour).UTC()
	editBody := fmt.Sprintf(`{"title":"Edited API round","expected_revision":"0","starts_at":%q}`, editedStart.Format(time.RFC3339Nano))
	if code, edited := call("PATCH", "/api/v1/admin/contests/"+id, "admin", editBody); code != 200 {
		t.Fatalf("edit DTO %d %+v", code, edited)
	} else {
		view := edited["data"].(map[string]any)
		if view["starts_at"] != editedStart.Format(time.RFC3339Nano) || view["ends_at"] != editedStart.Add(90*time.Minute).Format(time.RFC3339Nano) || view["title"] != "Edited API round" {
			t.Fatalf("fixed duration/edit mapping %+v", view)
		}
	}
	if status, _ := call("GET", "/api/v1/contests/"+id, "", ""); status != 404 {
		t.Fatalf("draft exposed %d", status)
	}
	if status, _ := call("POST", "/api/v1/admin/contests/"+id+"/schedule", "admin", `{"expected_revision":"0"}`); status != 503 {
		t.Fatalf("unavailable Problem %d", status)
	}
	if _, err := application.NewManagement(store, core, reservationReply{}).Schedule(ctx, id, 0, auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	status, payload = call("GET", "/api/v1/contests/"+id, "", "")
	if status != 200 || len(payload["data"].(map[string]any)["problem_ids"].([]any)) != 0 {
		t.Fatalf("pre-start IDs leaked %d %+v", status, payload)
	}
	status, payload = call("GET", "/api/v1/contests?page=1&page_size=20", "", "")
	if status != 200 || payload["data"].(map[string]any)["total"] != float64(1) {
		t.Fatalf("list %d %+v", status, payload)
	}
	if status, _ := call("POST", "/api/v1/contests/"+id+"/registrations", "", `{}`); status != 401 {
		t.Fatalf("anonymous registration %d", status)
	}
	if code, before := call("GET", "/api/v1/contests/"+id+"/registration", "user", ""); code != 200 {
		t.Fatalf("unregistered read %d %+v", code, before)
	} else {
		view := before["data"].(map[string]any)
		value, present := view["registration_id"]
		if view["registered"] != false || !present || value != nil {
			t.Fatalf("nullable registration DTO %+v", view)
		}
		wire, err := json.Marshal(view)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("actual local PostgreSQL HTTP response: status=%d data=%s", code, wire)
	}
	status, first := call("POST", "/api/v1/contests/"+id+"/registrations", "user", `{}`)
	if status != 201 {
		t.Fatalf("register %d %+v", status, first)
	}
	status, second := call("POST", "/api/v1/contests/"+id+"/registrations", "user", `{}`)
	if status != 201 || !reflect.DeepEqual(first, second) {
		t.Fatalf("retry %d %+v %+v", status, first, second)
	}
	// Legacy null decodes to the same empty registration request; retain that
	// behavior and the original operation identity during a structural refactor.
	if code, nullable := call("POST", "/api/v1/contests/"+id+"/registrations", "user", `null`); code != 201 || !reflect.DeepEqual(first, nullable) {
		t.Fatalf("null registration parity %d %+v %+v", code, first, nullable)
	}
	if status, _ := call("PATCH", "/api/v1/admin/contests/"+id, "user", `{"title":"Forbidden","expected_revision":"1"}`); status != 403 {
		t.Fatalf("user admin access %d", status)
	}
	if status, _ := call("POST", "/api/v1/contests/"+id+"/registrations", "user", `{"user_id":"spoofed"}`); status != 400 {
		t.Fatalf("actor override %d", status)
	}
	status, payload = call("GET", "/api/v1/contests/"+id+"/standings", "", "")
	if status != 200 || payload["data"].(map[string]any)["rows"] == nil {
		t.Fatalf("standings %d %+v", status, payload)
	}
}

func TestLifecyclePostgreSQLJudgedConsumerReplayAndQuarantine(t *testing.T) {
	ctx, db, store, _, admission, _ := runningLifecycle(t)
	results := application.NewResults(store, newUUID, nil)
	consumer := judged.NewConsumer(store, results)
	at := admission.AdmittedAt.UTC().Format(time.RFC3339Nano)
	event := map[string]any{"specversion": "1.0", "id": uuid.NewString(), "source": "astracode/submission-service", "type": "astracode.submission.judged.v1", "subject": "1", "time": at, "datacontenttype": "application/json", "data": map[string]any{"user_id": admission.Binding.UserID, "submission_id": int64(1), "problem_id": int64(1), "attempt_id": uuid.NewString(), "attempt_revision": "1", "submitted_at": at, "completed_at": at, "contest_id": admission.Binding.ContestID, "admitted_at": at, "verdict": "accepted", "track": "dsa"}}
	deliver := func(offset int64) {
		raw, _ := json.Marshal(event)
		if err := consumer.Handle(ctx, &sarama.ConsumerMessage{Topic: judged.JudgedTopic, Partition: 0, Offset: offset, Key: []byte("1"), Value: raw}); err != nil {
			t.Fatal(err)
		}
	}
	deliver(1)
	deliver(1)
	event["future_extension"] = true
	deliver(2)
	var receipts int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_judged_receipts WHERE contest_id=$1`, admission.Binding.ContestID).Scan(&receipts); err != nil || receipts != 1 {
		t.Fatalf("receipt replay %d %v", receipts, err)
	}
	event["data"].(map[string]any)["completed_at"] = admission.AdmittedAt.Add(time.Second).UTC().Format(time.RFC3339Nano)
	deliver(3)
	deliver(3)
	var rejected int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_rejected_events WHERE category='binding_conflict'`).Scan(&rejected); err != nil || rejected != 1 {
		t.Fatalf("immutable fact quarantine %d %v", rejected, err)
	}
	live, err := results.Read(ctx, admission.Binding.ContestID)
	if err != nil || live.Rows[0].Solved != 1 || live.Revision != 1 {
		t.Fatalf("consumer changed replayed score %+v %v", live, err)
	}
}

type reconciliationFunc func(context.Context, string, []domain.Admission) (domain.ReconciliationBatch, error)

func (f reconciliationFunc) Reconcile(ctx context.Context, id string, a []domain.Admission) (domain.ReconciliationBatch, error) {
	return f(ctx, id, a)
}

func TestLifecyclePostgreSQLPendingRejudgeAndPostCutoffCorrection(t *testing.T) {
	ctx, db, store, _, admission, end := runningLifecycle(t)
	accepted := domain.JudgedFact{ID: uuid.NewString(), Binding: admission.Binding, Submission: domain.StandingSubmission{SubmissionID: 1, ProblemID: 1, UserID: admission.Binding.UserID, AttemptID: uuid.NewString(), AttemptRevision: 1, AdmittedAt: admission.AdmittedAt, Verdict: "accepted"}}
	results := application.NewResults(store, newUUID, nil)
	if err := results.Apply(ctx, accepted); err != nil {
		t.Fatal(err)
	}
	afterEnd(t, ctx, db, end)
	pending := accepted.Submission
	pending.AttemptRevision = 2
	pending.AttemptID = uuid.NewString()
	pending.Verdict = ""
	if _, err := application.NewResults(store, newUUID, reconciliationReply{status: "COMMITTED", snapshot: pending}).Finalize(ctx, admission.Binding.ContestID); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("pending finalized %v", err)
	}
	live, err := results.Read(ctx, admission.Binding.ContestID)
	if err != nil || live.Finalized || live.Rows[0].Solved != 0 || live.Rows[0].Problems[0].Pending != 1 {
		t.Fatalf("pending kept old solve %+v %v", live, err)
	}
	terminal := accepted
	terminal.ID = uuid.NewString()
	terminal.Submission = pending
	terminal.Submission.Verdict = "wrong_answer"
	if err := results.Apply(ctx, terminal); err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	reply := reconciliationFunc(func(ctx context.Context, id string, ads []domain.Admission) (domain.ReconciliationBatch, error) {
		close(started)
		select {
		case <-ctx.Done():
			return domain.ReconciliationBatch{}, ctx.Err()
		case <-release:
		}
		return (reconciliationReply{status: "COMMITTED", snapshot: terminal.Submission}).Reconcile(ctx, id, ads)
	})
	done := make(chan error, 1)
	go func() {
		_, err := application.NewResults(store, newUUID, owningSnapshotReply{reply}).Finalize(ctx, admission.Binding.ContestID)
		done <- err
	}()
	<-started
	newer := terminal
	newer.ID = uuid.NewString()
	newer.Submission.AttemptRevision = 5
	newer.Submission.AttemptID = uuid.NewString()
	newer.Submission.Verdict = "accepted"
	if err := results.Apply(ctx, newer); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("coherent snapshot should finalize despite newer local fact: %v", err)
	}
	final, err := results.Read(ctx, admission.Binding.ContestID)
	if err != nil || !final.Finalized || final.Rows[0].Solved != 0 {
		t.Fatalf("did not freeze owner cutoff %+v %v", final, err)
	}
	var correction domain.ResultCorrection
	var body []byte
	if err := db.QueryRowContext(ctx, `SELECT body FROM contest_result_corrections WHERE contest_id=$1`, admission.Binding.ContestID).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &correction); err != nil {
		t.Fatal(err)
	}
	if correction.Status != "pending" || correction.StandingsRevision != final.Revision || correction.SnapshotID != final.SnapshotID || correction.RatingInputID != final.RatingInputID || correction.Fact == nil || correction.Fact.ID != newer.ID {
		t.Fatalf("unreferenced correction %+v", correction)
	}
	// A same-revision contradiction and an out-of-order post-cutoff revision
	// must both remain explicit after the live projection has moved further ahead.
	contradiction := terminal
	contradiction.ID = uuid.NewString()
	contradiction.Submission.Verdict = "accepted"
	if err := results.Apply(ctx, contradiction); err != nil {
		t.Fatal(err)
	}
	if err := results.Apply(ctx, contradiction); err != nil {
		t.Fatal(err)
	}
	delayed := newer
	delayed.ID = uuid.NewString()
	delayed.Submission.AttemptRevision = 3
	delayed.Submission.AttemptID = uuid.NewString()
	if err := results.Apply(ctx, delayed); err != nil {
		t.Fatal(err)
	}
	// Reusing an existing event ID with changed known content must retain the
	// contradiction independently of the immutable original receipt.
	conflict := newer
	conflict.Submission.Verdict = "wrong_answer"
	if err := results.Apply(ctx, conflict); err != nil {
		t.Fatal(err)
	}
	if err := results.Apply(ctx, conflict); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_result_corrections WHERE contest_id=$1`, admission.Binding.ContestID).Scan(&count); err != nil || count != 4 {
		t.Fatalf("correction retry count %d %v", count, err)
	}
	admin := auth.Claims{UserID: sqlIDPrefix + "90", Role: rbac.RoleAdmin}
	if _, _, err := results.Corrections(ctx, admission.Binding.ContestID, auth.Claims{UserID: admin.UserID, Role: rbac.RoleUser}, 1, 20); !errors.Is(err, application.ErrForbidden) {
		t.Fatalf("member read corrections: %v", err)
	}
	rows, total, err := results.Corrections(ctx, admission.Binding.ContestID, admin, 1, 2)
	if err != nil || total != 4 || len(rows) != 2 {
		t.Fatalf("admin pending page: %d %+v %v", total, rows, err)
	}
	for _, row := range rows {
		if row.StandingsRevision != final.Revision || row.SnapshotID != final.SnapshotID || row.RatingInputID != final.RatingInputID || row.Status != "pending" {
			t.Fatalf("missing reference %+v", row)
		}
	}

}

type loseFinalCommitReply struct {
	application.Store
	calls int
}

func (s *loseFinalCommitReply) Transact(ctx context.Context, id string, fn func(application.Tx) error) error {
	s.calls++
	if err := s.Store.Transact(ctx, id, fn); err != nil {
		return err
	}
	if s.calls == 2 {
		return application.ErrUnavailable
	}
	return nil
}

func TestLifecyclePostgreSQLEmptyFinalizationLostCommitRecovery(t *testing.T) {
	ctx, db, _ := newContestSQLFixture(t, true)
	publisher, err := NewPublisher(db, newUUID)
	if err != nil {
		t.Fatal(err)
	}
	store := NewLifecycleStore(db, publisher)
	id := uuid.NewString()
	if err := store.Transact(ctx, id, func(tx application.Tx) error {
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if err := tx.SaveContest(domain.Contest{ID: id, CurrentRevision: 1}); err != nil {
			return err
		}
		return tx.InsertSchedule(domain.Schedule{Revision: 1, StartsAt: now.Add(-2 * time.Hour), EndsAt: now.Add(-30 * time.Minute), ProblemIDs: []int64{1, 2, 3, 4}})
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := application.NewResults(store, newUUID, nil).Finalize(ctx, id); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("empty set bypassed owning snapshot: %v", err)
	}
	results := application.NewResults(&loseFinalCommitReply{Store: store}, newUUID, reconciliationReply{status: "ABORTED"})
	if _, err := results.Finalize(ctx, id); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("lost commit response %v", err)
	}
	recovered, err := results.Finalize(ctx, id)
	if err != nil || !recovered.Finalized || len(recovered.Rows) != 0 {
		t.Fatalf("empty final recovery %+v %v", recovered, err)
	}
	again, err := results.Finalize(ctx, id)
	if err != nil || again.FactID != recovered.FactID || again.RatingInputID != recovered.RatingInputID {
		t.Fatalf("replaced final identity %+v %v", again, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_publications WHERE message_key=$1`, id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate final publication %d %v", count, err)
	}
}

func TestLifecyclePostgreSQLBoundedReconciliationBatches(t *testing.T) {
	ctx, db, store, _, admission, end := runningLifecycle(t)
	if err := store.Transact(ctx, admission.Binding.ContestID, func(base application.Tx) error {
		tx := base.(application.AdmissionTx)
		for id := int64(2); id <= 101; id++ {
			next := admission
			next.Binding.OperationID = uuid.NewString()
			next.Binding.SubmissionID = id
			if err := tx.InsertAdmission(next); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	afterEnd(t, ctx, db, end)
	sizes := []int{}
	reply := reconciliationFunc(func(_ context.Context, _ string, ads []domain.Admission) (domain.ReconciliationBatch, error) {
		sizes = append(sizes, len(ads))
		if len(ads) > 100 {
			t.Fatal("unbounded owning RPC batch")
		}
		batch := domain.ReconciliationBatch{SnapshotID: uuid.NewString(), Complete: true, FinalizationID: admission.Binding.ContestID}
		for _, a := range ads {
			snapshot := domain.StandingSubmission{SubmissionID: a.Binding.SubmissionID, ProblemID: a.Binding.ProblemID, UserID: a.Binding.UserID, AttemptID: uuid.NewString(), AttemptRevision: 1, AdmittedAt: a.AdmittedAt, Verdict: "accepted"}
			batch.Operations = append(batch.Operations, domain.ReconciledOperation{Binding: a.Binding, Status: "COMMITTED", Submission: &snapshot})
		}
		return batch, nil
	})
	if _, err := application.NewResults(store, newUUID, reply).Finalize(ctx, admission.Binding.ContestID); !errors.Is(err, application.ErrUnavailable) || !reflect.DeepEqual(sizes, []int{100, 1}) {
		t.Fatalf("ordinary batches authorized freeze: %v sizes%v", err, sizes)
	}
	// One owning snapshot covers the entire manifest, including >100 operations;
	// any transport chunking must retrieve this same durable identity/content.
	complete := reconciliationFunc(func(_ context.Context, _ string, ads []domain.Admission) (domain.ReconciliationBatch, error) {
		batch := domain.ReconciliationBatch{Complete: true}
		for _, a := range ads {
			snapshot := domain.StandingSubmission{SubmissionID: a.Binding.SubmissionID, ProblemID: a.Binding.ProblemID, UserID: a.Binding.UserID, AttemptID: uuid.NewString(), AttemptRevision: 1, AdmittedAt: a.AdmittedAt, Verdict: "accepted"}
			batch.Operations = append(batch.Operations, domain.ReconciledOperation{Binding: a.Binding, Status: "COMMITTED", Submission: &snapshot})
		}
		return batch, nil
	})
	final, err := application.NewResults(store, newUUID, owningSnapshotReply{complete}).Finalize(ctx, admission.Binding.ContestID)
	if err != nil || !final.Finalized || len(final.SourceSnapshotIDs) != 1 {
		t.Fatalf("single complete snapshot %+v %v", final, err)
	}

	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM contest_admission_reconciliations WHERE contest_id=$1`, admission.Binding.ContestID).Scan(&count); err != nil || count != 101 {
		t.Fatalf("durable reconciliation count %d %v", count, err)
	}
}

func TestLifecyclePostgreSQLOrdinarySnapshotsDoNotAuthorizeFinalization(t *testing.T) {
	ctx, db, store, _, admission, end := runningLifecycle(t)
	afterEnd(t, ctx, db, end)
	snapshot := domain.StandingSubmission{SubmissionID: 1, ProblemID: 1, UserID: admission.Binding.UserID, AttemptID: uuid.NewString(), AttemptRevision: 1, AdmittedAt: admission.AdmittedAt, Verdict: "accepted"}
	ordinary := reconciliationFunc(func(ctx context.Context, id string, ads []domain.Admission) (domain.ReconciliationBatch, error) {
		batch, err := (reconciliationReply{status: "COMMITTED", snapshot: snapshot}).Reconcile(ctx, id, ads)
		batch.FinalizationID = ""
		return batch, err
	})
	results := application.NewResults(store, newUUID, ordinary)
	if _, err := results.Finalize(ctx, admission.Binding.ContestID); !errors.Is(err, application.ErrUnavailable) {
		t.Fatalf("ordinary snapshot froze results: %v", err)
	}
	live, err := results.Read(ctx, admission.Binding.ContestID)
	if err != nil || live.Finalized || live.Rows[0].Solved != 1 {
		t.Fatalf("ordinary snapshot failed live refresh: %+v %v", live, err)
	}
	final, err := application.NewResults(store, newUUID, reconciliationReply{status: "COMMITTED", snapshot: snapshot}).Finalize(ctx, admission.Binding.ContestID)
	if err != nil || !final.Finalized || final.FinalizationID == "" {
		t.Fatalf("authoritative boundary %+v %v", final, err)
	}
}
