package contest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	userhandler "go-judge-system/services/submission/internal/adapter/inbound/http/handler/user"
	userusecase "go-judge-system/services/submission/internal/application/usecase/user"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	judge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/application/port/outbound"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
)

type testTxKey struct{}
type operationMemory struct {
	outbound.ContestOperationRepository
	row             *op.Operation
	submission      *entity.Submission
	attempts        int
	jobs            []judge.JobMessage
	failPublish     bool
	loseCommit      bool
	cancelOnPublish context.CancelFunc
	txCount         int
}

func cloneOperation(row *op.Operation) *op.Operation {
	if row == nil {
		return nil
	}
	copy := *row
	return &copy
}
func (m *operationMemory) Get(context.Context, string) (*op.Operation, error) {
	return cloneOperation(m.row), nil
}
func (m *operationMemory) Prepare(_ context.Context, r op.Request, username, attemptID string) (*op.Operation, error) {
	if m.row == nil {
		hash, _ := r.Hash()
		m.row = &op.Operation{Binding: op.Binding{OperationID: r.OperationID, ContestID: r.ContestID, UserID: r.UserID, ProblemID: r.ProblemID, SubmissionID: 901}, RequestHash: hash, AttemptID: attemptID, Metadata: op.Metadata{Username: username}, PreparedAt: time.Now().UTC(), State: op.Prepared}
	}
	return cloneOperation(m.row), m.row.Check(r)
}
func (m *operationMemory) Lock(ctx context.Context, id string) (*op.Operation, error) {
	if ctx.Value(testTxKey{}) != m {
		return nil, errors.New("lock outside tx")
	}
	return m.Get(ctx, id)
}
func (m *operationMemory) MarkCommitted(ctx context.Context, _ op.Operation, a op.Admission, metadata op.Metadata) error {
	if ctx.Value(testTxKey{}) != m {
		return errors.New("mark outside tx")
	}
	m.row.State = op.Committed
	m.row.Admission = &a
	m.row.Metadata = metadata
	return nil
}
func (m *operationMemory) ExecuteInTx(ctx context.Context, fn func(context.Context) error) error {
	m.txCount++
	oldRow, oldSubmission, oldAttempts, oldJobs := cloneOperation(m.row), m.submission, m.attempts, len(m.jobs)
	err := fn(context.WithValue(ctx, testTxKey{}, m))
	if err != nil {
		m.row, m.submission, m.attempts = oldRow, oldSubmission, oldAttempts
		m.jobs = m.jobs[:oldJobs]
		return err
	}
	if m.loseCommit {
		m.loseCommit = false
		return errors.New("lost database commit reply with sensitive diagnostics")
	}
	return nil
}

type submissionMemory struct {
	outbound.SubmissionRepository
	m *operationMemory
}

func (s submissionMemory) Create(ctx context.Context, e *entity.Submission) error {
	if ctx.Value(testTxKey{}) != s.m {
		return errors.New("submission outside tx")
	}
	copy := *e
	s.m.submission = &copy
	return nil
}
func (s submissionMemory) GetByID(context.Context, int64) (*entity.Submission, error) {
	copy := *s.m.submission
	return &copy, nil
}

type attemptMemory struct {
	outbound.SubmissionAttemptRepository
	m *operationMemory
}

func (s attemptMemory) Create(ctx context.Context, a *entity.SubmissionAttempt) error {
	if ctx.Value(testTxKey{}) != s.m || a.AttemptID != s.m.row.AttemptID || a.SubmissionID != s.m.row.SubmissionID {
		return errors.New("wrong attempt or transaction")
	}
	s.m.attempts++
	return nil
}
func (m *operationMemory) Publish(ctx context.Context, j judge.JobMessage) error {
	if ctx.Value(testTxKey{}) != m {
		return errors.New("publication outside tx")
	}
	if m.row.State != op.Committed || m.row.Admission == nil || m.row.Admission.Validate(m.row.Binding) != nil || m.submission == nil || m.attempts != 1 {
		return errors.New("publisher cannot read committed association and original attempt")
	}
	m.jobs = append(m.jobs, j)
	if m.cancelOnPublish != nil {
		m.cancelOnPublish()
	}
	if m.failPublish {
		return errors.New("private source/database diagnostic sentinel")
	}
	return nil
}

type generatedID struct{}

func (generatedID) NewAttemptID() string { return uuid.NewString() }

type admissionFunc func(context.Context, op.Binding) (op.Admission, error)

func (f admissionFunc) AdmitSubmission(ctx context.Context, b op.Binding) (op.Admission, error) {
	return f(ctx, b)
}

type problemFunc func(context.Context, op.Binding, op.Admission) (dto.ProblemMetadata, error)

