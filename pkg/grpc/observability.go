package grpc

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/requestctx"
	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const correlationHeader = "x-request-id"

func incomingContext(ctx context.Context) context.Context {
	md, _ := metadata.FromIncomingContext(ctx)
	return requestctx.FromTransport(ctx, md.Get(correlationHeader), "propagated")
}

func outgoingContext(ctx context.Context) context.Context {
	ctx = requestctx.EnsureCorrelation(ctx)
	id, _ := requestctx.Correlation(ctx)
	md, _ := metadata.FromOutgoingContext(ctx)
	md = md.Copy()
	md.Set(correlationHeader, id)
	return metadata.NewOutgoingContext(ctx, md)
}

// Only application-controlled names enter diagnostic fields. Neither the
// configured target address nor an arbitrary peer-supplied method is logged.
func boundedMethod(method string) string           { return metrics.RPCMethod(method) }
func boundedDestination(destination string) string { return metrics.Destination(destination) }
func processRegistry(registries []*metrics.Registry) *metrics.Registry {
	if len(registries) > 0 {
		return registries[0]
	}
	return nil
}

func rpcCompletion(ctx context.Context, log *zap.Logger, method, direction, destination string, start time.Time, err error) (string, string) {
	code := status.Code(err)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		code = status.Code(status.FromContextError(err).Err())
	}
	if code < codes.OK || code > codes.Unauthenticated {
		code = codes.Unknown
	}
	outcome, level := "success", zap.InfoLevel
	switch code {
	case codes.OK:
	case codes.Canceled:
		outcome = "cancelled"
	case codes.InvalidArgument, codes.NotFound, codes.AlreadyExists, codes.PermissionDenied, codes.Unauthenticated, codes.OutOfRange, codes.FailedPrecondition:
		outcome = "rejected"
	case codes.DeadlineExceeded:
		outcome, level = "platform_failure", zap.ErrorLevel
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			outcome, level = "cancelled", zap.InfoLevel
		}
	case codes.ResourceExhausted:
		outcome, level = "throttled", zap.WarnLevel
	default:
		outcome, level = "platform_failure", zap.ErrorLevel
	}
	logger.FromContext(ctx, log).Log(level, "RPC request completed",
		zap.String("event", "grpc.request.completed"), zap.String("rpc_method", boundedMethod(method)),
		zap.String("rpc_direction", direction), zap.String("destination_service", boundedDestination(destination)),
		zap.String("grpc_code", code.String()), zap.Float64("duration_ms", float64(time.Since(start))/float64(time.Millisecond)), zap.String("outcome", outcome))
	return code.String(), outcome
}

func UnaryClientObservability(log *zap.Logger, destination string, registries ...*metrics.Registry) googlegrpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *googlegrpc.ClientConn, invoker googlegrpc.UnaryInvoker, opts ...googlegrpc.CallOption) error {
		ctx = outgoingContext(ctx)
		done := processRegistry(registries).BeginRPC(method, "client", destination)
		defer done("Unknown", "platform_failure")
		start := time.Now()
		err := invoker(ctx, method, req, reply, cc, opts...)
		code, outcome := rpcCompletion(ctx, log, method, "client", destination, start, err)
		done(code, outcome)
		return err
	}
}
func UnaryServerObservability(log *zap.Logger, service string, registries ...*metrics.Registry) googlegrpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *googlegrpc.UnaryServerInfo, handler googlegrpc.UnaryHandler) (any, error) {
		ctx = incomingContext(ctx)
		done := processRegistry(registries).BeginRPC(info.FullMethod, "server", service)
		defer done("Unknown", "platform_failure")
		start := time.Now()
		reply, err := handler(ctx, req)
		code, outcome := rpcCompletion(ctx, log, info.FullMethod, "server", service, start, err)
		done(code, outcome)
		return reply, err
	}
}

type observedServerStream struct {
	googlegrpc.ServerStream
	ctx context.Context
}

