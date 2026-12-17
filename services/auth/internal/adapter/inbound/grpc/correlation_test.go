package grpc

import (
	"context"
	"go-judge-system/pkg/config"
	sharedgrpc "go-judge-system/pkg/grpc"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/auth/internal/adapter/inbound/grpc/handler"
	"go-judge-system/services/auth/internal/application/dto"
	"go.uber.org/zap"
	"google.golang.org/grpc/metadata"
	"net"
	"testing"
)

type correlatedPublicUser struct{ seen chan string }

func (u *correlatedPublicUser) Execute(ctx context.Context, req dto.ResolvePublicUserRequest) (dto.ResolvePublicUserResponse, error) {
	id, _ := requestctx.Correlation(ctx)
	u.seen <- id
	return dto.ResolvePublicUserResponse{UserID: "fixture", Username: req.Username}, nil
}
func TestAuthServerCorrelationComposition(t *testing.T) {
	const id = "15280576-2b3c-4d5e-8f90-123456789abc"
	uc := &correlatedPublicUser{seen: make(chan string, 1)}
	server := NewServer(config.ServerConfig{}, NewPublicUserServer(handler.NewResolvePublicUserHandler(uc)), zap.NewNop())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go server.server.Serve(listener)
	defer server.Stop()
	conn, err := sharedgrpc.NewClientConn(listener.Addr().String(), sharedgrpc.WithInsecureTransport())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, err = authv1.NewPublicUserServiceClient(conn).ResolvePublicUser(metadata.NewOutgoingContext(context.Background(), metadata.Pairs("x-request-id", id)), &authv1.ResolvePublicUserRequest{Username: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if got := <-uc.seen; got != id {
		t.Fatalf("correlation %q", got)
	}
}
