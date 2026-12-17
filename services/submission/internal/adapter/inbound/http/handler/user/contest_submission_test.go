package user

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/application/dto"
	usecase "go-judge-system/services/submission/internal/application/usecase/user"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
)

type httpContestRunner struct {
	calls   int
	request op.Request
	claims  auth.Claims
	err     error
}

func (r *httpContestRunner) Execute(_ context.Context, c auth.Claims, req op.Request) (*entity.Submission, error) {
	r.calls++
	r.request = req
	r.claims = c
	if r.err != nil {
		return nil, r.err
	}
	return &entity.Submission{ID: 9007199254740993, UserID: c.UserID, ProblemID: req.ProblemID, ProblemName: "Stored title", Language: req.Language, Status: entity.StatusJudging, CreatedAt: time.Date(2026, 12, 12, 1, 2, 3, 0, time.UTC)}, nil
}

func TestContestSubmissionHTTPExistingHandler(t *testing.T) {
	const base = `"problem_id":9223372036854775807,"language":"GO","source_code":" \nπ\r\n "`
	const contest = `"contest_id":"12345678-abcd-4321-8123-123456789abc"`
	const operation = `"operation_id":"22345678-abcd-4321-8123-123456789abc"`
	tests := []struct {
		name, body                string
		noClaims, noRunner        bool
		err                       error
		status, practice, contest int
	}{
		{name: "valid paired forged authority ignored", body: `{` + base + `,` + contest + `,` + operation + `,"user_id":"forged","username":"forged","actor_role":"admin","status":"ACCEPTED","priority":"contest","admission":{}}`, status: 201, contest: 1},
		{name: "practice unaffected", body: `{` + base + `,"user_id":"forged","priority":"contest"}`, status: 201, practice: 1},
		{name: "partial no fallback", body: `{` + base + `,` + contest + `}`, status: 400},
		{name: "null no fallback", body: `{` + base + `,"contest_id":null,"operation_id":null}`, status: 400},
		{name: "alias no fallback", body: `{` + base + `,"Contest_ID":"12345678-abcd-4321-8123-123456789abc",` + operation + `}`, status: 400},
		{name: "duplicate no fallback", body: `{` + base + `,` + contest + `,` + contest + `,` + operation + `}`, status: 400},
		{name: "no claims forged body", body: `{` + base + `,` + contest + `,` + operation + `,"user_id":"32345678-abcd-4321-8123-123456789abc","actor_role":"admin"}`, noClaims: true, status: 401},
		{name: "unconfigured", body: `{` + base + `,` + contest + `,` + operation + `}`, noRunner: true, status: 503},
		{name: "conflict", body: `{` + base + `,` + contest + `,` + operation + `}`, err: op.ErrConflict, status: 409, contest: 1},
		{name: "aborted", body: `{` + base + `,` + contest + `,` + operation + `}`, err: op.ErrAborted, status: 409, contest: 1},
		{name: "denied", body: `{` + base + `,` + contest + `,` + operation + `}`, err: op.ErrUnauthorized, status: 403, contest: 1},
		{name: "outage", body: `{` + base + `,` + contest + `,` + operation + `}`, err: op.ErrUnavailable, status: 503, contest: 1},
		{name: "timeout", body: `{` + base + `,` + contest + `,` + operation + `}`, err: context.DeadlineExceeded, status: 503, contest: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			practice := &fakeCreateSubmissionUseCase{}
			runner := &httpContestRunner{err: tt.err}
			var configured usecase.ContestSubmissionRunner = runner
			if tt.noRunner {
				configured = nil
			}
			handler := NewCreateSubmissionHandler(usecase.NewCreateSubmissionWithContestUseCase(practice, configured))
			claims := auth.Claims{UserID: "32345678-abcd-4321-8123-123456789abc", Username: "verified", Role: rbac.RoleUser}
			router := gin.New()
			router.POST("/api/v1/submissions", func(c *gin.Context) {
				if !tt.noClaims {
					auth.SetClaims(c, claims)
				}
				handler.Handle(c)
			})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/submissions", bytes.NewBufferString(tt.body))
			req.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tt.status, rec.Body.String())
			}
			if practice.called != (tt.practice == 1) || runner.calls != tt.contest {
				t.Fatalf("practice=%v contest=%d", practice.called, runner.calls)
			}
			if tt.status == 201 && tt.contest == 1 {
				if runner.claims.UserID != claims.UserID || runner.claims.Username != "verified" || runner.claims.Role != rbac.RoleUser || runner.request.UserID != claims.UserID || runner.request.ProblemID != 9223372036854775807 || runner.request.SourceCode != " \nπ\r\n " {
					t.Fatalf("untrusted or lossy binding: %+v %+v", runner.claims, runner.request)
				}
				var envelope struct {
					Status string                       `json:"status"`
					Code   int                          `json:"code"`
					Data   dto.CreateSubmissionResponse `json:"data"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
					t.Fatal(err)
				}
				if envelope.Status != "success" || envelope.Code != 20100 || envelope.Data.ID != 9007199254740993 || envelope.Data.ProblemID != 9223372036854775807 || envelope.Data.Status != "JUDGING" || envelope.Data.ProblemTitle != "Stored title" || envelope.Data.Language != "GO" {
					t.Fatalf("response changed: %+v", envelope)
				}
				for _, private := range []string{"source_code", "operation_id", "contest_id", "attempt_id", "admission"} {
					if strings.Contains(rec.Body.String(), `"`+private+`"`) {
						t.Fatalf("response expanded: %s", rec.Body.String())
					}
				}
			}
		})
	}
}