func (f problemFunc) GetContestProblem(ctx context.Context, b op.Binding, a op.Admission) (dto.ProblemMetadata, error) {
	return f(ctx, b, a)
}

func testRequest() (auth.Claims, op.Request) {
	user := uuid.NewString()
	return auth.Claims{UserID: user, Username: "synthetic", Role: rbac.RoleUser}, op.Request{OperationID: uuid.NewString(), ContestID: uuid.NewString(), UserID: user, ProblemID: 42, Language: entity.LanguageGo, SourceCode: "package main\nfunc main() {}"}
}
func testAdmission(b op.Binding) op.Admission {
	return op.Admission{Binding: b, RegistrationID: uuid.NewString(), ScheduleRevision: 7, AdmittedAt: time.Date(2026, 12, 11, 0, 0, 0, 123456789, time.UTC)}
}
func fixtureUsecase(t *testing.T) (*Operations, *operationMemory, *int, *int) {
	t.Helper()
	m := &operationMemory{}
	rpcCalls, metadataCalls := 0, 0
	var saved *op.Admission
	admission := admissionFunc(func(ctx context.Context, b op.Binding) (op.Admission, error) {
		rpcCalls++
		if ctx.Value(testTxKey{}) != nil || m.row == nil || m.row.Binding != b {
			t.Fatal("RPC before durable prepare or inside tx")
		}
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second {
			t.Fatal("unbounded admission")
		}
		if saved == nil {
			a := testAdmission(b)
			saved = &a
		}
		return *saved, nil
	})
	problems := problemFunc(func(ctx context.Context, b op.Binding, a op.Admission) (dto.ProblemMetadata, error) {
		metadataCalls++
		if ctx.Value(testTxKey{}) != nil || a.Validate(b) != nil {
			t.Fatal("metadata read must use complete admission outside transaction")
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("unbounded metadata")
		}
		return dto.ProblemMetadata{ID: b.ProblemID, Title: "Authoritative hidden contest title", Slug: "owning-reservation-slug", Track: contenttrack.DSA}, nil
	})
	return NewOperations(m, m, submissionMemory{m: m}, attemptMemory{m: m}, m, generatedID{}, problems, admission), m, &rpcCalls, &metadataCalls
}

func TestContestCommitRecoveryUsesOriginalPipelineAndBinding(t *testing.T) {
	u, m, rpc, metadata := fixtureUsecase(t)
	claims, req := testRequest()
	ctx := context.Background()
	prepared, err := u.Prepare(ctx, claims, req)
	if err != nil {
		t.Fatal(err)
	}
	if *rpc != 0 || *metadata != 0 || prepared.AttemptID == "" {
		t.Fatal("Prepare must only allocate identity")
	}
	m.loseCommit = true
	if _, err := u.Execute(ctx, claims, req); err != op.ErrUnavailable {
		t.Fatalf("commit uncertainty must be sanitized: %v", err)
	}
	if m.row.State != op.Committed {
		t.Fatal("fixture did not commit")
	}
	first := *m.submission
	if first.PracticeTrack != nil {
		t.Fatal("contest submission carried practice evidence")
	}
	// A response lost after commit must recover without any remote dependency.
	u.admission = admissionFunc(func(context.Context, op.Binding) (op.Admission, error) {
		t.Fatal("committed replay called Contest")
		return op.Admission{}, nil
	})
	u.problems = problemFunc(func(context.Context, op.Binding, op.Admission) (dto.ProblemMetadata, error) {
		t.Fatal("committed replay called Problem")
		return dto.ProblemMetadata{}, nil
	})
	recovered, err := u.Execute(ctx, claims, req)
	if err != nil || !reflect.DeepEqual(first, *recovered) {
		t.Fatalf("lost reply recovery: %v", err)
	}
	if len(m.jobs) != 1 || m.attempts != 1 || m.jobs[0].AttemptID != prepared.AttemptID || m.jobs[0].ProblemSlug != "owning-reservation-slug" || recovered.ProblemName != "Authoritative hidden contest title" {
		t.Fatal("not the original pipeline or authoritative metadata")
	}
	for _, mutate := range []func(*op.Request){func(r *op.Request) { r.SourceCode += "\n" }, func(r *op.Request) { r.Language = entity.LanguagePython }, func(r *op.Request) { r.ProblemID++ }, func(r *op.Request) { r.ContestID = uuid.NewString() }} {
		changed := req
		mutate(&changed)
		if _, err := u.Execute(ctx, claims, changed); err != op.ErrConflict {
			t.Fatalf("mutated retry: %v", err)
		}
	}
	bad := *m.row.Admission
	bad.ScheduleRevision++
	if _, err := u.Commit(ctx, claims, req, bad); err != op.ErrConflict {
		t.Fatalf("mutated admission: %v", err)
	}
}

