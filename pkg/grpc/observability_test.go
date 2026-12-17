package grpc

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go-judge-system/pkg/config"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/requestctx"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const testID = "15280576-2b3c-4d5e-8f90-123456789abc"

type observation struct {
	id, source string
	md         metadata.MD
	deadline   time.Time
}
type healthFixture struct {
	grpc_health_v1.UnimplementedHealthServer
	seen chan observation
}

func (h *healthFixture) capture(ctx context.Context) {
	id, source := requestctx.Correlation(ctx)
	md, _ := metadata.FromIncomingContext(ctx)
	deadline, _ := ctx.Deadline()
	h.seen <- observation{id, source, md.Copy(), deadline}
}
func (h *healthFixture) Check(ctx context.Context, req *grpc_health_v1.HealthCheckRequest) (*grpc_health_v1.HealthCheckResponse, error) {
	h.capture(ctx)
	if req.Service == "platform" {
		return nil, status.Error(codes.Internal, "SHORT_RPC_SECRET")
	}
	if req.Service == "reject" {
		return nil, status.Error(codes.PermissionDenied, "SHORT_RPC_SECRET")
	}
	if req.Service == "wait" {
		<-ctx.Done()
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	return &grpc_health_v1.HealthCheckResponse{}, nil
}
func (h *healthFixture) Watch(req *grpc_health_v1.HealthCheckRequest, stream grpc_health_v1.Health_WatchServer) error {
	h.capture(stream.Context())
	if err := stream.Send(&grpc_health_v1.HealthCheckResponse{}); err != nil {
		return err
	}
	if req.Service == "wait" {
		<-stream.Context().Done()
		return status.FromContextError(stream.Context().Err()).Err()
	}
	if req.Service == "reject" {
		return status.Error(codes.PermissionDenied, "SHORT_RPC_SECRET")
	}
	return nil
}
func transportFixture(t *testing.T, observeClient bool, registries ...*metrics.Registry) (grpc_health_v1.HealthClient, *healthFixture, func() []map[string]any) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "rpc.jsonl")
	log := logger.NewLogger(config.LoggerConfig{Filename: file, MaxSize: 1, Service: "auth-service", Environment: "local", Version: "dev"}, "release")
	listener := bufconn.Listen(1 << 20)
	fixture := &healthFixture{seen: make(chan observation, 32)}
	// The chained successor must receive our context while preserving its own auth decision.
	auth := func(ctx context.Context, req any, info *googlegrpc.UnaryServerInfo, handler googlegrpc.UnaryHandler) (any, error) {
		if id, _ := requestctx.Correlation(ctx); !requestctx.ValidCorrelation(id) {
			t.Error("successor lost correlation")
		}
		return handler(ctx, req)
	}
	server := NewServer(WithUnaryServerInterceptor(UnaryServerObservability(log, "auth-service", registries...), auth), WithStreamServerInterceptor(StreamServerObservability(log, "auth-service", registries...)))
	grpc_health_v1.RegisterHealthServer(server, fixture)
	go server.Serve(listener)
	options := []ClientOption{WithInsecureTransport(), WithDialOption(googlegrpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))}
	if observeClient {
		options = append(options, WithUnaryClientInterceptor(UnaryClientObservability(log, "auth-service", registries...)), WithStreamClientInterceptor(StreamClientObservability(log, "auth-service", registries...)))
	}
	conn, err := NewClientConn("passthrough:///fixture", options...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(); server.Stop(); listener.Close(); log.Sync() })
	read := func() []map[string]any {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "SHORT_RPC_SECRET") {
			t.Fatal("raw RPC error leaked")
		}
		var records []map[string]any
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var record map[string]any
			if err := json.Unmarshal([]byte(line), &record); err != nil {
				t.Fatal(err)
			}
			records = append(records, record)
		}
		return records
	}
	return grpc_health_v1.NewHealthClient(conn), fixture, read
}

