package postgres_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/middleware"
	pb "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/pkg/rbac"
	grpcadapter "go-judge-system/services/problem/internal/adapter/inbound/grpc"
	rpchandler "go-judge-system/services/problem/internal/adapter/inbound/grpc/handler"
	rpcproblem "go-judge-system/services/problem/internal/adapter/inbound/grpc/handler/problem"
	adminhandler "go-judge-system/services/problem/internal/adapter/inbound/http/handler/admin/problem"
	packagehandler "go-judge-system/services/problem/internal/adapter/inbound/http/handler/admin/testcase"
	userhandler "go-judge-system/services/problem/internal/adapter/inbound/http/handler/user/problem"
	cacheadapter "go-judge-system/services/problem/internal/adapter/outbound/cache"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/application/port/outbound"
	admin "go-judge-system/services/problem/internal/application/usecase/admin/problem"
	testcase "go-judge-system/services/problem/internal/application/usecase/admin/testcase"
	metadata "go-judge-system/services/problem/internal/application/usecase/problem"
	user "go-judge-system/services/problem/internal/application/usecase/user/problem"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

func testContentTrackTransports(t *testing.T, db *gorm.DB, repo outbound.ProblemRepository, tags outbound.TagRepository) {
	ctx := context.Background()
	requireMutation(t, db.Exec("INSERT INTO test_cases(problem_id,zip_object_key,test_count,version) VALUES(26,'synthetic/private.zip',1,1)").Error)
	addr := os.Getenv("ASTRACODE_CONTENT_TRACK_REDIS_ADDR")
	if addr == "" {
		t.Fatal("dedicated disposable Redis required; suite must not skip")
	}
	redisClient := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = redisClient.Close() })
	requireMutation(t, redisClient.Ping(ctx).Err())
	sessions := auth.NewRedisLogoutAllIATStore(redisClient, config.JWTConfig{RefreshTTL: time.Hour})
	router := gin.New()
	guard := middleware.NewAuthMiddleware(sessions)
	router.GET("/api/v1/problems", userhandler.NewListProblemsHandler(user.NewListProblemsUseCase(repo)).Handle)
	router.GET("/api/v1/problems/:slug", userhandler.NewGetProblemHandler(user.NewGetProblemUseCase(repo)).Handle)
	router.GET("/api/v1/me/problems", guard, middleware.RequireRole(rbac.RoleUser), userhandler.NewListProblemsHandler(user.NewListProblemsUseCase(repo)).HandlePersonal)
	router.GET("/api/v1/my/problems", guard, userhandler.NewListMyProblemsHandler(user.NewListMyProblemsUseCase(repo)).Handle)
	router.GET("/api/v1/admin/problems", guard, middleware.RequireRole(rbac.RoleModerator), adminhandler.NewListProblemsHandler(admin.NewListProblemsUseCase(repo)).Handle)
	router.GET("/api/v1/admin/problems/:problem_id", guard, adminhandler.NewGetProblemHandler(admin.NewGetProblemUseCase(repo, postgres.NewTestCaseRepository(db))).Handle)
	router.POST("/api/v1/admin/problems", guard, adminhandler.NewCreateProblemHandler(admin.NewCreateProblemUseCase(repo, tags)).Handle)
	router.PUT("/api/v1/admin/problems/:problem_id", guard, adminhandler.NewUpdateProblemHandler(admin.NewUpdateProblemUseCase(repo, tags)).Handle)
	router.DELETE("/api/v1/admin/problems/:problem_id", guard, adminhandler.NewDeleteProblemHandler(admin.NewDeleteProblemUseCase(repo)).Handle)
	router.PATCH("/api/v1/admin/problems/:problem_id/publish", guard, adminhandler.NewPublishProblemHandler(admin.NewPublishProblemUseCase(repo)).Handle)
	router.PATCH("/api/v1/admin/problems/:problem_id/hidden", guard, adminhandler.NewHiddenProblemHandler(admin.NewHiddenProblemUseCase(repo)).Handle)
	router.GET("/api/v1/admin/problems/:problem_id/testcases", guard, packagehandler.NewGetTestCaseHandler(testcase.NewGetTestCaseUseCase(repo, postgres.NewTestCaseRepository(db))).Handle)
	server := httptest.NewServer(router)
	defer server.Close()
	request := func(t *testing.T, method, path, body, actor, role string, want int) string {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		requireMutation(t, err)
		req.Header.Set("Content-Type", "application/json")
		if actor != "" {
			req.Header.Set("X-User-ID", actor)
			req.Header.Set("X-Role", role)
			req.Header.Set("X-Token-Iat", "101")
		}
		// This private adapter fixture emulates verified gateway claims; it does not
		// assert public direct-service authentication. Envoy JWT tests run separately.
		response, err := server.Client().Do(req)
		requireMutation(t, err)
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		requireMutation(t, err)
		if response.StatusCode != want {
			t.Fatalf("%s %s role=%s got=%d body=%s want=%d", method, path, role, response.StatusCode, data, want)
		}
		if want >= 400 {
			var envelope struct {
				Code int             `json:"code"`
				Data json.RawMessage `json:"data"`
			}
			requireMutation(t, json.Unmarshal(data, &envelope))
			if len(envelope.Data) != 0 {
				t.Fatal("error disclosed data")
			}
		}
		return string(data)
	}
	t.Run("HTTP maps visibility syntax and conflict", func(t *testing.T) {
		requireMutation(t, db.Exec("UPDATE problems SET is_hidden=false WHERE id=26").Error)
		body := request(t, "GET", "/api/v1/problems?track=beyond-leetcode", "", "", "", 200)
		var result struct {
			Data dto.ListProblemsResponse `json:"data"`
		}
		requireMutation(t, json.Unmarshal([]byte(body), &result))
		if result.Data.Total != 1 || len(result.Data.Items) != 1 {
			t.Fatal("public teaser count")
		}
		item := result.Data.Items[0]
		if item.ID != 26 || item.Title == "" || item.Slug != "fixture-26" || item.Description != "" || item.InputFormat != "" || item.OutputFormat != "" || item.TimeLimit != 0 || item.MemoryLimit != 0 || item.AuthorID != "" || len(item.Tags)+len(item.Examples)+len(item.Hints)+len(item.Constraints) != 0 {
			t.Fatal("invalid premium teaser projection")
		}
		for _, tag := range []string{"graph", "unknown"} {
			filtered := request(t, "GET", "/api/v1/problems?track=beyond-leetcode&tag_slug="+tag, "", "", "", 200)
			requireMutation(t, json.Unmarshal([]byte(filtered), &result))
			if result.Data.Total != 0 || len(result.Data.Items) != 0 {
				t.Fatal("private tag predicate exposed membership")
			}
		}
		personal := "/api/v1/me/problems?track=beyond-leetcode&tag_slug=graph"
		request(t, "GET", personal, "", "", "", 401)
		var free, staff struct {
			Data dto.ListProblemsResponse `json:"data"`
		}
		requireMutation(t, json.Unmarshal([]byte(request(t, "GET", personal, "", trackOwner, "user", 200)), &free))
		if len(free.Data.Items) != 0 || free.Data.Total != 0 {
			t.Fatal("free user learned paid tag membership")
		}
		requireMutation(t, json.Unmarshal([]byte(request(t, "GET", personal, "", trackOther, "moderator", 200)), &staff))
		if staff.Data.Total != 1 || len(staff.Data.Items) != 1 {
			t.Fatal("expected one visible tagged exercise")
		}
		selected := staff.Data.Items[0]
		if selected.ID != 26 || len(selected.Tags) != 1 || selected.Tags[0].Slug != "graph" || selected.Description != "" || selected.AuthorID != "" {
			t.Fatal("unexpected private catalog projection")
		}
		request(t, "GET", "/api/v1/problems/fixture-26", "", "", "", 404)
		for _, query := range []string{"track=", "track=system-design", "track=dsa&track=dsa", "page=0", "limit=101", "difficulty=Easy"} {
			request(t, "GET", "/api/v1/problems?"+query, "", "", "", 400)
		}
		request(t, "GET", "/api/v1/admin/problems", "", "", "", 401)
		request(t, "GET", "/api/v1/admin/problems", "", trackOwner, "user", 403)
		for _, role := range []string{"user", "moderator", "admin"} {
			for _, actor := range []string{trackOwner, trackOther} {
				for _, value := range []string{`{}`, `{"track":"dsa","title":"Changed"}`, `{"track":"beyond-leetcode","title":"Changed"}`} {
					want := 403
					if role != "user" {
						want = 200
						if strings.Contains(value, `"track":"dsa"`) {
							want = 409
						}
					}
					request(t, "PUT", "/api/v1/admin/problems/26", value, actor, role, want)
				}
				request(t, "PUT", "/api/v1/admin/problems/26", `{"track":null}`, actor, role, 400)
				if role == "user" {
					request(t, "GET", "/api/v1/admin/problems/26", "", actor, role, 404)
				} else {
					request(t, "GET", "/api/v1/admin/problems/26", "", actor, role, 200)
				}
				if role == "user" {
					request(t, "DELETE", "/api/v1/admin/problems/26", "", actor, role, 403)
				}
			}
		}
		request(t, "PUT", "/api/v1/admin/problems/56", `{"track":"beyond-leetcode","title":"Changed"}`, trackOwner, "user", 409)
		request(t, "PUT", "/api/v1/admin/problems/56", `{"track":"beyond-leetcode"}`, trackOther, "user", 403)
		request(t, "PUT", "/api/v1/admin/problems/57", `{}`, trackOwner, "admin", 400)
		create := `{"title":"Fixture","description":"Synthetic fixture","input_format":"Input","output_format":"Output","difficulty":"easy","examples":[{"input":"1","expected_output":"1"}]}`
		request(t, "POST", "/api/v1/admin/problems", create, trackOwner, "user", 201)
		request(t, "POST", "/api/v1/admin/problems", strings.Replace(create, `"title":`, `"track":"beyond-leetcode","title":`, 1), trackOwner, "user", 403)
		request(t, "PATCH", "/api/v1/admin/problems/26/publish", "", trackOwner, "admin", 400) // inactive tag
		request(t, "PUT", "/api/v1/admin/problems/26", `{"tag_ids":[1]}`, trackOwner, "admin", 200)
		for _, action := range []string{"publish", "hidden"} {
			request(t, "PATCH", "/api/v1/admin/problems/26/"+action, "", trackOwner, "admin", 200)
		}
		request(t, "GET", "/api/v1/admin/problems/26/testcases", "", trackOwner, "user", 404)
		packageBody := request(t, "GET", "/api/v1/admin/problems/26/testcases", "", trackOwner, "admin", 200)
		if strings.Contains(packageBody, "zip") || strings.Contains(packageBody, "download") {
			t.Fatal("HTTP package read disclosed access")
		}
		request(t, "GET", "/api/v1/admin/problems/57", "", trackOwner, "admin", 404)
		request(t, "GET", "/api/v1/problems/fixture-26", "", trackOwner, "admin", 404)
		requireMutation(t, sessions.SetLogoutAllIAT(ctx, trackFormerStaff, 101))
		request(t, "GET", "/api/v1/admin/problems/26", "", trackFormerStaff, "admin", 401)
		requireMutation(t, sessions.SetLogoutAllIAT(ctx, trackFormerStaff, 100))
		request(t, "GET", "/api/v1/admin/problems/26", "", trackFormerStaff, "user", 404)
	})
	t.Run("RPC and real Redis warm cold corrupt namespace", func(t *testing.T) {
		canonicalCache := cacheadapter.NewSubmissionProblemCache(redisClient, zap.NewNop())
		uc := metadata.NewCachedGetProblemUseCase(postgres.NewSubmissionProblemRepository(db), canonicalCache, zap.NewNop())
		service := grpcadapter.NewProblemServer(nil, rpchandler.NewProblemHandler(rpcproblem.NewGetProblemHandler(uc)))
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		requireMutation(t, err)
		rpc := grpc.NewServer()
		pb.RegisterProblemServiceServer(rpc, service)
		go func() { _ = rpc.Serve(listener) }()
		defer rpc.Stop()
		conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
		requireMutation(t, err)
		defer conn.Close()
		client := pb.NewProblemServiceClient(conn)
		call := func(id int64, role string) (*pb.GetProblemResponse, error) {
			callCtx, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			return client.GetProblem(callCtx, &pb.GetProblemRequest{ProblemId: id, ActorUserId: trackOwner, ActorRole: role})
		}
		for _, role := range []string{"user", "moderator", "admin"} {
			for _, id := range []int64{1, 26, 57} {
				for n := 0; n < 2; n++ {
					got, err := call(id, role)
					if id == 1 {
						requireMutation(t, err)
						if got.Track != "dsa" {
							t.Fatal("missing canonical field 6")
						}
					} else if status.Code(err) != codes.NotFound {
						t.Fatalf("id=%d role=%s: %v", id, role, err)
					}
				}
			}
		}
		raw, err := redisClient.Get(ctx, "problem:submission:v2:1").Result()
		requireMutation(t, err)
		requireMutation(t, redisClient.Set(ctx, "problem:submission:v2:1", strings.Replace(raw, `"track":"dsa",`, "", 1), time.Minute).Err())
		got, err := call(1, "user")
		requireMutation(t, err)
		if got.Track != "dsa" {
			t.Fatal("missing-track reload failed")
		}
		requireMutation(t, redisClient.Set(ctx, "problem:submission:v1:26", strings.Replace(raw, `"id":1`, `"id":26`, 1), time.Minute).Err())
		if _, err := call(26, "admin"); status.Code(err) != codes.NotFound {
			t.Fatal("legacy cache authorized premium")
		}
		for _, value := range []string{"{", `{"track":null}`, `{"track":"system-design"}`} {
			requireMutation(t, redisClient.Set(ctx, "problem:submission:v2:1", value, time.Minute).Err())
			if _, err := call(1, "user"); err != nil {
				t.Fatal(err)
			}
		}
		// A fully formed warm premium entry still denies every role.
		requireMutation(t, canonicalCache.Set(ctx, outbound.SubmissionProblemMetadata{ID: 26, Track: contenttrack.BeyondLeetcode, Title: "Fixture", Slug: "fixture", TimeLimit: 1, MemoryLimit: 128, AuthorID: trackOwner}, time.Minute))
		for _, role := range []string{"user", "moderator", "admin"} {
			if _, err := call(26, role); status.Code(err) != codes.NotFound {
				t.Fatal(err)
			}
		}
	})
}
