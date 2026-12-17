package grpc

import (
	"context"
	"go-judge-system/pkg/config"
	sharedgrpc "go-judge-system/pkg/grpc"
	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/problem/internal/adapter/inbound/grpc/handler"
	problemhandler "go-judge-system/services/problem/internal/adapter/inbound/grpc/handler/problem"
	inbound "go-judge-system/services/problem/internal/application/port/inbound"
	"go-judge-system/services/problem/internal/domain"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"net"
	"testing"
)

type correlatedProblemQuery struct{ seen chan string }

func (u *correlatedProblemQuery) Execute(ctx context.Context, req inbound.GetProblemRequest) (inbound.ProblemMetadata, error) {
	id, _ := requestctx.Correlation(ctx)
	u.seen <- id
	if req.ActorUserID == "" {
		return inbound.ProblemMetadata{}, domain.ErrActorUnauthenticated
	}
	return inbound.ProblemMetadata{ID: req.ProblemID}, nil
}
func TestProblemServerCorrelationPreservesActorAuthorization(t *testing.T) {
	const id = "15280576-2b3c-4d5e-8f90-123456789abc"
	uc := &correlatedProblemQuery{seen: make(chan string, 1)}
	server := NewServer(config.ServerConfig{}, NewProblemServer(nil, handler.NewProblemHandler(problemhandler.NewGetProblemHandler(uc))), zap.NewNop())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go server.server.Serve(listener)
	defer server.server.Stop()
	conn, err := sharedgrpc.NewClientConn(listener.Addr().String(), sharedgrpc.WithInsecureTransport())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, actor := range []string{"", "fixture"} {
		_, err = problemv1.NewProblemServiceClient(conn).GetProblem(metadata.NewOutgoingContext(context.Background(), metadata.Pairs("x-request-id", id)), &problemv1.GetProblemRequest{ProblemId: 1, ActorUserId: actor, ActorRole: "user"})
		if actor == "" && status.Code(err) != codes.Unauthenticated || actor != "" && err != nil {
			t.Fatal(err)
		}
		if got := <-uc.seen; got != id {
			t.Fatalf("correlation %q", got)
		}
	}
}
