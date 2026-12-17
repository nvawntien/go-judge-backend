package reminder

import (
	"context"
	"time"

	"go-judge-system/services/notification/internal/domain"
)

// PendingInAppReports exposes neither admission nor effect execution.
type PendingInAppReports interface {
	InAppReportStore
	ReserveInAppReport(context.Context) (LogicalReminder, bool, error)
}

func (r *AttemptRecovery) RecoverNextReport(ctx context.Context, store PendingInAppReports) (bool, error) {
	if r == nil || r.authority == nil || store == nil {
		return false, domain.ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	fact, ok, err := store.ReserveInAppReport(ctx)
	if err != nil {
		return false, safeError(err)
	}
	if !ok {
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return true, r.ResumeInAppReport(ctx, store, fact)
}

// RunReports processes one winner at a time. The durable delay also applies
// after a restart or a lost reservation response.
func (r *AttemptRecovery) RunReports(ctx context.Context, store PendingInAppReports, failed func()) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			_, err := r.RecoverNextReport(ctx, store)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				failed()
			}
			timer.Reset(time.Second)
		}
	}
}