func TestUnaryCorrelationMetadataAndCompletion(t *testing.T) {
	client, fixture, read := transportFixture(t, true)
	md := metadata.Pairs("authorization", "fixture-auth", "other", "a", "other", "b", "x-request-id", "spoof", "x-request-id", "duplicate")
	ctx, cancel := context.WithTimeout(requestctx.WithCorrelation(metadata.NewOutgoingContext(context.Background(), md), testID, "gateway"), 3*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	for _, service := range []string{"ok", "reject"} {
		_, err := client.Check(ctx, &grpc_health_v1.HealthCheckRequest{Service: service})
		if service == "ok" && err != nil || service == "reject" && status.Code(err) != codes.PermissionDenied {
			t.Fatalf("outcome: %v", err)
		}
		seen := <-fixture.seen
		if seen.id != testID || seen.source != "propagated" || len(seen.md.Get("x-request-id")) != 1 || seen.md.Get("authorization")[0] != "fixture-auth" || strings.Join(seen.md.Get("other"), ",") != "a,b" || seen.deadline.IsZero() || seen.deadline.Sub(deadline) > 10*time.Millisecond {
			t.Fatalf("metadata/deadline changed: %+v", seen)
		}
	}
	if len(md.Get("x-request-id")) != 2 {
		t.Fatal("caller metadata mutated")
	}
	rows := read()
	if len(rows) != 4 {
		t.Fatalf("records %d", len(rows))
	}
	for _, row := range rows {
		if row["correlation_id"] != testID || row["rpc_method"] != "unknown" || row["destination_service"] != "auth-service" || row["duration_ms"].(float64) < 0 {
			t.Fatalf("bad completion: %v", row)
		}
	}
	if rows[2]["grpc_code"] != "PermissionDenied" || rows[3]["grpc_code"] != "PermissionDenied" || rows[3]["outcome"] != "rejected" {
		t.Fatalf("wrong rejected status: %v", rows)
	}
}
func TestIncomingCorrelationEdgeCases(t *testing.T) {
	client, fixture, _ := transportFixture(t, false)
	for _, values := range [][]string{nil, {testID}, {"bad"}, {strings.Repeat("x", 4096)}, {testID, testID}, {strings.ToUpper(testID)}, {testID + "," + testID}} {
		md := metadata.MD{"x-request-id": values}
		_, err := client.Check(metadata.NewOutgoingContext(context.Background(), md), &grpc_health_v1.HealthCheckRequest{})
		if err != nil {
			t.Fatal(err)
		}
		seen := <-fixture.seen
		if !requestctx.ValidCorrelation(seen.id) {
			t.Fatalf("invalid: %+v", seen)
		}
		if len(values) == 1 && values[0] == testID {
			if seen.id != testID || seen.source != "propagated" {
				t.Fatal(seen)
			}
		} else if seen.source != "internal_generated" {
			t.Fatal(seen)
		}
	}
}
func TestUnaryDeadlineAndCancellation(t *testing.T) {
	client, fixture, read := transportFixture(t, true)
	ctx, cancel := context.WithTimeout(requestctx.WithCorrelation(context.Background(), testID, "gateway"), 100*time.Millisecond)
	defer cancel()
	_, err := client.Check(ctx, &grpc_health_v1.HealthCheckRequest{Service: "wait"})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatal(err)
	}
	<-fixture.seen
	rows := awaitRPCRecords(t, read, 2)
	if len(rows) != 2 {
		t.Fatalf("records: %v", rows)
	}
	for _, row := range rows {
		if row["grpc_code"] != "DeadlineExceeded" && !(row["rpc_direction"] == "server" && row["grpc_code"] == "Canceled") {
			t.Fatal(row)
		}
	}
}
func TestStreamCorrelationCompletionAndCancellation(t *testing.T) {
	for _, service := range []string{"ok", "reject", "wait"} {
		t.Run(service, func(t *testing.T) {
			client, fixture, read := transportFixture(t, true)
			ctx, cancel := context.WithCancel(requestctx.WithCorrelation(metadata.NewOutgoingContext(context.Background(), metadata.Pairs("other", "kept")), testID, "gateway"))
			defer cancel()
			stream, err := client.Watch(ctx, &grpc_health_v1.HealthCheckRequest{Service: service})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = stream.Recv(); err != nil {
				t.Fatal(err)
			}
			seen := <-fixture.seen
			if seen.id != testID || seen.md.Get("other")[0] != "kept" {
				t.Fatal(seen)
			}
			if service == "wait" {
				cancel()
			}
			_, err = stream.Recv()
			expected := codes.OK
			if service == "ok" && err != io.EOF {
				t.Fatal(err)
			}
			if service == "reject" {
				expected = codes.PermissionDenied
			}
			if service == "wait" {
				expected = codes.Canceled
			}
			if service != "ok" && status.Code(err) != expected {
				t.Fatal(err)
			}
			// Repeated terminal reads must never emit extra completions.
			stream.Recv()
			rows := awaitRPCRecords(t, read, 2)
			if len(rows) != 2 {
				t.Fatalf("completion count: %v", rows)
			}
			for _, row := range rows {
				if row["correlation_id"] != testID || row["grpc_code"] != expected.String() {
					t.Fatal(row)
				}
			}
		})
	}
}

