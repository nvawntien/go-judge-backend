package membership

import (
	"context"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"time"
)

// RunSchedule serializes work per term in the adapter and yields between batches.
func RunSchedule(ctx context.Context, store outbound.PremiumSchedule) error {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		for i := 0; i < 64; i++ {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			op, cancel := context.WithTimeout(ctx, 3*time.Second)
			advanced, err := store.PublishDue(op)
			cancel()
			if err != nil {
				return err
			}
			if !advanced {
				break
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
