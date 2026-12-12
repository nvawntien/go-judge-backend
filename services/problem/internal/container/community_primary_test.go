package container

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/middleware"
	sharedoutbox "go-judge-system/pkg/outbox"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/schema"
	problemhttp "go-judge-system/services/problem/internal/adapter/inbound/http"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestPrimaryCommunityModerationRequiresOwningPool(t *testing.T) {
	handler, err := ProvidePrimaryCommunityModerationHandler(nil)
	if handler != nil || !errors.Is(err, reviewlifecycle.ErrUnavailable) {
		t.Fatalf("missing primary: handler=%v err=%v", handler, err)
	}
}

// SQLmock proves composition and failure boundaries, not database acceptance.
func TestPrimaryCommunityModerationCanonicalLookupFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const reviewID = "a1000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		name   string
		actor  bool
		lookup error
		status int
	}{
		{"guest", false, nil, http.StatusUnauthorized},
		{"missing current review", true, sql.ErrNoRows, http.StatusNotFound},
		{"primary unavailable", true, errors.New("PRIVATE DRIVER DETAILS"), http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			primary, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = primary.Close() })
			handler, err := ProvidePrimaryCommunityModerationHandler(&gorm.DB{Config: &gorm.Config{ConnPool: primary}})
			if err != nil {
				t.Fatal(err)
			}
			if tc.actor {
				mock.ExpectQuery(`SELECT r\.id::text,r\.content_id::text,r\.revision_id::text,r\.kind,`).
					WithArgs(reviewID).WillReturnError(tc.lookup)
			}
			router := gin.New()
			if tc.actor {
				router.Use(func(c *gin.Context) {
					auth.SetClaims(c, auth.Claims{UserID: "a1000000-0000-4000-8000-000000000002", Role: rbac.RoleModerator})
					c.Next()
				})
			}
			router.POST("/reviews/:review_id/claim", handler.Claim)
			response := httptest.NewRecorder()
			body := strings.NewReader(`{"command_id":"a1000000-0000-4000-8000-000000000003"}`)
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/reviews/"+reviewID+"/claim", body))
			var envelope map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if response.Code != tc.status || response.Header().Get("Cache-Control") != "no-store" || envelope["data"] != nil || strings.Contains(response.Body.String(), "PRIVATE") {
				t.Fatalf("unsafe failure: status=%d body=%s", response.Code, response.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// The sender is a software double; these tests never contact a broker.
type primaryCommunityFakeSender struct {
	calls atomic.Int32
}

func (s *primaryCommunityFakeSender) Send(context.Context, sharedoutbox.Publication) (sharedoutbox.Result, error) {
	s.calls.Add(1)
	return sharedoutbox.Result{}, errors.New("unexpected producer send")
}

func primaryCommunityProducerPool(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	primary, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = primary.Close() })
	// Deliberately no SQL, transaction, prepare or ping expectations: construction
	// must only assemble the existing owning adapters, never initialize storage.
	return &gorm.DB{Config: &gorm.Config{ConnPool: primary}}, mock
}

