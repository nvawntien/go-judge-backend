package outbound

import "context"

type FollowStore interface {
	Following(context.Context, string, string) (bool, error)
	SetFollowing(context.Context, string, string, bool) (bool, error)
	ListConnections(context.Context, string, bool, string, int) ([]string, error)
}
