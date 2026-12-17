package container

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/rbac"
	submissionhttp "go-judge-system/services/submission/internal/adapter/inbound/http"
	"go-judge-system/services/submission/internal/adapter/inbound/http/handler"
	userhandler "go-judge-system/services/submission/internal/adapter/inbound/http/handler/user"
	resultconsumer "go-judge-system/services/submission/internal/adapter/inbound/kafka"
	jobrelay "go-judge-system/services/submission/internal/adapter/outbound/outbox"
	stream "go-judge-system/services/submission/internal/adapter/outbound/stream"
	"go-judge-system/services/submission/internal/application/dto"
	userinbound "go-judge-system/services/submission/internal/application/port/inbound/user"
	userusecase "go-judge-system/services/submission/internal/application/usecase/user"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	"go.uber.org/zap"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// A database/sql mock drives the real GORM repositories and Operations on replay.
// It is not a PostgreSQL/schema fixture and rejects all writes and unexpected SQL.
type contestBootSQL struct {
	queries, begins, commits atomic.Int64
	unavailable              atomic.Bool
	req                      op.Request
}
type contestBootConnector struct{ state *contestBootSQL }

func (c contestBootConnector) Connect(context.Context) (driver.Conn, error) {
	return &contestBootConn{c.state}, nil
}
func (c contestBootConnector) Driver() driver.Driver { return contestBootDriver{c.state} }

type contestBootDriver struct{ state *contestBootSQL }

func (d contestBootDriver) Open(string) (driver.Conn, error) { return &contestBootConn{d.state}, nil }

type contestBootConn struct{ state *contestBootSQL }

