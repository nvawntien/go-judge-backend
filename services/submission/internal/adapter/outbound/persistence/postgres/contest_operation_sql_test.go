package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/contenttrack"
	judge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/schema"
	idadapter "go-judge-system/services/submission/internal/adapter/outbound/id"
	judgeadapter "go-judge-system/services/submission/internal/adapter/outbound/judge"
	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/application/port/outbound"
	contestuc "go-judge-system/services/submission/internal/application/usecase/contest"
	resultuc "go-judge-system/services/submission/internal/application/usecase/result"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type contestSQLAdmission struct {
	mu         sync.Mutex
	admissions map[string]op.Admission
}

func (c *contestSQLAdmission) AdmitSubmission(_ context.Context, b op.Binding) (op.Admission, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if a, ok := c.admissions[b.OperationID]; ok {
		if a.Binding != b {
			return op.Admission{}, op.ErrConflict
		}
		return a, nil
	}
	a := op.Admission{Binding: b, RegistrationID: uuid.NewString(), ScheduleRevision: 11, AdmittedAt: time.Date(2026, 12, 11, 0, 0, 0, 987654321, time.UTC)}
	c.admissions[b.OperationID] = a
	return a, nil
}

type contestSQLMetadata func(context.Context, op.Binding, op.Admission) (dto.ProblemMetadata, error)

func (f contestSQLMetadata) GetContestProblem(ctx context.Context, b op.Binding, a op.Admission) (dto.ProblemMetadata, error) {
	return f(ctx, b, a)
}

type contestSQLPublisher func(context.Context, judge.JobMessage) error

func (f contestSQLPublisher) Publish(ctx context.Context, j judge.JobMessage) error { return f(ctx, j) }

