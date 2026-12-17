package logger

import (
	"context"
	"go.uber.org/zap"
)

// ServiceStarted waits for actual owned listener/group readiness. Failure or
// shutdown cancels this one-shot diagnostic; it grants no runtime authority.
func ServiceStarted(ctx context.Context, log *zap.Logger, ready ...<-chan struct{}) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, gate := range ready {
			select {
			case <-ctx.Done():
				return
			case <-gate:
			}
		}
		if ctx.Err() == nil {
			log.Info("Service started", zap.String("event", "service.started"))
		}
	}()
	return done
}