func (c *contestBootConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (c *contestBootConn) Close() error { return nil }
func (c *contestBootConn) Begin() (driver.Tx, error) {
	c.state.begins.Add(1)
	return contestBootTx{c.state}, nil
}
func (c *contestBootConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.state.queries.Add(1)
	if c.state.unavailable.Load() {
		return nil, errors.New("owning schema unavailable")
	}
	r := c.state.req
	now := time.Date(2026, 12, 12, 1, 2, 3, 0, time.UTC)
	if strings.Contains(query, `"contest_submission_operations"`) {
		hash, _ := r.Hash()
		admission, _ := json.Marshal(op.Admission{Binding: op.Binding{OperationID: r.OperationID, ContestID: r.ContestID, UserID: r.UserID, ProblemID: r.ProblemID, SubmissionID: 901}, RegistrationID: "42345678-abcd-4321-8123-123456789abc", ScheduleRevision: 1, AdmittedAt: now})
		return &contestBootRows{columns: []string{"operation_id", "contest_id", "user_id", "problem_id", "submission_id", "request_hash", "attempt_id", "problem_title", "problem_slug", "username", "prepared_at", "state", "admission"}, values: []driver.Value{r.OperationID, r.ContestID, r.UserID, r.ProblemID, int64(901), hash, "52345678-abcd-4321-8123-123456789abc", "Stored title", "stored-title", "verified", now, string(op.Committed), admission}}, nil
	}
	if strings.Contains(query, `"submissions"`) {
		return &contestBootRows{columns: []string{"id", "user_id", "problem_id", "language", "current_attempt_id", "status", "problem_name", "created_at", "updated_at"}, values: []driver.Value{int64(901), r.UserID, r.ProblemID, string(r.Language), "52345678-abcd-4321-8123-123456789abc", string(entity.StatusAccepted), "Stored title", now, now}}, nil
	}
	return nil, errors.New("unexpected SQL: " + query)
}

type contestBootTx struct{ state *contestBootSQL }

func (tx contestBootTx) Commit() error   { tx.state.commits.Add(1); return nil }
func (tx contestBootTx) Rollback() error { return nil }

type contestBootRows struct {
	columns []string
	values  []driver.Value
	read    bool
}

func (r *contestBootRows) Columns() []string { return r.columns }
func (r *contestBootRows) Close() error      { return nil }
func (r *contestBootRows) Next(values []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read = true
	copy(values, r.values)
	return nil
}

type contestBootPractice struct{ calls atomic.Int64 }

func (p *contestBootPractice) Execute(context.Context, auth.Claims, dto.CreateSubmissionRequest) (dto.CreateSubmissionResponse, error) {
	p.calls.Add(1)
	return dto.CreateSubmissionResponse{ID: 77}, nil
}

type contestBootAuthority struct{ calls atomic.Int64 }

func (a *contestBootAuthority) AdmitSubmission(context.Context, op.Binding) (op.Admission, error) {
	a.calls.Add(1)
	return op.Admission{}, op.ErrUnavailable
}
func (a *contestBootAuthority) GetContestProblem(context.Context, op.Binding, op.Admission) (dto.ProblemMetadata, error) {
	a.calls.Add(1)
	return dto.ProblemMetadata{}, op.ErrUnavailable
}

// Embedding makes any attempted broker operation fail the test rather than
// starting a second background consumer/relay during boot.
type contestBootProducer struct{ sarama.SyncProducer }
type contestBootConsumer struct{ sarama.ConsumerGroup }

func contestBootFixture(t *testing.T) (*App, ContestParticipationDependencies, *contestBootSQL, *contestBootPractice) {
	t.Helper()
	state := &contestBootSQL{req: op.Request{ContestID: "12345678-abcd-4321-8123-123456789abc", OperationID: "22345678-abcd-4321-8123-123456789abc", UserID: "32345678-abcd-4321-8123-123456789abc", ProblemID: 42, Language: entity.LanguageGo, SourceCode: "package main"}}
	sqlDB := sql.OpenDB(contestBootConnector{state})
	t.Cleanup(func() { sqlDB.Close() })
	db, err := gorm.Open(gormpostgres.New(gormpostgres.Config{Conn: sqlDB}), &gorm.Config{DisableAutomaticPing: true, Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	practice := &contestBootPractice{}
	authority := &contestBootAuthority{}
	deps := ContestParticipationDependencies{Practice: practice, Admission: authority, Problems: authority, ContestJobTopic: "judge.submission.jobs.contest", EventHub: stream.NewSubmissionEventHub()}
	gin.SetMode(gin.TestMode)
	// This is the existing fail-closed default provider, not a Contest runner stub.
	defaultUC := ProvideCreateSubmissionUseCase(nil, nil, nil, nil, nil, nil, nil, nil)
	router := contestBootRouter(defaultUC)
	app := &App{Config: &config.Config{}, Database: db, Router: router, Logger: zap.NewNop(), KafkaProducer: &contestBootProducer{}, KafkaConsumer: &contestBootConsumer{}, OutboxRelay: &jobrelay.OutboxRelay{}, ResultConsumer: &resultconsumer.JudgeResultConsumer{}}
	return app, deps, state, practice
}
func contestBootRouter(practice userinbound.CreateSubmissionUseCase) *submissionhttp.Router {
	return submissionhttp.NewRouter(&handler.UserHandler{CreateSubmission: userhandler.NewCreateSubmissionHandler(practice)}, &handler.AdminHandler{}, func(c *gin.Context) {
		auth.SetClaims(c, auth.Claims{UserID: "32345678-abcd-4321-8123-123456789abc", Username: "verified", Role: rbac.RoleUser})
	}, zap.NewNop())
}
func serveContestBoot(t *testing.T, router *submissionhttp.Router) string {
	t.Helper()
	router.SetupRoutes()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	done := make(chan error, 1)
	go func() { done <- router.Start(address) }()
	select {
	case <-router.Ready():
	case err := <-done:
		t.Fatalf("start router: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("router did not start")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		router.Shutdown(ctx)
		<-done
	})
	return "http://" + address + "/api/v1/submissions"
}
func submitContestBoot(t *testing.T, url, body string) int {
	t.Helper()
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	io.Copy(io.Discard, response.Body)
	return response.StatusCode
}

const contestBootPayload = `{"problem_id":42,"language":"GO","source_code":"package main","contest_id":"12345678-abcd-4321-8123-123456789abc","operation_id":"22345678-abcd-4321-8123-123456789abc"}`

func TestContestBootRealGORMReplayAndDefaultPractice(t *testing.T) {
	app, deps, state, practice := contestBootFixture(t)
	oldRelay, oldConsumer := app.OutboxRelay, app.ResultConsumer
	graph, err := app.ConfigureContestParticipation(deps)
	if err != nil {
		t.Fatal(err)
	}
	if graph.Operations == nil || graph.Finalization == nil || graph.ApplyJudgeResult == nil || graph.JudgedRegistry == nil || graph.JudgedStore == nil || app.OutboxRelay == oldRelay || app.ResultConsumer == oldConsumer {
		t.Fatal("incomplete participation composition")
	}
	if state.queries.Load() != 0 || state.begins.Load() != 0 {
		t.Fatal("boot performed database IO")
	}
	url := serveContestBoot(t, app.Router)
	for i := 0; i < 2; i++ {
		if status := submitContestBoot(t, url, contestBootPayload); status != 201 {
			t.Fatalf("replay status %d", status)
		}
	}
	if state.commits.Load() != 2 || state.begins.Load() != 2 || practice.calls.Load() != 0 || deps.Admission.(*contestBootAuthority).calls.Load() != 0 {
		t.Fatal("replay did not use existing owning Operations")
	}
	if status := submitContestBoot(t, url, strings.Replace(contestBootPayload, "package main", "changed source", 1)); status != 409 {
		t.Fatalf("conflict status %d", status)
	}
	state.unavailable.Store(true)
	if status := submitContestBoot(t, url, contestBootPayload); status != 503 {
		t.Fatalf("outage status %d", status)
	}
	queries := state.queries.Load()
	if status := submitContestBoot(t, url, `{"problem_id":42,"language":"GO","source_code":"practice"}`); status != 201 || practice.calls.Load() != 1 || state.queries.Load() != queries {
		t.Fatal("practice was changed or queried Contest schema")
	}
	// No schema, worker or broker is needed for the default paired-request guard.
	defaultApp, _, defaultState, _ := contestBootFixture(t)
	if status := submitContestBoot(t, serveContestBoot(t, defaultApp.Router), contestBootPayload); status != 503 || defaultState.queries.Load() != 0 {
		t.Fatal("default app did not fail closed before IO")
	}
}

func TestContestBootErrorsPreserveExistingComponents(t *testing.T) {
	for _, name := range []string{"missing practice", "missing admission", "typed nil authority", "missing problems", "missing hub", "empty topic", "invalid topic", "same topic", "missing primary", "missing producer", "missing consumer", "after route setup", "already started"} {
		t.Run(name, func(t *testing.T) {
			app, deps, state, _ := contestBootFixture(t)
			switch name {
			case "missing practice":
				deps.Practice = nil
			case "missing admission":
				deps.Admission = nil
			case "typed nil authority":
				var authority *contestBootAuthority
				deps.Admission = authority
			case "missing problems":
				deps.Problems = nil
			case "missing hub":
				deps.EventHub = nil
			case "empty topic":
				deps.ContestJobTopic = ""
			case "invalid topic":
				deps.ContestJobTopic = "invalid topic"
			case "same topic":
				deps.ContestJobTopic = "judge.submission.jobs"
			case "missing primary":
				app.Database = nil
			case "missing producer":
				app.KafkaProducer = nil
			case "missing consumer":
				app.KafkaConsumer = nil
			case "after route setup":
				app.Router.SetupRoutes()
			case "already started":
				app.started = true
			}
			relay, consumer := app.OutboxRelay, app.ResultConsumer
			if graph, err := app.ConfigureContestParticipation(deps); err == nil || graph != nil {
				t.Fatal("invalid boot accepted")
			}
			if app.OutboxRelay != relay || app.ResultConsumer != consumer || app.contestConfigured || state.queries.Load() != 0 {
				t.Fatal("failed boot mutated runtime")
			}
			// Directly inspect the actual bound default handler through HTTP when routes
			// were not already configured. A valid pair must still return 503 without IO.
			if name != "after route setup" && name != "already started" {
				if status := submitContestBoot(t, serveContestBoot(t, app.Router), contestBootPayload); status != 503 || state.queries.Load() != 0 {
					t.Fatal("failed boot changed existing handler")
				}
			}
		})
	}
}

func TestContestBootCannotSwapAfterConfigurationAndNilReceivers(t *testing.T) {
	app, deps, _, _ := contestBootFixture(t)
	if _, err := app.ConfigureContestParticipation(deps); err != nil {
		t.Fatal(err)
	}
	relay, consumer := app.OutboxRelay, app.ResultConsumer
	if _, err := app.ConfigureContestParticipation(deps); err == nil {
		t.Fatal("duplicate boot accepted")
	}
	if app.OutboxRelay != relay || app.ResultConsumer != consumer {
		t.Fatal("duplicate boot replaced runtime")
	}
	app.Router.SetupRoutes()
	if err := app.Router.ConfigureCreateSubmission(userhandler.NewCreateSubmissionHandler(userusecase.NewCreateSubmissionWithContestUseCase(deps.Practice, nil))); err == nil {
		t.Fatal("live handler swap accepted")
	}
	var absent *App
	if _, err := absent.ConfigureContestParticipation(deps); err == nil {
		t.Fatal("nil app accepted")
	}
	if err := absent.Run(); err == nil {
		t.Fatal("nil app Run accepted")
	}
	var router *submissionhttp.Router
	if err := router.ConfigureCreateSubmission(nil); err == nil {
		t.Fatal("nil router accepted")
	}
}
