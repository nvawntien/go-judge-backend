package grpc

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go-judge-system/pkg/config"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestAuthoritativeTerminalStatusSurvivesCancellation(t *testing.T) {
	for _, code := range []codes.Code{codes.Internal, codes.Unavailable, codes.DataLoss} {
		t.Run(code.String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "rpc.jsonl")
			log := logger.NewLogger(config.LoggerConfig{Filename: path}, "release")
			ctx, cancel := context.WithCancel(context.Background())
			if code == codes.Internal {
				cancel()
			}
			terminal := status.Error(code, "SHORT_TERMINAL_SENTINEL")
			registry := metrics.New("judge-worker")
			returned := UnaryClientObservability(log, "executor", registry)(ctx, "/pb.Executor/Exec", nil, nil, nil, func(context.Context, string, any, any, *googlegrpc.ClientConn, ...googlegrpc.CallOption) error {
				cancel()
				return terminal
			})
			assertTerminalMetric(t, registry, code.String(), true)
			if returned != terminal {
				t.Fatal("terminal error changed")
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var row map[string]any
			if err := json.Unmarshal(data, &row); err != nil {
				t.Fatal(err)
			}
			if row["grpc_code"] != code.String() || row["level"] != "error" || row["outcome"] != "platform_failure" {
				t.Fatalf("terminal failure downgraded: %v", row)
			}
		})
	}
}

type terminalRaceStream struct {
	googlegrpc.ClientStream
	entered, release chan struct{}
	terminal         error
}

func (s *terminalRaceStream) RecvMsg(any) error { close(s.entered); <-s.release; return s.terminal }

func TestStreamTerminalReadWinsConcurrentCancellation(t *testing.T) {
	for _, terminal := range []error{status.Error(codes.Internal, "SHORT_TERMINAL_SENTINEL"), status.Error(codes.Unavailable, "SHORT_TERMINAL_SENTINEL"), io.EOF} {
		t.Run(status.Code(terminal).String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "stream.jsonl")
			log := logger.NewLogger(config.LoggerConfig{Filename: path}, "release")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			peer := &terminalRaceStream{entered: make(chan struct{}), release: make(chan struct{}), terminal: terminal}
			registry := metrics.New("judge-worker")
			stream, err := StreamClientObservability(log, "executor", registry)(ctx, &googlegrpc.StreamDesc{ServerStreams: true}, nil, "/pb.Executor/ExecStream", func(context.Context, *googlegrpc.StreamDesc, *googlegrpc.ClientConn, string, ...googlegrpc.CallOption) (googlegrpc.ClientStream, error) {
				return peer, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			received := make(chan error, 1)
			go func() { received <- stream.RecvMsg(nil) }()
			<-peer.entered
			cancel()
			// Force the cancellation observer to run while a terminal read is active.
			time.Sleep(20 * time.Millisecond)
			close(peer.release)
			if got := <-received; got != terminal {
				t.Fatal("stream result changed")
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var row map[string]any
			if err := json.Unmarshal(data, &row); err != nil {
				t.Fatal("missing/duplicate completion", err)
			}
			expected := status.Code(terminal)
			level := "error"
			if terminal == io.EOF {
				expected = codes.OK
				level = "info"
			}
			assertTerminalMetric(t, registry, expected.String(), level == "error")
			if row["grpc_code"] != expected.String() || row["level"] != level {
				t.Fatalf("terminal read lost: %v", row)
			}
		})
	}
}

func TestCallerTerminalClassifications(t *testing.T) {
	for _, kind := range []string{"cancelled", "deadline", "success", "remote_deadline"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "terminal.jsonl")
			log := logger.NewLogger(config.LoggerConfig{Filename: path}, "release")
			ctx := context.Background()
			var terminal error
			expected, level, outcome := codes.OK, "info", "success"
			switch kind {
			case "cancelled":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
				terminal = context.Canceled
				expected, outcome = codes.Canceled, "cancelled"
			case "deadline":
				expired, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer cancel()
				ctx = expired
				terminal = context.DeadlineExceeded
				expected, outcome = codes.DeadlineExceeded, "cancelled"
			case "remote_deadline":
				terminal = status.Error(codes.DeadlineExceeded, "SHORT_TERMINAL_SENTINEL")
				expected, level, outcome = codes.DeadlineExceeded, "error", "platform_failure"
			}
			rpcCompletion(ctx, log, "/pb.Executor/Exec", "client", "executor", time.Now(), terminal)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var row map[string]any
			if err := json.Unmarshal(data, &row); err != nil {
				t.Fatal(err)
			}
			if row["grpc_code"] != expected.String() || row["level"] != level || row["outcome"] != outcome {
				t.Fatal(row)
			}
		})
	}
}

func assertTerminalMetric(t *testing.T, registry *metrics.Registry, code string, failure bool) {
	t.Helper()
	families, err := registry.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var calls, failures float64
	for _, f := range families {
		for _, m := range f.Metric {
			switch f.GetName() {
			case "astra_grpc_requests_total":
				calls += m.GetCounter().GetValue()
				for _, label := range m.Label {
					if label.GetName() == "grpc_code" && label.GetValue() != code {
						t.Fatalf("wrong terminal metric %v", label)
					}
				}
			case "astra_grpc_in_flight":
				if m.GetGauge().GetValue() != 0 {
					t.Fatal("terminal gauge leaked")
				}
			case "astra_platform_failures_total":
				failures += m.GetCounter().GetValue()
			}
		}
	}
	wantFailure := float64(0)
	if failure {
		wantFailure = 1
	}
	if calls != 1 || failures != wantFailure {
		t.Fatalf("calls=%v failures=%v", calls, failures)
	}
}

type panicOperationStream struct{ googlegrpc.ClientStream }

func (*panicOperationStream) RecvMsg(any) error            { panic("SHORT_STREAM_SENTINEL") }
func (*panicOperationStream) SendMsg(any) error            { panic("SHORT_STREAM_SENTINEL") }
func (*panicOperationStream) Header() (metadata.MD, error) { panic("SHORT_STREAM_SENTINEL") }
func TestClientStreamPanicBalancesMetricsAndPreservesPanic(t *testing.T) {
	for _, operation := range []string{"recv", "send", "header"} {
		t.Run(operation, func(t *testing.T) {
			registry := metrics.New("judge-worker")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stream, err := StreamClientObservability(zap.NewNop(), "executor", registry)(ctx, &googlegrpc.StreamDesc{ServerStreams: true}, nil, "/pb.Executor/ExecStream", func(context.Context, *googlegrpc.StreamDesc, *googlegrpc.ClientConn, string, ...googlegrpc.CallOption) (googlegrpc.ClientStream, error) {
				return &panicOperationStream{}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			observed := false
			func() {
				defer func() {
					if value := recover(); value != "SHORT_STREAM_SENTINEL" {
						t.Fatalf("panic changed: %v", value)
					} else {
						observed = true
					}
				}()
				switch operation {
				case "recv":
					stream.RecvMsg(nil)
				case "send":
					stream.SendMsg(nil)
				case "header":
					stream.Header()
				}
			}()
			if !observed {
				t.Fatal("panic swallowed")
			}
			assertTerminalMetric(t, registry, "Unknown", true)
		})
	}
}
