package outbound

import (
	"context"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
)

type ModerationDetailRepository interface {
	Read(context.Context, string, string) (moderationdetail.Record, error)
}

// ModerationDetailAccess must independently validate current staff permission,
// current visibility and supported-track access for this exact actor/content on
// every read. The storage record's Hidden flag is not an authorization grant.
type ModerationDetailAccess interface {
	Evaluate(context.Context, moderationdetail.Actor, moderationdetail.Subject) (moderationdetail.Access, error)
}
