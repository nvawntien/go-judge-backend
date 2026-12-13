package postgres

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	judge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/schema"
	idadapter "go-judge-system/services/submission/internal/adapter/outbound/id"
	judgeadapter "go-judge-system/services/submission/internal/adapter/outbound/judge"
	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/application/port/outbound"
	adminuc "go-judge-system/services/submission/internal/application/usecase/admin"
	contestuc "go-judge-system/services/submission/internal/application/usecase/contest"
	"go-judge-system/services/submission/internal/application/usecase/submissionwrite"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func priorityFixture() (judgePriorityRow, judge.JobMessage) {
	job := judge.JobMessage{SubmissionID: 101, ProblemID: 42, UserID: uuid.NewString(), AttemptID: uuid.NewString(), Language: "GO", SourceCode: "package main"}
	d := contestOperationDAO{OperationID: uuid.NewString(), ContestID: uuid.NewString(), UserID: job.UserID, ProblemID: job.ProblemID, SubmissionID: job.SubmissionID, RequestHash: strings.Repeat("a", 64), AttemptID: job.AttemptID, ProblemTitle: "Title", ProblemSlug: "slug", Username: "synthetic", PreparedAt: time.Now().UTC(), State: op.Committed}
	admission := op.Admission{Binding: op.Binding{OperationID: d.OperationID, ContestID: d.ContestID, UserID: d.UserID, ProblemID: d.ProblemID, SubmissionID: d.SubmissionID}, RegistrationID: uuid.NewString(), ScheduleRevision: 1, AdmittedAt: time.Date(2020, 1, 1, 0, 0, 0, 123, time.UTC)}
	d.Admission, _ = json.Marshal(admission)
	d.RequestHash, _ = (op.Request{OperationID: d.OperationID, ContestID: d.ContestID, UserID: d.UserID, ProblemID: d.ProblemID, Language: entity.Language(job.Language), SourceCode: job.SourceCode}).Hash()
	revision := int64(11)
	trigger := "SUBMISSION"
	return judgePriorityRow{HasOperation: true, Operation: d, StoredSubmissionID: job.SubmissionID, StoredProblemID: job.ProblemID, StoredUserID: job.UserID, StoredLanguage: job.Language, StoredSource: job.SourceCode, CurrentAttemptID: job.AttemptID, CurrentRevision: &revision, CurrentTrigger: trigger, OriginalRevision: &revision, OriginalTrigger: &trigger}, job
}

func TestJudgePriorityFullAdmissionAndAttemptBinding(t *testing.T) {
	row, job := priorityFixture()
	if contest, err := classifyJudgePriority(row, job); err != nil || !contest {
		t.Fatal("original admitted job (also after end) must be Contest", err)
	}
	for _, tc := range []struct {
		name   string
		change func(*judgePriorityRow, *judge.JobMessage)
	}{
		{"foreign user", func(r *judgePriorityRow, j *judge.JobMessage) { j.UserID = uuid.NewString() }},
		{"foreign problem", func(r *judgePriorityRow, j *judge.JobMessage) { j.ProblemID++ }},
		{"foreign submission", func(r *judgePriorityRow, j *judge.JobMessage) { j.SubmissionID++ }},
		{"foreign operation", func(r *judgePriorityRow, j *judge.JobMessage) { r.Operation.SubmissionID++ }},
		{"uncommitted", func(r *judgePriorityRow, j *judge.JobMessage) { r.Operation.State = op.Prepared }},
		{"missing admission", func(r *judgePriorityRow, j *judge.JobMessage) { r.Operation.Admission = nil }},
		{"missing presence decoding", func(r *judgePriorityRow, j *judge.JobMessage) { r.HasOperation = false }},
		{"partial operation decoding", func(r *judgePriorityRow, j *judge.JobMessage) { r.Operation = contestOperationDAO{} }},
		{"incomplete admission", func(r *judgePriorityRow, j *judge.JobMessage) { r.Operation.Admission = []byte(`{}`) }},
		{"missing original", func(r *judgePriorityRow, j *judge.JobMessage) { r.OriginalRevision = nil }},
		{"missing current", func(r *judgePriorityRow, j *judge.JobMessage) { r.CurrentRevision = nil }},
		{"wrong current", func(r *judgePriorityRow, j *judge.JobMessage) { r.CurrentAttemptID = uuid.NewString() }},
		{"wrong source", func(r *judgePriorityRow, j *judge.JobMessage) { j.SourceCode += "forged" }},
		{"wrong language", func(r *judgePriorityRow, j *judge.JobMessage) { j.Language = "PYTHON" }},
		{"wrong trigger", func(r *judgePriorityRow, j *judge.JobMessage) { r.CurrentTrigger = "ADMIN_REJUDGE" }},
		{"foreign admission", func(r *judgePriorityRow, j *judge.JobMessage) {
			var a op.Admission
			_ = json.Unmarshal(r.Operation.Admission, &a)
			a.UserID = uuid.NewString()
			r.Operation.Admission, _ = json.Marshal(a)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, j := priorityFixture()
			tc.change(&r, &j)
			if contest, err := classifyJudgePriority(r, j); contest || !errors.Is(err, op.ErrUnavailable) {
				t.Fatal("bad evidence silently routed", contest, err)
			}
		})
	}
}