func TestPrimaryCommunityProducerRejectsInvalidDependencies(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		missingDB, missingSender bool
		owner                    string
	}{
		{name: "nil DB", missingDB: true, owner: "problem-notification-test"},
		{name: "nil sender", missingSender: true, owner: "problem-notification-test"},
		{name: "empty owner", owner: ""},
		{name: "whitespace owner", owner: " "},
		{name: "leading space owner", owner: " owner"},
		{name: "trailing space owner", owner: "owner "},
		{name: "control owner", owner: "own\ner"},
		{name: "DEL owner", owner: "own\x7fer"},
		{name: "invalid UTF8 owner", owner: string([]byte{0xff})},
		{name: "oversized owner", owner: strings.Repeat("x", 256)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := primaryCommunityProducerPool(t)
			if tc.missingDB {
				db = nil
			}
			fake := &primaryCommunityFakeSender{}
			var sender sharedoutbox.Sender = fake
			if tc.missingSender {
				sender = nil
			}
			producer, err := ProvidePrimaryCommunityProducer(db, sender, tc.owner)
			want := sharedoutbox.ErrInvalid
			if tc.missingDB {
				want = reviewlifecycle.ErrUnavailable
			}
			if producer != nil || !errors.Is(err, want) {
				t.Fatalf("invalid constructor inputs: producer=%v err=%v", producer, err)
			}
			if fake.calls.Load() != 0 {
				t.Fatal("constructor invoked sender")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPrimaryCommunityProducerConstructsWithoutSQLAndCanceledRunDoesNoWork(t *testing.T) {
	for _, owner := range []string{"problem-notification-test", strings.Repeat("x", 255)} {
		t.Run(owner, func(t *testing.T) {
			db, mock := primaryCommunityProducerPool(t)
			sender := &primaryCommunityFakeSender{}
			producer, err := ProvidePrimaryCommunityProducer(db, sender, owner)
			if err != nil || producer == nil {
				t.Fatalf("construct producer: %v", err)
			}
			if producer.Handler == nil {
				t.Fatal("missing primary moderation handler")
			}
			if sender.calls.Load() != 0 {
				t.Fatal("constructor invoked sender")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			done := make(chan error, 1)
			go func() { done <- producer.Run(ctx) }()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("canceled Run: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("canceled Run failed to join within test deadline")
			}
			if sender.calls.Load() != 0 {
				t.Fatal("canceled Run invoked sender")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPrimaryCommunityProducerRegistration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, name := range []string{"nil app", "nil router", "nil component", "missing relay", "missing handler", "duplicate", "valid"} {
		t.Run(name, func(t *testing.T) {
			db, mock := primaryCommunityProducerPool(t)
			sender := &primaryCommunityFakeSender{}
			producer, err := ProvidePrimaryCommunityProducer(db, sender, "problem-registration-test")
			if err != nil {
				t.Fatal(err)
			}
			router := problemhttp.NewRouter(nil, nil, middleware.NewAuthMiddleware(nil), zap.NewNop())
			app := &App{Router: router}
			switch name {
			case "nil app":
				app = nil
			case "nil router":
				app.Router = nil
			case "nil component":
				producer = nil
			case "missing relay":
				producer = &CommunityProducer{Handler: producer.Handler}
			case "missing handler":
				producer = &CommunityProducer{relay: producer.relay}
			case "duplicate":
				if err := app.RegisterCommunityProducer(producer); err != nil {
					t.Fatal(err)
				}
			}
			err = app.RegisterCommunityProducer(producer)
			if name == "valid" {
				if err != nil || app.communityProducer != producer {
					t.Fatalf("registration failed: %v", err)
				}
			} else {
				if !errors.Is(err, sharedoutbox.ErrInvalid) {
					t.Fatalf("invalid registration accepted: %v", err)
				}
				if app != nil && name != "duplicate" && app.communityProducer != nil {
					t.Fatal("failed registration retained component")
				}
				if name == "duplicate" && app.communityProducer != producer {
					t.Fatal("duplicate changed registered component")
				}
			}
			if sender.calls.Load() != 0 {
				t.Fatal("registration invoked sender")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPrimaryCommunityProducerOwnsSupervisedSender(t *testing.T) {
	db, mock := primaryCommunityProducerPool(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	policy := sharedoutbox.DefaultPolicy()
	sender, err := sharedoutbox.NewProcessSender(sharedoutbox.ProcessConfig{
		Path: executable, Capacity: policy.Capacity, MaxFrame: 1 << 20,
		Deadline: policy.SendTimeout, Cleanup: policy.CleanupTimeout,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	defer sender.Close(ctx)
	if _, err := ProvidePrimaryCommunityProducer(db, sender, "problem-relay"); err != nil {
		t.Fatal(err)
	}
	if _, err := ProvidePrimaryCommunityProducer(db, sender, "second-runner"); !errors.Is(err, sharedoutbox.ErrInvalid) {
		t.Fatalf("second runner reused the process sender: %v", err)
	}
	if err := sender.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if stats := sender.Stats(); stats.Starts != 0 || stats.Reaped != 0 || sender.Active() != 0 {
		t.Fatalf("idle composition launched a sender process: %+v", stats)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestProblemStartupSchemaRequiresExactCanonicalVersion(t *testing.T) {
	for _, tc := range []struct {
		name, database  string
		version         int
		applied, wantOK bool
	}{
		{"canonical version", "problem_db", schema.ProblemVersion, true, true},
		{"stale version", "problem_db", schema.ProblemVersion - 1, true, false},
		{"unexpected newer version", "problem_db", schema.ProblemVersion + 1, true, false},
		{"unapplied version", "problem_db", schema.ProblemVersion, false, false},
		{"foreign database", "other_db", schema.ProblemVersion, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectQuery("SELECT current_database").WillReturnRows(sqlmock.NewRows([]string{"database", "version_id", "is_applied"}).AddRow(tc.database, tc.version, tc.applied))
			if err := verifyProblemSchema(context.Background(), db); (err == nil) != tc.wantOK {
				t.Fatalf("schema verification = %v, want valid = %t", err, tc.wantOK)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
