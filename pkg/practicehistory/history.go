// Package practicehistory binds the two private owner histories to the same
// bounded wire contract. Only an owner reads its own database.
package practicehistory

import (
	"context"
	"errors"
	"net/url"

	shared "go-judge-system/pkg/grpc"
	pb "go-judge-system/pkg/pb/learning/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Row struct {
	Position                int64
	Key, EventID, AttemptID string
	Value, Digest           []byte
}
type ReadPage func(context.Context, int64, int) ([]Row, error)

type server struct {
	pb.UnimplementedPracticeHistoryServer
	read ReadPage
}

func (s server) Read(ctx context.Context, r *pb.ReadRequest) (*pb.Page, error) {
	if r == nil || r.After < 0 || r.Limit < 1 || r.Limit > 100 {
		return nil, status.Error(codes.InvalidArgument, "invalid recovery range")
	}
	rows, err := s.read(ctx, r.After, int(r.Limit))
	if err != nil || len(rows) > int(r.Limit) {
		return nil, status.Error(codes.Unavailable, "history unavailable")
	}
	p := &pb.Page{}
	for _, v := range rows {
		p.Facts = append(p.Facts, &pb.Fact{Position: v.Position, Key: v.Key, EventId: v.EventID, AttemptId: v.AttemptID, Value: v.Value, Digest: v.Digest})
	}
	return p, nil
}
func Serve(addr, dir, identity string, read ReadPage) (func(), error) {
	u, e := url.Parse(identity)
	if e != nil || u.Scheme != "spiffe" || u.Host == "" || u.User != nil || addr == "" || dir == "" || read == nil {
		return nil, errors.New("invalid Learning history binding")
	}
	return shared.ServeWorkload(addr, dir, map[string]string{pb.PracticeHistory_Read_FullMethodName: identity}, func(r grpc.ServiceRegistrar) { pb.RegisterPracticeHistoryServer(r, server{read: read}) })
}
func Client(c grpc.ClientConnInterface) ReadPage {
	client := pb.NewPracticeHistoryClient(c)
	return func(ctx context.Context, after int64, limit int) ([]Row, error) {
		if after < 0 || limit < 1 || limit > 100 {
			return nil, errors.New("invalid recovery page")
		}
		p, e := client.Read(ctx, &pb.ReadRequest{After: after, Limit: int32(limit)})
		if e != nil {
			return nil, e
		}
		rows := make([]Row, 0, len(p.Facts))
		for _, f := range p.Facts {
			rows = append(rows, Row{Position: f.Position, Key: f.Key, EventID: f.EventId, AttemptID: f.AttemptId, Value: f.Value, Digest: f.Digest})
		}
		return rows, nil
	}
}
