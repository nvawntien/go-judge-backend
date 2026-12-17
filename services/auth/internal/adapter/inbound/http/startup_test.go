package http

import (
	"context"
	"errors"
	"go.uber.org/zap"
	"net"
	stdhttp "net/http"
	"testing"
	"time"
)

func TestListenerReadinessRequiresSuccessfulBind(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	router := NewRouter(nil, nil, nil, nil, zap.NewNop())
	if err := router.Start(occupied.Addr().String()); err == nil {
		t.Fatal("expected occupied listener failure")
	}
	select {
	case <-router.Ready():
		t.Fatal("failed listener reported ready")
	default:
	}
	serving := make(chan error, 1)
	go func() { serving <- router.Start("127.0.0.1:0") }()
	select {
	case <-router.Ready():
	case <-time.After(time.Second):
		t.Fatal("listener never became ready")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := router.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-serving; !errors.Is(err, stdhttp.ErrServerClosed) {
		t.Fatal(err)
	}
}
