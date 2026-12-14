package problem

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/application/dto"
	statement "go-judge-system/services/problem/internal/application/usecase/contestreservation"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

const httpStatementContest = "22222222-2222-4222-8222-222222222222"

var httpStatementClaims = auth.Claims{UserID: "11111111-1111-4111-8111-111111111111", Username: "verified-reader", Role: rbac.RoleUser}

type httpStatementFunc func(context.Context, auth.Claims, statement.StatementParams) (dto.ProblemDetailResponse, error)

func (f httpStatementFunc) Execute(c context.Context, a auth.Claims, p statement.StatementParams) (dto.ProblemDetailResponse, error) {
	return f(c, a, p)
}

func serveContestStatement(h *ContestStatementHandler, claims *auth.Claims, contest, id, query string, ctx context.Context) *httptest.ResponseRecorder {
	router := gin.New()
	if claims != nil {
		router.Use(func(c *gin.Context) { auth.SetClaims(c, *claims) })
	}
	router.GET("/contests/:contest_id/problems/:problem_id", h.Handle)
	req := httptest.NewRequest("GET", "/contests/"+contest+"/problems/"+id+query, nil).WithContext(ctx)
	req.Header.Set("X-User-ID", httpStatementClaims.UserID)
	req.Header.Set("X-User-Username", httpStatementClaims.Username)
	req.Header.Set("X-User-Role", "admin")
	req.Header.Set("Authorization", "Bearer unverified-browser-token")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}
