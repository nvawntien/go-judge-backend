package container

import (
	"context"
	"net"
	"sync"

	"github.com/IBM/sarama"
)

// holdWorkers is installed before the first optional dependency is opened.
// net/http calls BaseContext after listener creation, TLS setup and server
// registration. A failed bind or rejected profile never releases business work.
func (a *App) holdWorkers(ctx context.Context) {
	ready := make(chan struct{})
	a.serving = ready
	var release sync.Once
	a.Server.BaseContext = func(net.Listener) context.Context {
		if ctx.Err() == nil {
			release.Do(func() { close(ready) })
		}
		return context.Background()
	}
}

func waitForServing(ctx context.Context, ready <-chan struct{}) bool {
	if ready != nil {
		select {
		case <-ctx.Done():
			return false
		case <-ready:
		}
	}
	return ctx.Err() == nil
}

// Sarama Setup must still signal readiness while assembling dependencies.
// Gate only ConsumeClaim, before the adapter starts reading or marking offsets.
type startupGroup struct {
	sarama.ConsumerGroup
	ready <-chan struct{}
}

func (g startupGroup) Consume(ctx context.Context, topics []string, h sarama.ConsumerGroupHandler) error {
	return g.ConsumerGroup.Consume(ctx, topics, startupHandler{h, g.ready})
}

type startupHandler struct {
	sarama.ConsumerGroupHandler
	ready <-chan struct{}
}

func (h startupHandler) ConsumeClaim(s sarama.ConsumerGroupSession, c sarama.ConsumerGroupClaim) error {
	if !waitForServing(s.Context(), h.ready) {
		return nil
	}
	return h.ConsumerGroupHandler.ConsumeClaim(s, c)
}
