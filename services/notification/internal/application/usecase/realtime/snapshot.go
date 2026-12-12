package realtime

import (
	"context"
	"strconv"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain/auth"
)

// Version stays numeric for comparisons and is encoded as a decimal string on the wire.
type Version int64

func (v Version) String() string {
	return strconv.FormatInt(int64(v), 10)
}

func (v Version) MarshalJSON() ([]byte, error) {
	return strconv.AppendQuote(nil, v.String()), nil
}

type Snapshot struct {
	Version     Version `json:"version"`
	UnreadCount int64   `json:"unread_count"`
}

type SnapshotService struct {
	reader      outbound.RevisionReader
	clock       outbound.Clock
	revocations auth.Revocations
}

func NewSnapshotService(reader outbound.RevisionReader, clock outbound.Clock, revocations auth.Revocations) *SnapshotService {
	return &SnapshotService{reader: reader, clock: clock, revocations: revocations}
}

// Read obtains a fresh role-filtered snapshot for this session.
func (s *SnapshotService) Read(ctx context.Context, actor auth.Actor) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if err := actor.Check(ctx, s.clock.Now(), s.revocations); err != nil {
		return Snapshot{}, err
	}
	state, err := s.reader.Snapshot(ctx, actor)
	if err != nil {
		return Snapshot{}, err
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if err := actor.Check(ctx, s.clock.Now(), s.revocations); err != nil {
		return Snapshot{}, err
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Version: Version(state.Version), UnreadCount: state.UnreadCount}, nil
}
