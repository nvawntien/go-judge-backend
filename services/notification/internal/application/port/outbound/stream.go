package outbound

import (
	"context"
	"errors"

	"go-judge-system/services/notification/internal/domain/auth"
)

var ErrStreamCapacity = errors.New("notification stream capacity reached")

// StreamSubscription exposes only the lifetime and committed versions needed by
// the stream consumer. Closing it releases the owning adapter's reserved slot.
type StreamSubscription interface {
	Context() context.Context
	Next(context.Context) (int64, error)
	Close()
}

type StreamSubscriber interface {
	Subscribe(context.Context, auth.Actor, int64) (StreamSubscription, error)
}