func TestJudgePriorityPracticeAndExplicitAdminRejudgePolicy(t *testing.T) {
	row, job := priorityFixture()
	row.Operation = contestOperationDAO{}
	row.HasOperation = false
	if contest, err := classifyJudgePriority(row, job); err != nil || contest {
		t.Fatal("practice must remain Normal", err)
	}
	row, job = priorityFixture()
	next := int64(12)
	job.AttemptID = uuid.NewString()
	row.CurrentAttemptID = job.AttemptID
	row.CurrentRevision = &next
	row.CurrentTrigger = "ADMIN_REJUDGE"
	if contest, err := classifyJudgePriority(row, job); err != nil || contest {
		t.Fatal("current administrative rejudge must be Normal", err)
	}
	row.CurrentTrigger = "SUBMISSION"
	if _, err := classifyJudgePriority(row, job); err != op.ErrUnavailable {
		t.Fatal("unrecognized replacement silently fell back")
	}
}

func TestJudgePriorityRequiresSameOwningTransactionAndPreservesCancellation(t *testing.T) {
	_, job := priorityFixture()
	classifier := NewJudgeJobClassifier(nil)
	if _, err := classifier.IsContestJob(context.Background(), job); err != op.ErrUnavailable {
		t.Fatal("read outside owning transaction")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := classifier.IsContestJob(ctx, job); err != context.Canceled {
		t.Fatal("cancellation lost")
	}
	calls := 0
	txDB := newRepositoryReadGormDB(t, func(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
		calls++
		for _, part := range []string{"o.submission_id=s.id OR o.attempt_id=", "oa.submission_id=s.id", "a.attempt_id=s.current_attempt_id"} {
			if !strings.Contains(query, part) {
				t.Fatalf("missing association %s", part)
			}
		}
		return nil, errors.New("private database details")
	})
	// nil primary proves the classifier selects the transaction pool.
	ctx = context.WithValue(context.Background(), txKey{}, txDB)
	if _, err := classifier.IsContestJob(ctx, job); err != op.ErrUnavailable || calls != 1 {
		t.Fatal("transaction pool or safe error lost", err, calls)
	}
}

// TestJudgePriorityPostgres is an opt-in hook for the parent's enrolled PG15.6
// fixture. Install released Submission migrations plus submission-operations.sql
// and priority-outbox.sql externally; this test performs NO DDL or Docker calls.
// Run this test alone on a fresh fixture (other fixture suites write data).
func TestJudgePriorityPostgres(t *testing.T) {
	text := os.Getenv("ASTRACODE_PRIORITY_TEST_PGPORT")
	if text == "" {
		t.Skip("requires enrolled data-empty PostgreSQL fixture and candidate SQL")
	}
	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 {
		t.Fatal("invalid fixture port")
	}
	t.Setenv("PGSERVICE", "")
	db, err := gorm.Open(pgdriver.Open(fmt.Sprintf("host=127.0.0.1 port=%d user=detail_fixture password=detail_fixture dbname=submission_detail_test sslmode=disable connect_timeout=5", port)), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect disposable fixture failed")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := schema.VerifyFixture(ctx, sqlDB, "submission"); err != nil {
		t.Fatal(err)
	}
	var empty bool
	if err := db.WithContext(ctx).Raw("SELECT NOT EXISTS(SELECT 1 FROM contest_submission_operations)").Scan(&empty).Error; err != nil || !empty {
		t.Fatal("candidate must be installed and empty")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	operations := NewContestOperationRepository(db)
	submissions, attempts, tx := NewSubmissionRepository(db), NewSubmissionAttemptRepository(db), NewTransactionManager(db)
	classifier := NewJudgeJobClassifier(db)
	publisher, err := judgeadapter.NewPriorityOutboxJudgePublisher(NewPriorityOutboxRepository(db, testContestTopic), classifier, "", testContestTopic)
	check(err)
	admission := &contestSQLAdmission{admissions: make(map[string]op.Admission)}
	metadata := contestSQLMetadata(func(_ context.Context, b op.Binding, a op.Admission) (dto.ProblemMetadata, error) {
		return dto.ProblemMetadata{ID: b.ProblemID, Title: "Fixture", Slug: "fixture", Track: contenttrack.DSA}, a.Validate(b)
	})
	makeUC := func(p outbound.JudgePublisher) *contestuc.Operations {
		return contestuc.NewOperations(operations, tx, submissions, attempts, p, idadapter.NewUUIDAttemptIDGenerator(), metadata, admission)
	}
	uc := makeUC(publisher)
	claims := auth.Claims{UserID: uuid.NewString(), Username: "synthetic", Role: rbac.RoleUser}
	req := op.Request{OperationID: uuid.NewString(), ContestID: uuid.NewString(), UserID: claims.UserID, ProblemID: 42, Language: entity.LanguageGo, SourceCode: "package main"}
	prepared, err := uc.Prepare(ctx, claims, req)
	check(err)
	t.Run("same transaction classification and publication rollback", func(t *testing.T) {
		failing := makeUC(contestSQLPublisher(func(c context.Context, j judge.JobMessage) error {
			if err := publisher.Publish(c, j); err != nil {
				return err
			}
			return errors.New("forced failure after real publication")
		}))
		if _, err := failing.Execute(ctx, claims, req); err != op.ErrUnavailable {
			t.Fatal("publication must roll back")
		}
		stored, err := operations.Get(ctx, req.OperationID)
		check(err)
		if stored.State != op.Prepared || stored.Admission != nil {
			t.Fatal("committed association escaped rollback")
		}
		for _, table := range []string{"submissions", "submission_attempts", "outbox_messages"} {
			col := "submission_id"
			if table == "submissions" {
				col = "id"
			}
			if table == "outbox_messages" {
				col = "aggregate_id"
			}
			var n int64
			check(db.WithContext(ctx).Table(table).Where(col+"=?", prepared.SubmissionID).Count(&n).Error)
			if n != 0 {
				t.Fatal("partial write escaped rollback", table)
			}
		}
	})
	submitted, err := uc.Execute(ctx, claims, req)
	check(err)
	job := judge.JobMessage{SubmissionID: submitted.ID, ProblemID: submitted.ProblemID, UserID: submitted.UserID, AttemptID: submitted.CurrentAttemptID, Language: string(submitted.Language), SourceCode: submitted.SourceCode}
	t.Run("committed original replay after end retains single destination", func(t *testing.T) {
		again, err := uc.Execute(ctx, claims, req)
		check(err)
		if again.ID != prepared.SubmissionID || again.CurrentAttemptID != prepared.AttemptID {
			t.Fatal("retry changed identity")
		}
		var rows []OutboxMessageDAO
		check(db.WithContext(ctx).Where("aggregate_id=?", submitted.ID).Find(&rows).Error)
		if len(rows) != 1 || rows[0].Topic != testContestTopic {
			t.Fatal("not exactly one Contest publication")
		}
		check(tx.ExecuteInTx(ctx, func(c context.Context) error {
			contest, err := classifier.IsContestJob(c, job)
			if err != nil {
				return err
			}
			if !contest {
				return errors.New("original admission lost priority")
			}
			return nil
		}))
	})
	t.Run("foreign and incomplete associations fail closed", func(t *testing.T) {
		sentinel := errors.New("rollback fixture corruption")
		for _, mode := range []string{"user", "problem", "original_attempt", "admission"} {
			err := tx.ExecuteInTx(ctx, func(c context.Context) error {
				db := getDB(c, db)
				switch mode {
				case "user":
					check(db.Model(&SubmissionDAO{}).Where("id=?", submitted.ID).Update("user_id", uuid.NewString()).Error)
				case "problem":
					check(db.Model(&SubmissionDAO{}).Where("id=?", submitted.ID).Update("problem_id", 43).Error)
				case "original_attempt":
					check(db.Exec("DELETE FROM submission_attempts WHERE submission_id=?", submitted.ID).Error)
				case "admission":
					check(db.Exec("UPDATE contest_submission_operations SET admission=jsonb_set(admission,'{admitted_at}',to_jsonb('bad'::text)) WHERE operation_id=?", req.OperationID).Error)
				}
				if contest, err := classifier.IsContestJob(c, job); contest || err != op.ErrUnavailable {
					return errors.New("invalid association fell back or gained Contest")
				}
				return sentinel
			})
			// The schema may itself reject malformed admission before classification.
			if !errors.Is(err, sentinel) {
				t.Fatal("corruption rollback or classification failed", mode, err)
			}
		}
	})
	assertRequestHash := func(t *testing.T, candidate judge.JobMessage) {
		t.Helper()
		for _, mode := range []string{"source", "language", "request_hash"} {
			t.Run(mode, func(t *testing.T) {
				sentinel := errors.New("rollback request hash corruption")
				err := tx.ExecuteInTx(ctx, func(c context.Context) error {
					corrupted := candidate
					conn := getDB(c, db)
					switch mode {
					case "source":
						corrupted.SourceCode += "\n"
						if err := conn.Model(&SubmissionDAO{}).Where("id=?", candidate.SubmissionID).Update("source_code", corrupted.SourceCode).Error; err != nil {
							return err
						}
					case "language":
						corrupted.Language = string(entity.LanguagePython)
						if err := conn.Model(&SubmissionDAO{}).Where("id=?", candidate.SubmissionID).Update("language", corrupted.Language).Error; err != nil {
							return err
						}
					case "request_hash":
						if err := conn.Exec("UPDATE contest_submission_operations SET request_hash=? WHERE operation_id=?", strings.Repeat("0", 64), req.OperationID).Error; err != nil {
							return err
						}
					}
					if contest, err := classifier.IsContestJob(c, corrupted); contest || err != op.ErrUnavailable {
						return errors.New("durable payload bypassed accepted request hash")
					}
					if err := publisher.Publish(c, corrupted); err != op.ErrUnavailable {
						return errors.New("hash mismatch publication did not fail closed")
					}
					return sentinel
				})
				if !errors.Is(err, sentinel) {
					t.Fatal("request hash check or rollback failed", err)
				}
			})
		}
	}
	t.Run("original durable request hash correlation", func(t *testing.T) { assertRequestHash(t, job) })
	t.Run("current administrative rejudge Normal original topic retained", func(t *testing.T) {
		check(db.WithContext(ctx).Model(&SubmissionDAO{}).Where("id=?", submitted.ID).Update("status", string(entity.StatusAccepted)).Error)
		admin := adminuc.NewRejudgeAdminSubmissionUseCase(submissions, attempts, tx, publisher, idadapter.NewUUIDAttemptIDGenerator(), finalizationSQLProblems{}, nil)
		result, err := admin.Execute(ctx, auth.Claims{UserID: uuid.NewString(), Role: rbac.RoleAdmin}, dto.RejudgeAdminSubmissionRequest{SubmissionID: submitted.ID})
		check(err)
		var rows []OutboxMessageDAO
		check(db.WithContext(ctx).Where("aggregate_id=?", submitted.ID).Order("id").Find(&rows).Error)
		if len(rows) != 2 || rows[0].Topic != testContestTopic || rows[1].Topic != "judge.submission.jobs" {
			t.Fatal("rejudge changed original topic or gained priority")
		}
		var payload judge.JobMessage
		check(json.Unmarshal(rows[1].Payload, &payload))
		if payload.AttemptID != result.AttemptID || payload.AttemptID == prepared.AttemptID {
			t.Fatal("rejudge identity lost")
		}
		t.Run("admin durable request hash correlation", func(t *testing.T) { assertRequestHash(t, payload) })
	})
	t.Run("practice without operation stays Normal", func(t *testing.T) {
		practice := entity.NewSubmission(42, "Fixture", uuid.NewString(), "synthetic", entity.LanguageGo, "package main", uuid.NewString())
		check(tx.ExecuteInTx(ctx, func(c context.Context) error {
			return submissionwrite.Persist(c, submissions, attempts, publisher, practice, "fixture")
		}))
		var row OutboxMessageDAO
		check(db.WithContext(ctx).Where("aggregate_id=?", practice.ID).Take(&row).Error)
		if row.Topic != "judge.submission.jobs" {
			t.Fatal("practice promoted without operation")
		}
	})
	t.Run("bounded backlog and retries", func(t *testing.T) { testPriorityOutboxSQL(t, db) })
}

func TestJudgePriorityReadsFullOwningSQLRow(t *testing.T) {
	row, job := priorityFixture()
	db := newRepositoryReadGormDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
		return &repositoryReadRows{columns: []string{"has_operation", "operation_id", "contest_id", "user_id", "problem_id", "submission_id", "request_hash", "attempt_id", "problem_title", "problem_slug", "username", "prepared_at", "state", "admission", "stored_submission_id", "stored_problem_id", "stored_user_id", "stored_language", "stored_source", "current_attempt_id", "current_revision", "current_trigger", "original_revision", "original_trigger"}, values: [][]driver.Value{{true, row.Operation.OperationID, row.Operation.ContestID, row.Operation.UserID, row.Operation.ProblemID, row.Operation.SubmissionID, row.Operation.RequestHash, row.Operation.AttemptID, row.Operation.ProblemTitle, row.Operation.ProblemSlug, row.Operation.Username, row.Operation.PreparedAt, string(row.Operation.State), row.Operation.Admission, row.StoredSubmissionID, row.StoredProblemID, row.StoredUserID, row.StoredLanguage, row.StoredSource, row.CurrentAttemptID, *row.CurrentRevision, row.CurrentTrigger, *row.OriginalRevision, *row.OriginalTrigger}}}, nil
	})
	ctx := context.WithValue(context.Background(), txKey{}, db)
	if contest, err := NewJudgeJobClassifier(nil).IsContestJob(ctx, job); err != nil || !contest {
		t.Fatal("complete SQL mapping lost admission", contest, err)
	}
}

func TestJudgePriorityRequestHashCorrelation(t *testing.T) {
	for _, admin := range []bool{false, true} {
		for _, mode := range []string{"durable_source", "durable_language", "durable_request_hash"} {
			t.Run(fmt.Sprintf("admin=%t/%s", admin, mode), func(t *testing.T) {
				row, job := priorityFixture()
				if admin {
					next := int64(12)
					job.AttemptID = uuid.NewString()
					row.CurrentAttemptID = job.AttemptID
					row.CurrentRevision = &next
					row.CurrentTrigger = "ADMIN_REJUDGE"
				}
				switch mode {
				case "durable_source":
					job.SourceCode += "\n"
					row.StoredSource = job.SourceCode
				case "durable_language":
					job.Language = string(entity.LanguagePython)
					row.StoredLanguage = job.Language
				case "durable_request_hash":
					row.Operation.RequestHash = strings.Repeat("0", 64)
				}
				if contest, err := classifyJudgePriority(row, job); contest || err != op.ErrUnavailable {
					t.Fatal("matching persisted payload bypassed accepted request hash", contest, err)
				}
			})
		}
	}
}
