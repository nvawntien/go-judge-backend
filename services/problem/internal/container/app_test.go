package container

import (
	"context"
	"errors"
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"

	"go-judge-system/pkg/config"
	problemv1 "go-judge-system/pkg/pb/problem/v1"
	problemgrpc "go-judge-system/services/problem/internal/adapter/inbound/grpc"
	grpchandler "go-judge-system/services/problem/internal/adapter/inbound/grpc/handler"
	problemhandler "go-judge-system/services/problem/internal/adapter/inbound/grpc/handler/problem"
	problemhttp "go-judge-system/services/problem/internal/adapter/inbound/http"
	httphandler "go-judge-system/services/problem/internal/adapter/inbound/http/handler"
	"go-judge-system/services/problem/internal/application/port/inbound"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type shutdownProblemQuery struct{ started chan struct{} }

func (q shutdownProblemQuery) Execute(ctx context.Context, _ inbound.GetProblemRequest) (inbound.ProblemMetadata, error) {
	close(q.started)
	<-ctx.Done()
	return inbound.ProblemMetadata{}, ctx.Err()
}

func shutdownTestListener(t *testing.T) *net.TCPListener {
	t.Helper()
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func shutdownTestApp(cfg config.ServerConfig, auth gin.HandlerFunc, started chan struct{}) *App {
	log := zap.NewNop()
	router := problemhttp.NewRouter(&httphandler.UserHandler{}, &httphandler.AdminHandler{}, auth, log)
	server := problemgrpc.NewServer(cfg, problemgrpc.NewProblemServer(nil, grpchandler.NewProblemHandler(problemhandler.NewGetProblemHandler(shutdownProblemQuery{started}))), log)
	return NewApp(&config.Config{Server: cfg}, router, server, log, nil)
}

func TestProducerFailureClosesHTTPWithActiveRPC(t *testing.T) {
	httpListener, grpcListener := shutdownTestListener(t), shutdownTestListener(t)
	httpAddress, grpcAddress := httpListener.Addr().String(), grpcListener.Addr().String()
	cfg := config.ServerConfig{Port: httpListener.Addr().(*net.TCPAddr).Port, GRPCPort: grpcListener.Addr().(*net.TCPAddr).Port}
	httpListener.Close()
	grpcListener.Close()
	started := make(chan struct{})
	admitted, release := make(chan struct{}), make(chan struct{})
	app := shutdownTestApp(cfg, func(c *gin.Context) {
		close(admitted)
		<-release
		c.AbortWithStatus(http.StatusNoContent)
	}, started)
	app.Router.SetupRoutes()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	fatal := make(chan struct{})
	relayStarted, relayExited := make(chan struct{}), make(chan struct{})
	sentinel := errors.New("relay unhealthy")
	done := make(chan error, 1)
	go func() {
		done <- app.runServers(ctx, 2*time.Second, func(workerCtx context.Context) error {
			close(relayStarted)
			defer close(relayExited)
			select {
			case <-fatal:
				return sentinel
			case <-workerCtx.Done():
				return workerCtx.Err()
			}
		})
	}()
	await := func(ch <-chan struct{}, label string) {
		t.Helper()
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatal(label)
		}
	}
	await(relayStarted, "relay did not start")
	conn, err := grpc.NewClient(grpcAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	rpcDone := make(chan error, 1)
	go func() {
		_, err := problemv1.NewProblemServiceClient(conn).GetProblem(ctx, &problemv1.GetProblemRequest{ProblemId: 1})
		rpcDone <- err
	}()
	await(started, "RPC did not start")
	httpDone := make(chan int, 1)
	go func() {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPatch, "http://"+httpAddress+"/api/v1/admin/problems/1/publish", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			httpDone <- 0
			return
		}
		defer resp.Body.Close()
		httpDone <- resp.StatusCode
	}()
	await(admitted, "HTTP request was not admitted")
	close(fatal)
	deadline := time.Now().Add(time.Second)
	for {
		c, err := net.DialTimeout("tcp", httpAddress, 50*time.Millisecond)
		if errors.Is(err, syscall.ECONNREFUSED) {
			break
		}
		if c != nil {
			c.Close()
		}
		if time.Now().After(deadline) {
			close(release)
			t.Fatal("HTTP kept accepting after relay failure")
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	select {
	case status := <-httpDone:
		if status != http.StatusNoContent {
			t.Fatalf("admitted request status = %d", status)
		}
	case <-ctx.Done():
		t.Fatal("admitted request did not finish")
	}
	select {
	case err := <-done:
		if !errors.Is(err, sentinel) || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("app exit: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("app exceeded shutdown budget")
	}
	await(relayExited, "relay was not joined")
	select {
	case err := <-rpcDone:
		if err == nil || ctx.Err() != nil {
			t.Fatalf("RPC was not forced closed: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("RPC survived forced shutdown")
	}
}

func TestProducerStartupFailureNeverStartsWorker(t *testing.T) {
	for _, failed := range []string{"HTTP", "gRPC"} {
		t.Run(failed, func(t *testing.T) {
			httpListener, grpcListener := shutdownTestListener(t), shutdownTestListener(t)
			cfg := config.ServerConfig{Port: httpListener.Addr().(*net.TCPAddr).Port, GRPCPort: grpcListener.Addr().(*net.TCPAddr).Port}
			if failed == "HTTP" {
				grpcListener.Close()
			} else {
				httpListener.Close()
			}
			app := shutdownTestApp(cfg, func(c *gin.Context) { c.Abort() }, make(chan struct{}))
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			started := make(chan struct{}, 1)
			err := app.runServers(ctx, time.Second, func(ctx context.Context) error {
				started <- struct{}{}
				<-ctx.Done()
				return ctx.Err()
			})
			if !errors.Is(err, syscall.EADDRINUSE) {
				t.Fatalf("startup returned %v", err)
			}
			select {
			case <-started:
				t.Fatal("relay started after a bind failure")
			default:
			}
		})
	}
}

func TestProblemShutdownCancelsAndJoinsRelay(t *testing.T) {
	app := shutdownTestApp(config.ServerConfig{}, func(c *gin.Context) { c.Abort() }, make(chan struct{}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	done := make(chan error, 1)
	go func() {
		done <- app.runServers(ctx, time.Second, func(worker context.Context) error {
			close(started)
			<-worker.Done()
			close(canceled)
			<-release
			return worker.Err()
		})
	}()
	deadline := time.After(3 * time.Second)
	select {
	case <-started:
	case <-deadline:
		t.Fatal("relay did not start")
	}
	cancel()
	select {
	case <-canceled:
	case <-deadline:
		t.Fatal("relay did not receive cancellation")
	}
	select {
	case err := <-done:
		t.Fatalf("app returned before the relay joined: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline:
		t.Fatal("app did not return after relay cleanup")
	}
}