func TestContestPublicationFailureRollsBackAndRetryKeepsIdentity(t *testing.T) {
	u, m, _, _ := fixtureUsecase(t)
	claims, req := testRequest()
	ctx := context.Background()
	prepared, err := u.Prepare(ctx, claims, req)
	if err != nil {
		t.Fatal(err)
	}
	m.failPublish = true
	if _, err := u.Execute(ctx, claims, req); err != op.ErrUnavailable {
		t.Fatalf("unsafe error: %v", err)
	}
	if m.row.State != op.Prepared || m.submission != nil || m.attempts != 0 || len(m.jobs) != 0 {
		t.Fatal("partial acceptance survived failed outbox")
	}
	m.failPublish = false
	result, err := u.Execute(ctx, claims, req)
	if err != nil {
		t.Fatal(err)
	}
	if result.ID != prepared.SubmissionID || result.CurrentAttemptID != prepared.AttemptID {
		t.Fatal("retry replaced identity")
	}
}

func TestContestCancellationAdmissionAndMetadataFailuresNeverCommit(t *testing.T) {
	for _, mode := range []string{"admission_unavailable", "metadata_unavailable", "premium", "wrong_problem", "cancel_after_publish", "abort_during_metadata"} {
		t.Run(mode, func(t *testing.T) {
			u, m, _, _ := fixtureUsecase(t)
			claims, req := testRequest()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch mode {
			case "admission_unavailable":
				u.admission = admissionFunc(func(context.Context, op.Binding) (op.Admission, error) { return op.Admission{}, errors.New("private") })
			case "metadata_unavailable":
				u.problems = problemFunc(func(context.Context, op.Binding, op.Admission) (dto.ProblemMetadata, error) {
					return dto.ProblemMetadata{}, errors.New("private")
				})
			case "premium", "wrong_problem":
				u.problems = problemFunc(func(_ context.Context, b op.Binding, _ op.Admission) (dto.ProblemMetadata, error) {
					p := dto.ProblemMetadata{ID: b.ProblemID, Track: contenttrack.DSA}
					if mode == "premium" {
						p.Track = contenttrack.BeyondLeetcode
					} else {
						p.ID++
					}
					return p, nil
				})
			case "cancel_after_publish":
				m.cancelOnPublish = cancel
			case "abort_during_metadata":
				original := u.problems
				u.problems = problemFunc(func(c context.Context, b op.Binding, a op.Admission) (dto.ProblemMetadata, error) {
					m.row.State = op.Aborted
					return original.GetContestProblem(c, b, a)
				})
			}
			_, err := u.Execute(ctx, claims, req)
			if err == nil {
				t.Fatal("failure accepted")
			}
			if m.submission != nil || m.attempts != 0 || len(m.jobs) != 0 {
				t.Fatal("failure left partial workload")
			}
			if mode == "cancel_after_publish" && !errors.Is(err, context.Canceled) {
				t.Fatalf("missing final context guard: %v", err)
			}
			if mode == "abort_during_metadata" && err != op.ErrAborted {
				t.Fatalf("late commit not fenced: %v", err)
			}
		})
	}
}

func TestContestRejectsUntrustedIdentityAndOversizedBatchesBeforeIO(t *testing.T) {
	u, m, _, _ := fixtureUsecase(t)
	claims, req := testRequest()
	claims.UserID = uuid.NewString()
	if _, err := u.Prepare(context.Background(), claims, req); err != op.ErrUnauthorized || m.row != nil {
		t.Fatal("untrusted identity")
	}
	if _, err := u.ResolveBatch(context.Background(), make([]op.Binding, 101)); err != op.ErrInvalid {
		t.Fatal("unbounded batch")
	}
	if _, err := u.ReconcileBatch(context.Background(), uuid.NewString(), nil); err != op.ErrInvalid {
		t.Fatal("empty reconciliation")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := u.Execute(ctx, claims, req); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled request made progress")
	}
}

type operationPracticeCounter struct{ calls int }

func (p *operationPracticeCounter) Execute(context.Context, auth.Claims, dto.CreateSubmissionRequest) (dto.CreateSubmissionResponse, error) {
	p.calls++
	return dto.CreateSubmissionResponse{}, nil
}