func TestRPCBoundsAndSingleResponseStream(t *testing.T) {
	if boundedMethod("/user-controlled/method") != "unknown" || boundedDestination("user-controlled") != "unknown" || boundedMethod("/pb.Executor/Exec") == "unknown" {
		t.Fatal("unbounded RPC category")
	}
	var mu sync.Mutex
	count := 0
	stream := observedClientStream{ClientStream: fakeSingleStream{}, singleResponse: true, completion: &streamCompletion{finish: func(err error) {
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			t.Error(err)
		}
		count++
	}}}
	if err := stream.RecvMsg(nil); err != nil || count != 1 {
		t.Fatal("single response not completed")
	}
}

type fakeSingleStream struct{ googlegrpc.ClientStream }

func (fakeSingleStream) RecvMsg(any) error { return nil }

func TestRPCPlatformCompletionsRemainUnsampled(t *testing.T) {
	client, fixture, read := transportFixture(t, true)
	ctx := requestctx.WithCorrelation(context.Background(), testID, "gateway")
	for i := 0; i < 12; i++ {
		_, err := client.Check(ctx, &grpc_health_v1.HealthCheckRequest{Service: "platform"})
		if status.Code(err) != codes.Internal {
			t.Fatal(err)
		}
		<-fixture.seen
	}
	rows := read()
	if len(rows) != 24 {
		t.Fatalf("sampled completions: %d", len(rows))
	}
	for _, row := range rows {
		if row["level"] != "error" || row["outcome"] != "platform_failure" || row["grpc_code"] != "Internal" {
			t.Fatal(row)
		}
	}
}

func awaitRPCRecords(t *testing.T, read func() []map[string]any, expected int) []map[string]any {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		rows := read()
		if len(rows) >= expected {
			return rows
		}
		if time.Now().After(deadline) {
			t.Fatalf("RPC completions: got %d, expected %d", len(rows), expected)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestActualUnaryAndStreamMetricCounts(t *testing.T) {
	registry := metrics.New("auth-service")
	client, fixture, _ := transportFixture(t, true, registry)
	ctx := requestctx.WithCorrelation(context.Background(), testID, "gateway")
	for _, kind := range []string{"ok", "reject"} {
		client.Check(ctx, &grpc_health_v1.HealthCheckRequest{Service: kind})
		<-fixture.seen
	}
	stream, err := client.Watch(ctx, &grpc_health_v1.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatal(err)
	}
	<-fixture.seen
	if _, err := stream.Recv(); err != io.EOF {
		t.Fatal(err)
	}
	counts := map[string]float64{}
	histograms := map[string]uint64{}
	families, err := registry.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		for _, sample := range family.Metric {
			direction := ""
			for _, label := range sample.Label {
				if label.GetName() == "rpc_direction" {
					direction = label.GetValue()
				}
			}
			switch family.GetName() {
			case "astra_grpc_requests_total":
				counts[direction] += sample.GetCounter().GetValue()
			case "astra_grpc_request_duration_seconds":
				histograms[direction] += sample.GetHistogram().GetSampleCount()
			case "astra_grpc_in_flight":
				if sample.GetGauge().GetValue() != 0 {
					t.Fatal("RPC gauge leaked")
				}
			}
		}
	}
	if counts["client"] != 3 || counts["server"] != 3 || histograms["client"] != 3 || histograms["server"] != 3 {
		t.Fatal(counts, histograms)
	}
}
