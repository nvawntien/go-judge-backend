// Package practicehistory binds the two private owner histories to the same
// bounded wire contract. Only an owner reads its own database.
package practicehistory

import (
	"context"
	"errors"
	"net/url"

	"go-judge-system/pkg/contenttrack"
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
	read    ReadPage
	contest ReadPage
}

func (s server) Read(ctx context.Context, r *pb.ReadRequest) (*pb.Page, error) {
	return page(ctx, r, s.read)
}
func (s server) ReadContest(ctx context.Context, r *pb.ReadRequest) (*pb.Page, error) {
	if s.contest == nil {
		return nil, status.Error(codes.Unimplemented, "contest activity disabled")
	}
	return page(ctx, r, s.contest)
}
func page(ctx context.Context, r *pb.ReadRequest, read ReadPage) (*pb.Page, error) {
	if r == nil || r.After < 0 || r.Limit < 1 || r.Limit > 100 {
		return nil, status.Error(codes.InvalidArgument, "invalid recovery range")
	}
	rows, err := read(ctx, r.After, int(r.Limit))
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
	return serve(addr, dir, identity, read, nil, nil)
}
func ServeSubmission(addr, dir, identity string, read, contest ReadPage) (func(), error) {
	if contest == nil {
		return nil, errors.New("contest activity required")
	}
	return serve(addr, dir, identity, read, nil, contest)
}

type Check func(context.Context, string, string, contenttrack.Track, string) (bool, string, error)
type catalog struct {
	pb.UnimplementedPracticeCatalogServer
	check Check
}

func (c catalog) Check(ctx context.Context, r *pb.Reference) (*pb.Availability, error) {
	if r == nil {
		return nil, status.Error(codes.InvalidArgument, "missing reference")
	}
	track := contenttrack.Track(r.Track)
	if track == "" {
		track = contenttrack.DSA
	}
	if !track.Valid() || (r.ContestId != "" && r.Track == "") {
		return nil, status.Error(codes.InvalidArgument, "invalid track")
	}
	ok, difficulty, err := c.check(ctx, r.Kind, r.Id, track, r.ContestId)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "practice catalog unavailable")
	}
	if !ok {
		if r.Kind == "contest-problem" && r.ContestId != "" {
			return &pb.Availability{Difficulty: difficulty}, nil
		}
		return &pb.Availability{}, nil
	}
	return &pb.Availability{Available: true, Track: string(track), Difficulty: difficulty}, nil
}
func ServeProblem(addr, dir, identity string, read ReadPage, check Check) (func(), error) {
	if check == nil {
		return nil, errors.New("practice catalog required")
	}
	return serve(addr, dir, identity, read, check, nil)
}
func serve(addr, dir, identity string, read ReadPage, check Check, contest ReadPage) (func(), error) {
	u, e := url.Parse(identity)
	if e != nil || u.Scheme != "spiffe" || u.Host == "" || u.User != nil || addr == "" || dir == "" || read == nil {
		return nil, errors.New("invalid Learning history binding")
	}
	acl := map[string]string{pb.PracticeHistory_Read_FullMethodName: identity}
	if contest != nil {
		acl[pb.PracticeHistory_ReadContest_FullMethodName] = identity
	}
	if check != nil {
		acl[pb.PracticeCatalog_Check_FullMethodName] = identity
	}
	return shared.ServeWorkload(addr, dir, acl, func(r grpc.ServiceRegistrar) {
		pb.RegisterPracticeHistoryServer(r, server{read: read, contest: contest})
		if check != nil {
			pb.RegisterPracticeCatalogServer(r, catalog{check: check})
		}
	})
}
func Client(c grpc.ClientConnInterface) ReadPage {
	return clientPage(pb.NewPracticeHistoryClient(c).Read)
}
func ContestClient(c grpc.ClientConnInterface) ReadPage {
	return clientPage(pb.NewPracticeHistoryClient(c).ReadContest)
}
func clientPage(read func(context.Context, *pb.ReadRequest, ...grpc.CallOption) (*pb.Page, error)) ReadPage {
	return func(ctx context.Context, after int64, limit int) ([]Row, error) {
		if after < 0 || limit < 1 || limit > 100 {
			return nil, errors.New("invalid recovery page")
		}
		p, e := read(ctx, &pb.ReadRequest{After: after, Limit: int32(limit)})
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
