package outbound

import (
	"context"
	"go-judge-system/services/auth/internal/domain/directory"
)

// ModeratorDirectoryStore atomically creates or recovers a complete immutable
// Auth-owned population. create=false must never create a missing snapshot.
// Request tombstones are retained; expiry never reuses a request identity.
type ModeratorDirectoryStore interface {
	Snapshot(context.Context, directory.Binding, bool) (directory.Snapshot, error)
}
