package container

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/contenttrack"
	sharedgrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/middleware"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/requestctx"
	userhandler "go-judge-system/services/submission/internal/adapter/inbound/http/handler/user"
	runner "go-judge-system/services/submission/internal/adapter/outbound/judge"
	"go-judge-system/services/submission/internal/application/dto"
	usecase "go-judge-system/services/submission/internal/application/usecase/user"
)

func TestRunCodeSynchronousCorrelation(t *testing.T) {
	const id = "15280576-2b3c-4d5e-8f90-123456789abc"
	dir := t.TempDir()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	// Go's internal visibility requires an owning-module peer process.
	// A cold race build can take longer than the peer readiness budget.
	// Build separately so only the running peer consumes that budget.
	worker := filepath.Join(root, "workers/judge")
	peer := filepath.Join(dir, "correlation.test")
	buildCtx, stopBuild := context.WithTimeout(context.Background(), 2*time.Minute)
	build := exec.CommandContext(buildCtx, "go", "test", "-race", "-c", "-o", peer, "./internal/adapter/inbound/grpc")
	build.Dir = worker
	diagnostics, err := build.CombinedOutput()
	stopBuild()
	if err != nil {
		t.Fatalf("compile Worker peer: %v\n%s", err, diagnostics)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, peer, "-test.count=1", "-test.run=^TestRunCodeCorrelationPeer$")
	cmd.Dir = filepath.Join(worker, "internal/adapter/inbound/grpc")
	cmd.Env = append(os.Environ(), "M014_CORRELATION_PEER_DIR="+dir)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.WriteFile(filepath.Join(dir, "done"), nil, 0600)
		if err := cmd.Wait(); err != nil {
			t.Errorf("Worker peer: %v\n%s", err, output.String())
		}
	})
	var address string
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		data, err := os.ReadFile(filepath.Join(dir, "address"))
		if err == nil {
			address = string(data)
			break
		}
	}
	if address == "" {
		t.Fatal("Worker peer not ready")
	}
	log := logger.NewLogger(config.LoggerConfig{Filename: filepath.Join(dir, "submission.jsonl"), MaxSize: 1, Service: "submission-service", Environment: "local", Version: "dev"}, "release")
	registry := metrics.New("submission-service")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := sharedgrpc.NewServer(sharedgrpc.WithUnaryServerInterceptor(sharedgrpc.UnaryServerObservability(log, "problem-service")))
	problemFixture := &correlatedProblem{seen: make(chan string, 1)}
	problemv1.RegisterProblemServiceServer(server, problemFixture)
	authv1.RegisterPublicUserServiceServer(server, &correlatedAuth{seen: make(chan string, 1)})
	go server.Serve(listener)
	defer server.Stop()
	problemConn, err := ProvideProblemClientConn(config.ProblemGRPCConfig{Address: listener.Addr().String()}, log, registry)
	if err != nil {
		t.Fatal(err)
	}
	defer problemConn.Close()
	judgeConn, err := ProvideJudgeClientConn(config.JudgeGRPCConfig{Address: address}, log, registry)
	if err != nil {
		t.Fatal(err)
	}
	defer judgeConn.Close()
	authConn, err := ProvideAuthClientConn(config.AuthGRPCConfig{Address: listener.Addr().String()}, log, registry)
	if err != nil {
		t.Fatal(err)
	}
	defer authConn.Close()
	correlatedCtx := requestctx.WithCorrelation(context.Background(), id, "gateway")
	if _, err := ProvideGRPCPublicUserResolver(ProvidePublicUserServiceClient(authConn), config.AuthGRPCConfig{Timeout: time.Second}).ResolvePublicUser(correlatedCtx, "fixture"); err != nil {
		t.Fatal(err)
	}
	uc := usecase.NewRunCodeUseCase(ProvideGRPCProblemReader(ProvideProblemServiceClient(problemConn), config.ProblemGRPCConfig{Timeout: time.Second}), runner.NewGRPCRunner(ProvideJudgeServiceClient(judgeConn)), dto.RunCodeLimits{})
	router := gin.New()
	router.Use(middleware.NewRequestMetadataMiddleware(), middleware.UnifiedLogger(log), middleware.Recovery(log))
	// Synthetic claims model the existing auth middleware; no diagnostics grant them.
	router.POST("/api/v1/run-code", func(c *gin.Context) { auth.SetClaims(c, auth.Claims{UserID: "fixture", Role: rbac.RoleUser}) }, userhandler.NewRunCodeHandler(uc).Handle)
	request := httptest.NewRequest("POST", "/api/v1/run-code", strings.NewReader(`{"problem_id":1,"language":"PYTHON","source_code":"SHORT_RUN_SOURCE_SECRET","testcases":[{"id":"case","kind":"custom","stdin":"SHORT_RUN_STDIN_SECRET"}]}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", id)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "completed") {
		t.Fatalf("run response %d %s", response.Code, response.Body)
	}
	if got := <-problemFixture.seen; got != id {
		t.Fatalf("Problem correlation %q", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "executor.json"))
	if err != nil {
		t.Fatal(err)
	}
	var executor map[string]any
	if err := json.Unmarshal(data, &executor); err != nil {
		t.Fatal(err)
	}
	if executor["correlation_id"].([]any)[0] != id || executor["command_count"] != float64(1) {
		t.Fatal(executor)
	}
	os.WriteFile(filepath.Join(dir, "done"), nil, 0600)
	// Await Worker completion logging, independently of test-process exit.
	time.Sleep(30 * time.Millisecond)
	events := map[string]bool{}
	for _, name := range []string{"submission.jsonl", "worker.jsonl"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "SHORT_RUN_") || strings.Contains(string(data), "attempt_id") || strings.Contains(string(data), "submission_id") {
			t.Fatalf("sensitive data or official attempt logged in %s", name)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var row map[string]any
			if err := json.Unmarshal([]byte(line), &row); err != nil {
				t.Fatal(err)
			}
			if row["correlation_id"] != id {
				t.Fatalf("lost correlation: %v", row)
			}
			if method, ok := row["rpc_method"].(string); ok {
				events[method+"/"+row["rpc_direction"].(string)] = true
			}
		}
	}
	for _, key := range []string{"/auth.v1.PublicUserService/ResolvePublicUser/client", "/problem.v1.ProblemService/GetProblem/client", "/judge.v1.JudgeService/RunCode/client", "/judge.v1.JudgeService/RunCode/server", "/pb.Executor/Exec/client"} {
		if !events[key] {
			t.Errorf("missing %s", key)
		}
	}
	// This constructed custom-run graph contains no repository/outbox/Kafka or
	// AttemptID generator. Its successful RPC contract has no official attempt.
}

type correlatedProblem struct {
	problemv1.UnimplementedProblemServiceServer
	seen chan string
}

func (p *correlatedProblem) GetProblem(ctx context.Context, req *problemv1.GetProblemRequest) (*problemv1.GetProblemResponse, error) {
	id, _ := requestctx.Correlation(ctx)
	p.seen <- id
	return &problemv1.GetProblemResponse{ProblemId: req.ProblemId, Title: "fixture", Slug: "fixture", Track: string(contenttrack.DSA)}, nil
}

type correlatedAuth struct {
	authv1.UnimplementedPublicUserServiceServer
	seen chan string
}

func (p *correlatedAuth) ResolvePublicUser(ctx context.Context, req *authv1.ResolvePublicUserRequest) (*authv1.ResolvePublicUserResponse, error) {
	return &authv1.ResolvePublicUserResponse{UserId: "fixture", Username: req.Username}, nil
}
