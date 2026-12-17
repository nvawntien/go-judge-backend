package grpc

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	judgepb "github.com/criyle/go-judge/pb"
	"go-judge-system/pkg/config"
	sharedgrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/logger"
	"go-judge-system/workers/judge/internal/adapter/inbound/grpc/handler"
	"go-judge-system/workers/judge/internal/adapter/outbound/execute"
	judgeuc "go-judge-system/workers/judge/internal/application/usecase/judge"
	"google.golang.org/grpc/metadata"
)

// Invoked by Submission's cross-module integration test. The separate process
// respects Go internal-package boundaries and runs the actual Worker adapters.
func TestRunCodeCorrelationPeer(t *testing.T) {
	directory := os.Getenv("M014_CORRELATION_PEER_DIR")
	if directory == "" {
		t.Skip("paired peer is started by Submission TestRunCodeSynchronousCorrelation")
	}
	log := logger.NewLogger(config.LoggerConfig{Filename: filepath.Join(directory, "worker.jsonl"), MaxSize: 1, Service: "judge-worker", Environment: "local", Version: "dev", Level: "debug"}, "release")
	executorListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	executorServer := sharedgrpc.NewServer()
	judgepb.RegisterExecutorServer(executorServer, &correlationExecutor{directory: directory})
	go executorServer.Serve(executorListener)
	defer executorServer.Stop()
	conn, err := sharedgrpc.NewClientConn(executorListener.Addr().String(), sharedgrpc.WithInsecureTransport(), sharedgrpc.WithUnaryClientInterceptor(sharedgrpc.UnaryClientObservability(log, "executor")), sharedgrpc.WithStreamClientInterceptor(sharedgrpc.StreamClientObservability(log, "executor")))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	adapter := execute.NewGoJudgeClient(judgepb.NewExecutorClient(conn), log)
	defer adapter.Close()
	server := NewServer(config.ServerConfig{}, NewJudgeServer(handler.NewRunCodeHandler(judgeuc.NewRunCodeUseCase(adapter))), log)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go server.server.Serve(listener)
	defer server.Stop()
	// Publish readiness atomically so the polling peer never sees an empty file.
	pending := filepath.Join(directory, "address.pending")
	if err := os.WriteFile(pending, []byte(listener.Addr().String()), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(pending, filepath.Join(directory, "address")); err != nil {
		t.Fatal(err)
	}
	cutoff := time.After(40 * time.Second)
	for {
		select {
		case <-cutoff:
			t.Fatal("paired test timed out")
		default:
		}
		if _, err := os.Stat(filepath.Join(directory, "done")); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	log.Sync()
}

type correlationExecutor struct {
	judgepb.UnimplementedExecutorServer
	directory string
}

func (e *correlationExecutor) Exec(ctx context.Context, req *judgepb.Request) (*judgepb.Response, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	deadline, _ := ctx.Deadline()
	data, _ := json.Marshal(map[string]any{"correlation_id": md.Get("x-request-id"), "deadline": deadline, "command_count": len(req.Cmd)})
	if err := os.WriteFile(filepath.Join(e.directory, "executor.json"), data, 0600); err != nil {
		return nil, err
	}
	return &judgepb.Response{Results: []*judgepb.Response_Result{{Status: judgepb.Response_Result_Accepted, Files: map[string][]byte{"stdout": []byte("SHORT_RUN_OUTPUT_SECRET")}}}}, nil
}