func (s *observedServerStream) Context() context.Context { return s.ctx }
func StreamServerObservability(log *zap.Logger, service string, registries ...*metrics.Registry) googlegrpc.StreamServerInterceptor {
	return func(srv any, stream googlegrpc.ServerStream, info *googlegrpc.StreamServerInfo, handler googlegrpc.StreamHandler) error {
		ctx := incomingContext(stream.Context())
		done := processRegistry(registries).BeginRPC(info.FullMethod, "server", service)
		defer done("Unknown", "platform_failure")
		start := time.Now()
		err := handler(srv, &observedServerStream{stream, ctx})
		code, outcome := rpcCompletion(ctx, log, info.FullMethod, "server", service, start, err)
		done(code, outcome)
		return err
	}
}

type observedClientStream struct {
	googlegrpc.ClientStream
	completion     *streamCompletion
	singleResponse bool
}

func (s *observedClientStream) RecvMsg(m any) (err error) {
	s.completion.begin()
	terminal := true
	err = status.Error(codes.Unknown, "stream operation failed")
	// The defer also balances a transport panic without recovering or changing it.
	defer func() { s.completion.end(err, terminal) }()
	err = s.ClientStream.RecvMsg(m)
	terminal = err != nil || s.singleResponse
	return err
}

func (s *observedClientStream) Header() (md metadata.MD, err error) {
	s.completion.begin()
	terminal := true
	err = status.Error(codes.Unknown, "stream operation failed")
	defer func() { s.completion.end(err, terminal) }()
	md, err = s.ClientStream.Header()
	terminal = err != nil
	return md, err
}
func (s *observedClientStream) SendMsg(m any) (err error) {
	s.completion.begin()
	terminal := true
	err = status.Error(codes.Unknown, "stream operation failed")
	defer func() { s.completion.end(err, terminal) }()
	err = s.ClientStream.SendMsg(m)
	terminal = err != nil && err != io.EOF
	return err
}

// Cancellation is provisional while a transport call is returning a terminal
// result. Never serialize SendMsg with RecvMsg: bidirectional streams need both.
// The existing once-only finish owns the final observation.
type streamCompletion struct {
	mu           sync.Mutex
	active       int
	cancellation error
	finish       func(error)
}

func (c *streamCompletion) begin() { c.mu.Lock(); c.active++; c.mu.Unlock() }
func (c *streamCompletion) end(err error, terminal bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if terminal {
		c.finish(err)
	}
	c.active--
	if c.active == 0 && c.cancellation != nil {
		c.finish(c.cancellation)
	}
}
func (c *streamCompletion) cancel(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cancellation = err
	if c.active == 0 {
		c.finish(err)
	}
}

// A send-side EOF need not be the final RPC status. RecvMsg or Context
// cancellation supplies the authoritative terminal status. As with grpc-go,
// callers consume the response or cancel their context to release a stream.
func StreamClientObservability(log *zap.Logger, destination string, registries ...*metrics.Registry) googlegrpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *googlegrpc.StreamDesc, cc *googlegrpc.ClientConn, method string, streamer googlegrpc.Streamer, opts ...googlegrpc.CallOption) (googlegrpc.ClientStream, error) {
		ctx = outgoingContext(ctx)
		start := time.Now()
		metricDone := processRegistry(registries).BeginRPC(method, "client", destination)
		created := false
		defer func() {
			if !created {
				metricDone("Unknown", "platform_failure")
			}
		}()
		stream, err := streamer(ctx, desc, cc, method, opts...)
		if err != nil {
			code, outcome := rpcCompletion(ctx, log, method, "client", destination, start, err)
			metricDone(code, outcome)
			return nil, err
		}
		var once sync.Once
		done := make(chan struct{})
		finish := func(err error) {
			once.Do(func() {
				if err == io.EOF {
					err = nil
				}
				code, outcome := rpcCompletion(ctx, log, method, "client", destination, start, err)
				metricDone(code, outcome)
				close(done)
			})
		}
		completion := &streamCompletion{finish: finish}
		go func() {
			select {
			case <-done:
			case <-ctx.Done():
				completion.cancel(status.FromContextError(ctx.Err()).Err())
			}
		}()
		created = true
		return &observedClientStream{stream, completion, !desc.ServerStreams}, nil
	}
}
