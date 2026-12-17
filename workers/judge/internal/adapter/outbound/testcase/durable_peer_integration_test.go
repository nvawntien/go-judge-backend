package testcase

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	judgepb "github.com/criyle/go-judge/pb"
	"go-judge-system/pkg/config"
	sharedgrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/kafka"
	"go-judge-system/pkg/logger"
	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/pkg/requestctx"
	kafkain "go-judge-system/workers/judge/internal/adapter/inbound/kafka"
	"go-judge-system/workers/judge/internal/adapter/outbound/execute"
	resultout "go-judge-system/workers/judge/internal/adapter/outbound/judge"
	metadataout "go-judge-system/workers/judge/internal/adapter/outbound/problem"
	judgeuc "go-judge-system/workers/judge/internal/application/usecase/judge"
	"google.golang.org/grpc/metadata"
)

// Paired with Submission's actual PostgreSQL/Kafka fixture. This peer uses real
// Worker loader, consumer, use case, gRPC adapters and result publisher.
func TestDurableCorrelationPeer(t *testing.T) {
	dir := os.Getenv("M014_DURABLE_PEER_DIR")
	broker := os.Getenv("M014_DURABLE_KAFKA")
	if dir == "" || broker == "" {
		t.Skip("requires paired disposable PostgreSQL/Kafka fixture")
	}
	log := logger.NewLogger(config.LoggerConfig{Filename: filepath.Join(dir, "worker.jsonl"), Service: "judge-worker", Environment: "local", Version: "dev", MaxSize: 2}, "release")
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for name, value := range map[string]string{"1.in": "SHORT_PRIVATE_INPUT_SENTINEL", "1.out": "SHORT_PRIVATE_OUTPUT_SENTINEL"} {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		file.Write([]byte(value))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(archive.Bytes()) }))
	defer source.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := sharedgrpc.NewServer(sharedgrpc.WithUnaryServerInterceptor(sharedgrpc.UnaryServerObservability(log, "problem-service")))
	problemv1.RegisterProblemServiceServer(server, &durableProblemPeer{url: source.URL, directory: dir})
	judgepb.RegisterExecutorServer(server, &durableExecutorPeer{directory: dir})
	go server.Serve(listener)
	defer server.Stop()
	connection, err := sharedgrpc.NewClientConn(listener.Addr().String(), sharedgrpc.WithInsecureTransport(), sharedgrpc.WithUnaryClientInterceptor(sharedgrpc.UnaryClientObservability(log, "problem-service")))
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	executorConn, err := sharedgrpc.NewClientConn(listener.Addr().String(), sharedgrpc.WithInsecureTransport(), sharedgrpc.WithUnaryClientInterceptor(sharedgrpc.UnaryClientObservability(log, "executor")))
	if err != nil {
		t.Fatal(err)
	}
	defer executorConn.Close()
	executor := execute.NewGoJudgeClient(judgepb.NewExecutorClient(executorConn), log)
	defer executor.Close()
	cfg := config.KafkaConfig{Brokers: broker, ConsumerGroup: "m014-worker", JobTopic: "judge.submission.jobs", ResultTopic: "judge.submission.results", DLTTopic: "judge.submission.jobs.dlt"}
	producer, err := kafka.NewSyncProducer(cfg, log)
	if err != nil {
		t.Fatal(err)
	}
	defer producer.Close()
	group, err := kafka.NewConsumerGroup(cfg, log)
	if err != nil {
		t.Fatal(err)
	}
	loader := NewOfficialLoader(log)
	loader.cacheBaseDir = filepath.Join(dir, "testcases")
	uc := judgeuc.NewProcessJudgeJobUseCase(executor, resultout.NewKafkaResultPublisher(producer, cfg, log), metadataout.NewGRPCMetadataReader(problemv1.NewProblemServiceClient(connection), time.Second, log), loader, log)
	consumer := kafkain.NewJudgeJobConsumer(group, cfg, uc, kafkain.NewDLTPublisher(producer, cfg, log), log)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- consumer.Run(ctx) }()
	select {
	case <-consumer.Ready():
	case err := <-done:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "done")); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := consumer.Close(); err != nil {
		t.Fatal(err)
	}
}

type durableProblemPeer struct {
	problemv1.UnimplementedProblemServiceServer
	url, directory string
}

func (p *durableProblemPeer) GetTestCase(ctx context.Context, req *problemv1.GetTestCaseRequest) (*problemv1.GetTestCaseResponse, error) {
	id, _ := requestctx.Correlation(ctx)
	data, _ := json.Marshal(map[string]string{"correlation_id": id})
	os.WriteFile(filepath.Join(p.directory, "metadata.json"), data, 0600)
	return &problemv1.GetTestCaseResponse{ZipDownloadUrl: p.url, TestCount: 1, Version: 1, TimeLimitMs: 1000, MemoryLimitKb: 262144}, nil
}

type durableExecutorPeer struct {
	judgepb.UnimplementedExecutorServer
	directory string
}

func (p *durableExecutorPeer) Exec(ctx context.Context, req *judgepb.Request) (*judgepb.Response, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	data, _ := json.Marshal(md.Get("x-request-id"))
	os.WriteFile(filepath.Join(p.directory, "executor.json"), data, 0600)
	return &judgepb.Response{Results: []*judgepb.Response_Result{{Status: judgepb.Response_Result_Accepted, Files: map[string][]byte{"stdout": []byte("SHORT_PRIVATE_OUTPUT_SENTINEL")}}}}, nil
}
