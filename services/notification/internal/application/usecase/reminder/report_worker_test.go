package reminder

import (
	"context"
	"testing"
	"time"

	"go-judge-system/services/notification/internal/domain"
)

type reportQueueStub struct {
	InAppReportStore
	reserve func() (LogicalReminder, bool, error)
}

func (q reportQueueStub) ReserveInAppReport(context.Context) (LogicalReminder, bool, error) {
	return q.reserve()
}

func TestReportQueueNoRPCOnUncertainReservationOrShutdown(t *testing.T) {
	r := NewAttemptRecovery(authorityDouble{})
	for _, mode := range []string{"empty", "uncertain", "cancelled", "stopped"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "stopped" {
				cancel()
			}
			calls := 0
			q := reportQueueStub{reserve: func() (LogicalReminder, bool, error) {
				calls++
				switch mode {
				case "empty":
					return LogicalReminder{}, false, nil
				case "cancelled":
					cancel()
					return logicalFixture(), true, nil
				default:
					return logicalFixture(), true, domain.ErrUnavailable
				}
			}}
			found, err := r.RecoverNextReport(ctx, q)
			if found || (err == nil) != (mode == "empty") || (calls == 0) != (mode == "stopped") {
				t.Fatal(found, err, calls)
			}
		})
	}
}
func TestReportWorkerJoinsDuringBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	q := reportQueueStub{reserve: func() (LogicalReminder, bool, error) { return LogicalReminder{}, false, domain.ErrUnavailable }}
	go func() { defer close(done); NewAttemptRecovery(authorityDouble{}).RunReports(ctx, q, cancel) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop")
	}
}
