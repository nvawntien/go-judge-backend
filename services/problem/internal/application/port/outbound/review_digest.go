package outbound

import (
	"context"

	"go-judge-system/services/problem/internal/domain/reviewdigest"
)

// ReviewDigestRepository durably binds the request before observing queues and
// resolves the primary's same-request outcome following uncertain commits.
// Implementations must refuse unavailable coverage of either content kind;
// the presence of a snapshot store alone does not establish queue authority.
type ReviewDigestRepository interface {
	GetOrCreate(context.Context, reviewdigest.Binding) (reviewdigest.Snapshot, error)
}