func TestContestAuthorityErrorsReachSubmitHTTP(t *testing.T) {
	for _, stage := range []string{"admission", "metadata"} {
		for _, tt := range []struct {
			name        string
			cause, want error
			status      int
		}{
			{"invalid", op.ErrInvalid, op.ErrInvalid, 400},
			{"unauthorized", op.ErrUnauthorized, op.ErrUnauthorized, 403},
			{"conflict", op.ErrConflict, op.ErrConflict, 409},
			{"aborted", op.ErrAborted, op.ErrAborted, 409},
			{"unavailable", op.ErrUnavailable, op.ErrUnavailable, 503},
			{"unknown", errors.New("private adapter diagnostic"), op.ErrUnavailable, 503},
		} {
			t.Run(stage+"/"+tt.name, func(t *testing.T) {
				u, memory, _, _ := fixtureUsecase(t)
				claims, req := testRequest()
				wrapped := fmt.Errorf("authority: %w", tt.cause)
				if stage == "admission" {
					u.admission = admissionFunc(func(context.Context, op.Binding) (op.Admission, error) { return op.Admission{}, wrapped })
				} else {
					u.problems = problemFunc(func(context.Context, op.Binding, op.Admission) (dto.ProblemMetadata, error) {
						return dto.ProblemMetadata{}, wrapped
					})
				}
				if result, err := u.Execute(context.Background(), claims, req); result != nil || !errors.Is(err, tt.want) {
					t.Fatalf("Operations result=%+v error=%v want=%v", result, err, tt.want)
				}
				// Use the real Operations as the runner, then the existing browser handler.
				practice := &operationPracticeCounter{}
				handler := userhandler.NewCreateSubmissionHandler(userusecase.NewCreateSubmissionWithContestUseCase(practice, u))
				payload, err := json.Marshal(dto.CreateSubmissionRequest{ProblemID: req.ProblemID, Language: string(req.Language), SourceCode: req.SourceCode, ContestID: &req.ContestID, OperationID: &req.OperationID})
				if err != nil {
					t.Fatal(err)
				}
				gin.SetMode(gin.TestMode)
				router := gin.New()
				router.POST("/api/v1/submissions", func(c *gin.Context) { auth.SetClaims(c, claims); handler.Handle(c) })
				recorder := httptest.NewRecorder()
				request := httptest.NewRequest("POST", "/api/v1/submissions", bytes.NewReader(payload))
				request.Header.Set("Content-Type", "application/json")
				router.ServeHTTP(recorder, request)
				if recorder.Code != tt.status {
					t.Fatalf("HTTP status=%d want=%d body=%s", recorder.Code, tt.status, recorder.Body.String())
				}
				if practice.calls != 0 || memory.row == nil || memory.row.State != op.Prepared || memory.submission != nil || memory.txCount != 0 || memory.attempts != 0 || len(memory.jobs) != 0 {
					t.Fatal("authority failure fell back or wrote partial workload")
				}
			})
		}
	}
}

func TestContestAuthorityDeadlineOverridesKnownError(t *testing.T) {
	for _, stage := range []string{"admission", "metadata"} {
		t.Run(stage, func(t *testing.T) {
			u, memory, _, _ := fixtureUsecase(t)
			claims, req := testRequest()
			if stage == "admission" {
				u.admission = admissionFunc(func(ctx context.Context, _ op.Binding) (op.Admission, error) {
					<-ctx.Done()
					return op.Admission{}, op.ErrUnauthorized
				})
			} else {
				u.problems = problemFunc(func(ctx context.Context, _ op.Binding, _ op.Admission) (dto.ProblemMetadata, error) {
					<-ctx.Done()
					return dto.ProblemMetadata{}, op.ErrUnauthorized
				})
			}
			result, err := u.Execute(context.Background(), claims, req)
			if result != nil || !errors.Is(err, op.ErrUnavailable) || memory.txCount != 0 {
				t.Fatalf("expired authority result=%+v error=%v transactions=%d", result, err, memory.txCount)
			}
		})
	}
}

func TestContestAuthorityPreservesParentCancellation(t *testing.T) {
	for _, stage := range []string{"admission", "metadata"} {
		t.Run(stage, func(t *testing.T) {
			u, memory, _, _ := fixtureUsecase(t)
			claims, req := testRequest()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if stage == "admission" {
				u.admission = admissionFunc(func(context.Context, op.Binding) (op.Admission, error) {
					cancel()
					return op.Admission{}, op.ErrUnauthorized
				})
			} else {
				u.problems = problemFunc(func(context.Context, op.Binding, op.Admission) (dto.ProblemMetadata, error) {
					cancel()
					return dto.ProblemMetadata{}, op.ErrUnauthorized
				})
			}
			result, err := u.Execute(ctx, claims, req)
			if result != nil || !errors.Is(err, context.Canceled) || memory.txCount != 0 {
				t.Fatalf("canceled authority result=%+v error=%v transactions=%d", result, err, memory.txCount)
			}
		})
	}
}
