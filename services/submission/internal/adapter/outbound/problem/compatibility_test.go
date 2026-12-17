package problem

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	pb "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/dynamicpb"
)

type compatibilityProblemServer struct {
	pb.UnimplementedProblemServiceServer
	track string
}

func (s compatibilityProblemServer) GetProblem(context.Context, *pb.GetProblemRequest) (*pb.GetProblemResponse, error) {
	return &pb.GetProblemResponse{ProblemId: 42, Title: "Fixture", Slug: "fixture", Track: s.track}, nil
}
func TestServerFirstMetadataCutover(t *testing.T) {
	for _, serverTrack := range []string{"", "dsa"} {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		server := grpc.NewServer()
		pb.RegisterProblemServiceServer(server, compatibilityProblemServer{track: serverTrack})
		go func() { _ = server.Serve(listener) }()
		conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		reader := NewGRPCProblemReader(pb.NewProblemServiceClient(conn), time.Second)
		got, err := reader.GetProblem(context.Background(), 42, dto.ProblemActor{UserID: "synthetic-owner", Role: rbac.RoleUser})
		if serverTrack == "" {
			if !errors.Is(err, domain.ErrProblemServiceUnavailable) {
				t.Fatalf("old server strict consumer: %v", err)
			}
		} else if err != nil || got.Track != "dsa" {
			t.Fatalf("upgraded server: %v", err)
		}
		_ = conn.Close()
		server.Stop()
	}
}
func TestLegacyConsumerIgnoresAdditiveTrackField(t *testing.T) {
	descriptor := protodesc.ToFileDescriptorProto(pb.File_proto_problem_v1_problem_proto)
	for _, message := range descriptor.MessageType {
		if message.GetName() == "GetProblemResponse" {
			fields := message.Field[:0]
			for _, field := range message.Field {
				if field.GetNumber() != 6 {
					fields = append(fields, field)
				}
			}
			message.Field = fields
		}
	}
	file, err := protodesc.NewFile(descriptor, nil)
	if err != nil {
		t.Fatal(err)
	}
	old := dynamicpb.NewMessage(file.Messages().ByName("GetProblemResponse"))
	data, err := proto.Marshal(&pb.GetProblemResponse{ProblemId: 42, Title: "Fixture", Slug: "fixture", Track: "dsa"})
	if err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(data, old); err != nil {
		t.Fatal(err)
	}
	if old.Descriptor().Fields().ByNumber(6) != nil || old.Get(old.Descriptor().Fields().ByNumber(1)).Int() != 42 {
		t.Fatal("legacy wire compatibility")
	}
}
