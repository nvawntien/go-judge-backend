package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/judge"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/schema"
	idadapter "go-judge-system/services/submission/internal/adapter/outbound/id"
	judgeadapter "go-judge-system/services/submission/internal/adapter/outbound/judge"
	"go-judge-system/services/submission/internal/application/dto"
	adminuc "go-judge-system/services/submission/internal/application/usecase/admin"
	contestuc "go-judge-system/services/submission/internal/application/usecase/contest"
	resultuc "go-judge-system/services/submission/internal/application/usecase/result"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type finalizationSQLProblems struct{}

func (finalizationSQLProblems) GetProblem(_ context.Context, id int64, _ dto.ProblemActor) (dto.ProblemMetadata, error) {
	return dto.ProblemMetadata{ID: id, Title: "Synthetic fixture", Slug: "fixture", Track: contenttrack.DSA}, nil
}
func (finalizationSQLProblems) GetTestCaseMetadata(_ context.Context, id int64) (dto.ProblemTestCaseMetadata, error) {
	return dto.ProblemTestCaseMetadata{ProblemID: id, TestCount: 1, Version: 1}, nil
}

// Only existing owning fixture infrastructure is used. Parent installs released
// schema and the two candidates externally. Admission/metadata are controlled
// test authority, never a claim of authenticated remote runtime acceptance.
func TestContestFinalizationPostgres(t *testing.T) {
	text := os.Getenv("ASTRACODE_CONTEST_OPERATION_TEST_PGPORT")
	if text == "" {
		t.Skip("requires marked disposable Submission fixture and finalization candidate")
	}
	port, err := strconv.Atoi(text)
	if err != nil || port < 1024 || port > 65535 {
		t.Fatal("explicit unprivileged fixture port required")
	}
	t.Setenv("PGSERVICE", "")
	db, err := gorm.Open(postgres.Open(fmt.Sprintf("host=127.0.0.1 port=%d user=detail_fixture password=detail_fixture dbname=submission_detail_test sslmode=disable connect_timeout=5", port)), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("owning fixture connection failed")
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(12)
	t.Cleanup(func() { _ = pool.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := schema.VerifyFixture(ctx, pool, "submission"); err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	operations := NewContestOperationRepository(db)
	submissions, attempts, tx := NewSubmissionRepository(db), NewSubmissionAttemptRepository(db), NewTransactionManager(db)
	jobs := judgeadapter.NewOutboxJudgePublisher(NewOutboxRepository(db), config.KafkaConfig{})
	admitter := &contestSQLAdmission{admissions: make(map[string]op.Admission)}
	metadata := contestSQLMetadata(func(_ context.Context, b op.Binding, a op.Admission) (dto.ProblemMetadata, error) {
		if err := a.Validate(b); err != nil {
			return dto.ProblemMetadata{}, err
		}
		return dto.ProblemMetadata{ID: b.ProblemID, Title: "Synthetic", Slug: "fixture", Track: contenttrack.DSA}, nil
	})
	uc := contestuc.NewOperations(operations, tx, submissions, attempts, jobs, idadapter.NewUUIDAttemptIDGenerator(), metadata, admitter)
	apply := resultuc.NewApplyJudgeResultUseCase(submissions, NewSubmissionResultRepository(db), tx, nil, nil, attempts)
	finalizer := contestuc.NewFinalizationSnapshots(NewContestFinalizationRepository(db))
	admin := adminuc.NewRejudgeAdminSubmissionUseCase(submissions, attempts, tx, jobs, idadapter.NewUUIDAttemptIDGenerator(), finalizationSQLProblems{}, nil)
	seed := func(contest string, terminal bool) op.Admission {
		t.Helper()
		actor := uuid.NewString()
		req := op.Request{OperationID: uuid.NewString(), ContestID: contest, UserID: actor, ProblemID: 42, Language: entity.LanguageGo, SourceCode: "SYNTHETIC_PRIVATE_SOURCE"}
		s, err := uc.Execute(ctx, auth.Claims{UserID: actor, Username: "synthetic", Role: rbac.RoleUser}, req)
		check(err)
		if terminal {
			check(apply.Execute(ctx, judge.ResultMessage{SubmissionID: s.ID, AttemptID: s.CurrentAttemptID, Status: "ACCEPTED"}))
		}
		row, err := operations.Get(ctx, req.OperationID)
		check(err)
		return *row.Admission
	}
	get := func(id, contest string, manifest []op.Admission) op.FinalizationSnapshot {
		t.Helper()
		result, err := finalizer.FinalizationSnapshot(ctx, id, contest, manifest)
		check(err)
		return result
	}

	t.Run("pending request binds complete admission and retries to immutable ready", func(t *testing.T) {
		contest, id := uuid.NewString(), uuid.NewString()
		a := seed(contest, false)
		pending := get(id, contest, []op.Admission{a})
		if pending.Complete || pending.SnapshotID != "" || !pending.Cutoff.IsZero() || len(pending.Operations) != 0 {
			t.Fatal("pending authorized finality")
		}
		changed := a
		changed.ScheduleRevision++
		if _, err := finalizer.FinalizationSnapshot(ctx, id, contest, []op.Admission{changed}); err != op.ErrConflict {
			t.Fatal("pending command manifest changed", err)
		}
		s, err := submissions.GetByID(ctx, a.SubmissionID)
		check(err)
		check(apply.Execute(ctx, judge.ResultMessage{SubmissionID: s.ID, AttemptID: s.CurrentAttemptID, Status: "ACCEPTED"}))
		ready := get(id, contest, []op.Admission{a})
		if !ready.Complete || ready.SnapshotID == "" || len(ready.Operations) != 1 {
			t.Fatal("ready result missing")
		}
		if replay := get(id, contest, []op.Admission{a}); !reflect.DeepEqual(replay, ready) {
			t.Fatal("replay identity changed")
		}
		if _, err := finalizer.FinalizationSnapshot(ctx, uuid.NewString(), contest, []op.Admission{a}); err != op.ErrConflict {
			t.Fatal("contest accepted replacement request", err)
		}
	})

	t.Run("all chunks share cutoff through real concurrent admin rejudge", func(t *testing.T) {
		contest, id := uuid.NewString(), uuid.NewString()
		manifest := make([]op.Admission, op.MaxBatch+1)
		for i := range manifest {
			manifest[i] = seed(contest, true)
		}
		sort.Slice(manifest, func(i, j int) bool { return manifest[i].OperationID < manifest[j].OperationID })
		last := manifest[len(manifest)-1]
		old, err := uc.Resolve(ctx, last.Binding)
		check(err)
		fired := false
		const callback = "finalization_fixture:rejudge_between_chunks"
		check(db.Callback().Row().After("gorm:row").Register(callback, func(query *gorm.DB) {
			if !fired && strings.Contains(query.Statement.SQL.String(), "WITH wanted(ordinal,operation_id)") {
				fired = true
				_, err := admin.Execute(ctx, auth.Claims{UserID: uuid.NewString(), Role: rbac.RoleAdmin}, dto.RejudgeAdminSubmissionRequest{SubmissionID: last.SubmissionID})
				query.AddError(err)
			}
		}))
		defer db.Callback().Row().Remove(callback)
		frozen := get(id, contest, manifest)
		if !fired || !frozen.Complete || len(frozen.Operations) != len(manifest) || frozen.Operations[len(manifest)-1].AttemptID != old.AttemptID {
			t.Fatal("cross-chunk observation tore or writer was frozen")
		}
		fresh, err := uc.Resolve(ctx, last.Binding)
		check(err)
		if fresh.Status != entity.StatusPending || fresh.AttemptRevision <= old.AttemptRevision {
			t.Fatal("real rejudge did not commit")
		}
		for i, j := 0, len(manifest)-1; i < j; i, j = i+1, j-1 {
			manifest[i], manifest[j] = manifest[j], manifest[i]
		}
		if replay := get(id, contest, manifest); !reflect.DeepEqual(replay, frozen) {
			t.Fatal("reordered replay rewrote frozen attempts")
		}
		for _, forbidden := range []string{"SYNTHETIC_PRIVATE_SOURCE", "source_code", "username", "problem_name"} {
			if strings.Contains(fmt.Sprintf("%+v", frozen), forbidden) {
				t.Fatal("private payload in snapshot")
			}
		}
	})

	t.Run("unknown stays pending empty and aborted require their own snapshot", func(t *testing.T) {
		contest, id := uuid.NewString(), uuid.NewString()
		a := op.Admission{Binding: op.Binding{OperationID: uuid.NewString(), ContestID: contest, UserID: uuid.NewString(), ProblemID: 42, SubmissionID: 99999999}, RegistrationID: uuid.NewString(), ScheduleRevision: 1, AdmittedAt: time.Now().UTC()}
		if got := get(id, contest, []op.Admission{a}); got.Complete {
			t.Fatal("missing operation inferred aborted")
		}
		emptyContest := uuid.NewString()
		empty := get(uuid.NewString(), emptyContest, nil)
		if !empty.Complete || empty.SnapshotID == "" || len(empty.Operations) != 0 {
			t.Fatal("empty owning snapshot missing")
		}
		abortContest, actor := uuid.NewString(), uuid.NewString()
		req := op.Request{OperationID: uuid.NewString(), ContestID: abortContest, UserID: actor, ProblemID: 42, Language: entity.LanguageGo, SourceCode: "synthetic"}
		prepared, err := uc.Prepare(ctx, auth.Claims{UserID: actor, Role: rbac.RoleUser}, req)
		check(err)
		admitted, err := admitter.AdmitSubmission(ctx, prepared.Binding)
		check(err)
		state, err := uc.Abort(ctx, prepared.Binding)
		check(err)
		if state != op.Aborted {
			t.Fatal("abort did not fence")
		}
		aborted := get(uuid.NewString(), abortContest, []op.Admission{admitted})
		if !aborted.Complete || aborted.Operations[0].FenceID != req.OperationID || aborted.Operations[0].State != op.Aborted {
			t.Fatal("missing retained abort identity")
		}
	})

	t.Run("concurrent retry and immutable database result", func(t *testing.T) {
		contest, id := uuid.NewString(), uuid.NewString()
		a := seed(contest, true)
		var wg sync.WaitGroup
		failures := make(chan error, 8)
		successes := make(chan op.FinalizationSnapshot, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				got, err := finalizer.FinalizationSnapshot(ctx, id, contest, []op.Admission{a})
				if err != nil && err != op.ErrUnavailable {
					failures <- err
				} else if err == nil {
					successes <- got
				}
			}()
		}
		wg.Wait()
		close(failures)
		for err := range failures {
			t.Fatal(err)
		}
		close(successes)
		if len(successes) == 0 {
			t.Fatal("no concurrent caller completed the snapshot")
		}
		first := get(id, contest, []op.Admission{a})
		for got := range successes {
			if !reflect.DeepEqual(got, first) {
				t.Fatal("first-call concurrency diverged from durable replay")
			}
		}
		for _, statement := range []string{`UPDATE contest_submission_finalizations SET manifest_digest=repeat('a',64) WHERE request_id=?`, `UPDATE contest_submission_finalizations SET result='{}'::jsonb WHERE request_id=?`, `DELETE FROM contest_submission_finalizations WHERE request_id=?`} {
			err := db.WithContext(ctx).Exec(statement, id).Error
			var state interface{ SQLState() string }
			if !errors.As(err, &state) || state.SQLState() != "P0001" {
				t.Fatal("immutable evidence guard did not reject mutation", err)
			}
		}
		if again := get(id, contest, []op.Admission{a}); !reflect.DeepEqual(first, again) {
			t.Fatal("failed mutation changed evidence")
		}
	})

	t.Run("failure after snapshot write rolls result back and retains command binding", func(t *testing.T) {
		contest, id := uuid.NewString(), uuid.NewString()
		a := seed(contest, true)
		fired := false
		const callback = "finalization_fixture:rollback_after_result"
		check(db.Callback().Raw().After("gorm:raw").Register(callback, func(query *gorm.DB) {
			if !fired && strings.Contains(query.Statement.SQL.String(), "UPDATE contest_submission_finalizations SET result=") {
				fired = true
				query.AddError(errors.New("synthetic result-write failure"))
			}
		}))
		got, err := finalizer.FinalizationSnapshot(ctx, id, contest, []op.Admission{a})
		check(db.Callback().Raw().Remove(callback))
		if !fired || err != op.ErrUnavailable || !reflect.DeepEqual(got, op.FinalizationSnapshot{}) {
			t.Fatal("failed result was returned as complete", err)
		}
		var pending int64
		check(db.WithContext(ctx).Raw(`SELECT count(*) FROM contest_submission_finalizations WHERE request_id=? AND result IS NULL`, id).Scan(&pending).Error)
		if pending != 1 {
			t.Fatal("result rollback lost its independently bound command")
		}
		changed := a
		changed.RegistrationID = uuid.NewString()
		if _, err := finalizer.FinalizationSnapshot(ctx, id, contest, []op.Admission{changed}); err != op.ErrConflict {
			t.Fatal("rolled-back observation allowed changed command", err)
		}
		if ready := get(id, contest, []op.Admission{a}); !ready.Complete {
			t.Fatal("same-command recovery did not complete")
		}
	})
}