// Run only on the enrolled, data-empty PostgreSQL 15.6 fixture. The parent
// installs owning migrations + candidate SQL OUTSIDE this test before execution.
// The explicit DSN works inside docker exec; no service=” pgx option is used.
func TestContestOperationsPostgres(t *testing.T) {
	text := os.Getenv("ASTRACODE_CONTEST_OPERATION_TEST_PGPORT")
	if text == "" {
		t.Skip("requires enrolled disposable PG15.6 fixture and submission-operations.sql")
	}
	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 {
		t.Fatal("invalid fixture port")
	}
	t.Setenv("PGSERVICE", "")
	dsn := fmt.Sprintf("host=127.0.0.1 port=%d user=detail_fixture password=detail_fixture dbname=submission_detail_test sslmode=disable connect_timeout=5", port)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect disposable fixture failed")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	sqlDB.SetMaxOpenConns(12)
	sqlDB.SetMaxIdleConns(12)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := schema.VerifyFixture(ctx, sqlDB, "submission"); err != nil {
		t.Fatal(err)
	}
	var candidateEmpty bool
	if err := db.WithContext(ctx).Raw(`SELECT NOT EXISTS(SELECT 1 FROM contest_submission_operations) AND NOT EXISTS(SELECT 1 FROM contest_submission_reconciliations)`).Scan(&candidateEmpty).Error; err != nil || !candidateEmpty {
		t.Fatal("install candidate SQL on a data-empty fixture before this test")
	}
	t.Run("shared owning publication bridge", func(t *testing.T) { testSubmissionSharedOutboxSQL(t, db) })
	operations := NewContestOperationRepository(db)
	submissions, attempts, tx := NewSubmissionRepository(db), NewSubmissionAttemptRepository(db), NewTransactionManager(db)
	publisher := judgeadapter.NewOutboxJudgePublisher(NewOutboxRepository(db), config.KafkaConfig{})
	admission := &contestSQLAdmission{admissions: make(map[string]op.Admission)}
	metadata := contestSQLMetadata(func(_ context.Context, b op.Binding, a op.Admission) (dto.ProblemMetadata, error) {
		if err := a.Validate(b); err != nil {
			return dto.ProblemMetadata{}, err
		}
		return dto.ProblemMetadata{ID: b.ProblemID, Title: "Authoritative hidden title", Slug: "authoritative-reservation", Track: contenttrack.DSA}, nil
	})
	makeUC := func(p outbound.JudgePublisher, m outbound.ContestProblemReader) *contestuc.Operations {
		return contestuc.NewOperations(operations, tx, submissions, attempts, p, idadapter.NewUUIDAttemptIDGenerator(), m, admission)
	}
	uc := makeUC(publisher, metadata)
	request := func() (auth.Claims, op.Request) {
		user := uuid.NewString()
		return auth.Claims{UserID: user, Username: "synthetic-fixture", Role: rbac.RoleUser}, op.Request{OperationID: uuid.NewString(), ContestID: uuid.NewString(), UserID: user, ProblemID: 42, Language: entity.LanguageGo, SourceCode: "package main\nfunc main(){}"}
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func(table string, id int64) int64 {
		t.Helper()
		var n int64
		col := "submission_id"
		if table == "submissions" {
			col = "id"
		}
		if table == "outbox_messages" {
			col = "aggregate_id"
		}
		check(db.WithContext(ctx).Table(table).Where(col+" = ?", id).Count(&n).Error)
		return n
	}

	t.Run("publication rollback and stable retry", func(t *testing.T) {
		claims, req := request()
		prepared, err := uc.Prepare(ctx, claims, req)
		check(err)
		failing := makeUC(contestSQLPublisher(func(ctx context.Context, j judge.JobMessage) error {
			if err := publisher.Publish(ctx, j); err != nil {
				return err
			}
			return errors.New("forced publication failure")
		}), metadata)
		if _, err := failing.Execute(ctx, claims, req); err != op.ErrUnavailable {
			t.Fatalf("unsafe failure: %v", err)
		}
		for _, table := range []string{"submissions", "submission_attempts", "outbox_messages"} {
			if count(table, prepared.SubmissionID) != 0 {
				t.Fatalf("partial %s committed", table)
			}
		}
		snapshot, err := uc.Resolve(ctx, prepared.Binding)
		check(err)
		if snapshot.State != op.InFlight {
			t.Fatal("rollback must remain pending")
		}
		got, err := uc.Execute(ctx, claims, req)
		check(err)
		if got.ID != prepared.SubmissionID || got.CurrentAttemptID != prepared.AttemptID {
			t.Fatal("retry changed identity")
		}
		changed := req
		changed.SourceCode += "\n"
		if _, err := uc.Execute(ctx, claims, changed); err != op.ErrConflict {
			t.Fatal("mutated retry accepted")
		}
		for _, table := range []string{"submissions", "submission_attempts", "outbox_messages"} {
			if count(table, got.ID) != 1 {
				t.Fatalf("wrong %s count", table)
			}
		}
		var stored OutboxMessageDAO
		check(db.WithContext(ctx).Where("aggregate_id = ?", got.ID).Take(&stored).Error)
		var job judge.JobMessage
		check(json.Unmarshal(stored.Payload, &job))
		if job.AttemptID != prepared.AttemptID || job.ProblemSlug != "authoritative-reservation" {
			t.Fatal("wrong original job")
		}
	})
	t.Run("concurrent same request commits exactly once", func(t *testing.T) {
		claims, req := request()
		const n = 12
		results := make(chan *entity.Submission, n)
		failures := make(chan error, n)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				s, err := uc.Execute(ctx, claims, req)
				if err != nil {
					failures <- err
				} else {
					results <- s
				}
			}()
		}
		wg.Wait()
		close(results)
		close(failures)
		for err := range failures {
			t.Fatal(err)
		}
		var first *entity.Submission
		for result := range results {
			if first == nil {
				first = result
			}
			if result.ID != first.ID || result.CurrentAttemptID != first.CurrentAttemptID {
				t.Fatal("concurrent identity split")
			}
		}
		if first == nil {
			t.Fatal("no acceptance")
		}
		for _, table := range []string{"submissions", "submission_attempts", "outbox_messages"} {
			if count(table, first.ID) != 1 {
				t.Fatalf("duplicate %s", table)
			}
		}
	})
	t.Run("abort fences delayed metadata commit and missing stays unknown", func(t *testing.T) {
		claims, req := request()
		prepared, err := uc.Prepare(ctx, claims, req)
		check(err)
		entered, release := make(chan struct{}), make(chan struct{})
		blocked := makeUC(publisher, contestSQLMetadata(func(c context.Context, b op.Binding, a op.Admission) (dto.ProblemMetadata, error) {
			close(entered)
			select {
			case <-release:
				return metadata.GetContestProblem(c, b, a)
			case <-c.Done():
				return dto.ProblemMetadata{}, c.Err()
			}
		}))
		done := make(chan error, 1)
		go func() { _, err := blocked.Execute(ctx, claims, req); done <- err }()
		<-entered
		state, err := uc.Abort(ctx, prepared.Binding)
		check(err)
		if state != op.Aborted {
			t.Fatal("no fence")
		}
		close(release)
		if err := <-done; err != op.ErrAborted {
			t.Fatalf("late commit escaped fence: %v", err)
		}
		if count("submissions", prepared.SubmissionID) != 0 {
			t.Fatal("aborted submission exists")
		}
		missing := prepared.Binding
		missing.OperationID = uuid.NewString()
		missing.SubmissionID++
		state, err = uc.Abort(ctx, missing)
		check(err)
		if state != op.Unknown {
			t.Fatal("absence became terminal")
		}
		got, err := uc.Resolve(ctx, missing)
		check(err)
		if got.State != op.Unknown {
			t.Fatal("missing resolve not unknown")
		}
		wrong := prepared.Binding
		wrong.UserID = uuid.NewString()
		if _, err := uc.Abort(ctx, wrong); err != op.ErrConflict {
			t.Fatal("changed abort binding accepted")
		}
	})
	t.Run("commit holds operation lock against abort", func(t *testing.T) {
		claims, req := request()
		prepared, err := uc.Prepare(ctx, claims, req)
		check(err)
		entered, release := make(chan struct{}), make(chan struct{})
		blocked := makeUC(contestSQLPublisher(func(c context.Context, j judge.JobMessage) error {
			if err := publisher.Publish(c, j); err != nil {
				return err
			}
			close(entered)
			select {
			case <-release:
				return nil
			case <-c.Done():
				return c.Err()
			}
		}), metadata)
		done := make(chan error, 1)
		go func() { _, err := blocked.Execute(ctx, claims, req); done <- err }()
		<-entered
		// While the transaction is open, primary reads see only durable PREPARED.
		before, err := uc.Resolve(ctx, prepared.Binding)
		check(err)
		if before.State != op.InFlight {
			t.Fatal("uncommitted acceptance leaked")
		}
		abortDone := make(chan op.State, 1)
		abortErrors := make(chan error, 1)
		go func() { state, err := uc.Abort(ctx, prepared.Binding); abortDone <- state; abortErrors <- err }()
		close(release)
		check(<-done)
		state := <-abortDone
		check(<-abortErrors)
		if state != op.Committed {
			t.Fatal("abort replaced committed operation")
		}
	})
	t.Run("immutable reconciliation and coherent current attempt", func(t *testing.T) {
		claims, req := request()
		prepared, err := uc.Prepare(ctx, claims, req)
		check(err)
		pendingID := uuid.NewString()
		pending, err := uc.ReconcileBatch(ctx, pendingID, []op.Binding{prepared.Binding})
		check(err)
		if pending.Items[0].State != op.InFlight {
			t.Fatal("prepared snapshot not pending")
		}
		submitted, err := uc.Execute(ctx, claims, req)
		check(err)
		apply := resultuc.NewApplyJudgeResultUseCase(submissions, NewSubmissionResultRepository(db), tx, nil, nil, attempts)
		check(apply.Execute(ctx, judge.ResultMessage{SubmissionID: submitted.ID, AttemptID: submitted.CurrentAttemptID, Status: string(entity.StatusAccepted)}))
		evidenceID := uuid.NewString()
		before, err := uc.ReconcileBatch(ctx, evidenceID, []op.Binding{prepared.Binding})
		check(err)
		item := before.Items[0]
		if before.EvidenceID != evidenceID || before.ObservedAt.IsZero() || item.State != op.Committed || item.Admission == nil || item.Admission.AdmittedAt.Nanosecond() != 987654321 || item.AttemptRevision <= 0 || item.Verdict != entity.StatusAccepted || item.CompletedAt == nil {
			t.Fatal("incomplete committed evidence")
		}
		nextID := uuid.NewString()
		check(tx.ExecuteInTx(ctx, func(txCtx context.Context) error {
			s, err := submissions.GetByIDForUpdate(txCtx, submitted.ID)
			if err != nil {
				return err
			}
			s.CurrentAttemptID = nextID
			s.ResetForRejudge()
			if err := submissions.Update(txCtx, s); err != nil {
				return err
			}
			if err := attempts.Create(txCtx, entity.NewSubmissionAttempt(s.ID, nextID, entity.AttemptTriggerAdminRejudge, claims.UserID)); err != nil {
				return err
			}
			during, err := uc.Resolve(ctx, prepared.Binding)
			if err != nil {
				return err
			}
			if during.AttemptID != item.AttemptID || during.Verdict != item.Verdict {
				return errors.New("torn rejudge snapshot")
			}
			return nil
		}))
		replay, err := uc.ReconcileBatch(ctx, evidenceID, []op.Binding{prepared.Binding})
		check(err)
		if !reflect.DeepEqual(replay, before) {
			t.Fatal("same evidence changed after rejudge")
		}
		stillPending, err := uc.ReconcileBatch(ctx, pendingID, []op.Binding{prepared.Binding})
		check(err)
		if !reflect.DeepEqual(stillPending, pending) {
			t.Fatal("original pending evidence changed")
		}
		after, err := uc.ReconcileBatch(ctx, uuid.NewString(), []op.Binding{prepared.Binding})
		check(err)
		if after.Items[0].AttemptID != nextID || after.Items[0].AttemptRevision <= item.AttemptRevision || after.Items[0].Status != entity.StatusPending || after.Items[0].Verdict != "" || after.Items[0].CompletedAt != nil || !after.Items[0].Admission.Equal(*item.Admission) {
			t.Fatal("rejudge revision or original admission lost")
		}
		if _, err := uc.ReconcileBatch(ctx, evidenceID, []op.Binding{prepared.Binding, prepared.Binding}); err != op.ErrConflict {
			t.Fatal("changed evidence list accepted")
		}
		bad := prepared.Binding
		bad.SubmissionID++
		if _, err := uc.Resolve(ctx, bad); err != op.ErrConflict {
			t.Fatal("changed resolve binding accepted")
		}
		if _, err := operations.Lock(ctx, req.OperationID); err != op.ErrUnavailable {
			t.Fatal("lock allowed without owning transaction")
		}
	})
	t.Run("concurrent durable evidence and corrupted associations fail closed", func(t *testing.T) {
		claims, req := request()
		prepared, err := uc.Prepare(ctx, claims, req)
		check(err)
		submitted, err := uc.Execute(ctx, claims, req)
		check(err)
		evidenceID := uuid.NewString()
		const n = 8
		var wg sync.WaitGroup
		snapshots := make(chan op.Reconciliation, n)
		failures := make(chan error, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				snapshot, err := uc.ReconcileBatch(ctx, evidenceID, []op.Binding{prepared.Binding})
				if err != nil {
					failures <- err
				} else {
					snapshots <- snapshot
				}
			}()
		}
		wg.Wait()
		close(snapshots)
		close(failures)
		for err := range failures {
			t.Fatal(err)
		}
		var first *op.Reconciliation
		for snapshot := range snapshots {
			if first == nil {
				copy := snapshot
				first = &copy
			}
			if !reflect.DeepEqual(*first, snapshot) {
				t.Fatal("same request produced different evidence")
			}
		}
		check(db.WithContext(ctx).Model(&SubmissionDAO{}).Where("id = ?", submitted.ID).Update("problem_id", submitted.ProblemID+1).Error)
		if _, err := uc.Resolve(ctx, prepared.Binding); err != op.ErrUnavailable {
			t.Fatal("foreign problem association reported committed")
		}
		if _, err := uc.Execute(ctx, claims, req); err != op.ErrUnavailable {
			t.Fatal("corrupt committed replay returned foreign submission")
		}
		check(db.WithContext(ctx).Model(&SubmissionDAO{}).Where("id = ?", submitted.ID).Update("problem_id", submitted.ProblemID).Error)
		// Fixture-only corruption: incomplete stored evidence must fail closed on replay.
		check(db.WithContext(ctx).Exec(`UPDATE contest_submission_reconciliations SET result=jsonb_set(result,'{items,0,attempt_revision}','0'::jsonb) WHERE request_id=?`, evidenceID).Error)
		if _, err := uc.ReconcileBatch(ctx, evidenceID, []op.Binding{prepared.Binding}); err != op.ErrUnavailable {
			t.Fatal("corrupt durable evidence replay accepted")
		}
	})

	t.Run("contest judged publication transaction", func(t *testing.T) { testContestJudgedPublicationSQL(t, db, uc) })

}