func checkStatementEnvelope(t *testing.T, r *httptest.ResponseRecorder, httpStatus, code int) map[string]json.RawMessage {
	t.Helper()
	if r.Code != httpStatus || r.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status/cache = %d %q: %s", r.Code, r.Header().Get("Cache-Control"), r.Body.String())
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(r.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	var gotCode int
	if err := json.Unmarshal(envelope["code"], &gotCode); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := json.Unmarshal(envelope["status"], &status); err != nil {
		t.Fatal(err)
	}
	wantStatus := "error"
	if httpStatus == 200 {
		wantStatus = "success"
	}
	if gotCode != code || status != wantStatus {
		t.Fatalf("wrong envelope: %s", r.Body.String())
	}
	if _, ok := envelope["msg"]; !ok {
		t.Fatal("existing msg envelope field missing")
	}
	if httpStatus != 200 {
		if _, ok := envelope["data"]; ok {
			t.Fatalf("error leaked data: %s", r.Body.String())
		}
	}
	return envelope
}

func TestContestStatementHTTPCanonicalIdentityLosslessAndUntrustedQuery(t *testing.T) {
	for _, id := range []int64{1, 9007199254740993, 9223372036854775807} {
		t.Run(strconv.FormatInt(id, 10), func(t *testing.T) {
			calls := 0
			h := NewContestStatementHandler(httpStatementFunc(func(_ context.Context, c auth.Claims, p statement.StatementParams) (dto.ProblemDetailResponse, error) {
				calls++
				if c != httpStatementClaims || p.ContestID != httpStatementContest || p.ProblemID != id {
					t.Fatalf("URL/claims replaced by untrusted query: %+v %+v", c, p)
				}
				return dto.ProblemDetailResponse{ProblemResponse: dto.ProblemResponse{ID: p.ProblemID, Title: "Public statement", Examples: []dto.ProblemExampleDTO{{Input: "2 3", ExpectedOutput: "5"}}}}, nil
			}))
			query := "?user_id=foreign&username=foreign&contest_id=foreign&problem_id=2&now=1900-01-01&starts_at=1900-01-01&registered=true&schedule_revision=1&policy=public"
			r := serveContestStatement(h, &httpStatementClaims, httpStatementContest, strconv.FormatInt(id, 10), query, context.Background())
			envelope := checkStatementEnvelope(t, r, 200, response.CodeSuccess)
			var data struct {
				ID       json.Number             `json:"id"`
				Examples []dto.ProblemExampleDTO `json:"examples"`
			}
			if err := json.Unmarshal(envelope["data"], &data); err != nil {
				t.Fatal(err)
			}
			if data.ID.String() != strconv.FormatInt(id, 10) || len(data.Examples) != 1 || data.Examples[0].ExpectedOutput != "5" || calls != 1 {
				t.Fatalf("lossy DTO/envelope: %s", r.Body.String())
			}
			if !strings.Contains(r.Body.String(), `"expected_output":"5"`) {
				t.Fatal("public expected_output missing")
			}
		})
	}
}

func TestContestStatementHTTPRejectsNonCanonicalIdentity(t *testing.T) {
	for _, id := range []string{"0", "-1", "+1", "01", "1.0", "1e3", "9223372036854775808", "abc"} {
		t.Run(id, func(t *testing.T) {
			h := NewContestStatementHandler(httpStatementFunc(func(context.Context, auth.Claims, statement.StatementParams) (dto.ProblemDetailResponse, error) {
				t.Fatal("invalid URL reached application")
				return dto.ProblemDetailResponse{}, nil
			}))
			checkStatementEnvelope(t, serveContestStatement(h, &httpStatementClaims, httpStatementContest, id, "", context.Background()), 400, response.CodeBadRequest)
		})
	}
	h := NewContestStatementHandler(httpStatementFunc(func(context.Context, auth.Claims, statement.StatementParams) (dto.ProblemDetailResponse, error) {
		t.Fatal("invalid contest reached application")
		return dto.ProblemDetailResponse{}, nil
	}))
	checkStatementEnvelope(t, serveContestStatement(h, &httpStatementClaims, "not-a-uuid", "1", "", context.Background()), 400, response.CodeBadRequest)
}

func TestContestStatementHTTPRequiresVerifiedClaimsDespiteRawHeaders(t *testing.T) {
	h := NewContestStatementHandler(httpStatementFunc(func(context.Context, auth.Claims, statement.StatementParams) (dto.ProblemDetailResponse, error) {
		t.Fatal("raw headers established identity")
		return dto.ProblemDetailResponse{}, nil
	}))
	checkStatementEnvelope(t, serveContestStatement(h, nil, httpStatementContest, "1", "?user_id="+httpStatementClaims.UserID, context.Background()), 401, response.CodeUnauthorized)
}

func TestContestStatementHTTPUnavailableAndSanitizedErrors(t *testing.T) {
	for _, tc := range []struct {
		name         string
		err          error
		status, code int
	}{
		{"denied", domain.ErrPermissionDenied, 403, response.CodeForbidden},
		{"missing", domain.ErrProblemNotFound, 404, response.CodeNotFound},
		{"stale", reservation.ErrConflict, 409, response.CodeConflict},
		{"unavailable", reservation.ErrStatementUnavailable, 503, response.CodeServiceUnavailable},
		{"unexpected", errors.New("OFFICIAL_PRIVATE_SENTINEL"), 500, response.CodeInternalServer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewContestStatementHandler(httpStatementFunc(func(context.Context, auth.Claims, statement.StatementParams) (dto.ProblemDetailResponse, error) {
				return dto.ProblemDetailResponse{ProblemResponse: dto.ProblemResponse{Title: "OFFICIAL_PRIVATE_SENTINEL"}}, tc.err
			}))
			r := serveContestStatement(h, &httpStatementClaims, httpStatementContest, "1", "", context.Background())
			checkStatementEnvelope(t, r, tc.status, tc.code)
			if strings.Contains(r.Body.String(), "OFFICIAL_PRIVATE_SENTINEL") {
				t.Fatalf("private error/result leaked: %s", r.Body.String())
			}
		})
	}
	for _, h := range []*ContestStatementHandler{nil, NewContestStatementHandler(nil)} {
		checkStatementEnvelope(t, serveContestStatement(h, &httpStatementClaims, httpStatementContest, "1", "", context.Background()), 503, response.CodeServiceUnavailable)
	}
}

func TestContestStatementHTTPCanceledRequestDoesNotPublishSuccess(t *testing.T) {
	for _, phase := range []string{"before", "after_ignoring_usecase"} {
		t.Run(phase, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if phase == "before" {
				cancel()
			}
			h := NewContestStatementHandler(httpStatementFunc(func(c context.Context, _ auth.Claims, _ statement.StatementParams) (dto.ProblemDetailResponse, error) {
				if c != ctx {
					t.Fatal("request context replaced")
				}
				cancel()
				return dto.ProblemDetailResponse{ProblemResponse: dto.ProblemResponse{Title: "OFFICIAL_PRIVATE_SENTINEL"}}, nil
			}))
			r := serveContestStatement(h, &httpStatementClaims, httpStatementContest, "1", "", ctx)
			if r.Code == 200 || r.Header().Get("Cache-Control") != "no-store" || strings.Contains(r.Body.String(), "OFFICIAL_PRIVATE_SENTINEL") {
				t.Fatalf("canceled success: %d %s", r.Code, r.Body.String())
			}
		})
	}
}
