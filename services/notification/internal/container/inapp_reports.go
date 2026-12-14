package container

import (
	"context"
	"crypto/tls"
	"time"

	"github.com/google/uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	private "go-judge-system/services/notification/internal/adapter/outbound/grpc"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
)

func (a *App) EnableInAppReports(ctx context.Context, pool *pgxpool.Pool, target string, config *tls.Config, admission *postgres.AdmissionWriter, failed func()) error {
	if a == nil || !a.Config.Inbox || !a.Config.Realtime || a.reportDone != nil || pool == nil || failed == nil || ctx.Err() != nil {
		return domain.ErrUnavailable
	}
	authority, err := private.NewContestReminderAuthority(target, config)
	if err != nil {
		return err
	}
	run, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	a.reportStop, a.reportDone = cancel, done
	go func() {
		defer close(done)
		defer authority.Close()
		if admission != nil {
			defer admission.Writer.Close()
		}
		if !waitForServing(run, a.serving) {
			return
		}
		attempts := reminder.NewAttemptRecovery(authority)
		store := postgres.InAppAdmission{Pool: pool}
		if admission != nil {
			joined := make(chan struct{})
			go func() { defer close(joined); runAdmissions(run, attempts, store, *admission, failed) }()
			defer func() { cancel(); <-joined }()
		}
		attempts.RunReports(run, store, failed)
	}()
	return nil
}

type admissionWriter interface {
	reminder.SerializedWriter
	Ready(context.Context) error
}

type admissionWorker struct {
	owner               uuid.UUID
	pending, unresolved uuid.UUID
	attempts            *reminder.AttemptRecovery
	store               postgres.InAppAdmission
	writer              admissionWriter
}

// Each cycle services both cursors. An old unresolved grant cannot prevent
// new deliveries, and a continuous stream of intake cannot starve recovery.
func (w *admissionWorker) recoverOne(ctx context.Context) (bool, error) {
	call, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	item, ok, err := w.store.UnresolvedInApp(call, w.unresolved)
	if err != nil || !ok {
		w.unresolved = uuid.Nil
		return false, err
	}
	w.unresolved = item.Fence.DeliveryID
	if item.MayAdvance && item.Fence.OwnerID == w.owner {
		if err = w.writer.Ready(call); err != nil {
			return true, err
		}
	}
	return true, w.attempts.ResumeInApp(call, w.store, w.writer, item, w.owner)
}

func (w *admissionWorker) admitOne(ctx context.Context) (bool, error) {
	call, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	fact, ok, err := w.store.DueInApp(call, w.pending)
	if err != nil || !ok {
		w.pending = uuid.Nil
		return false, err
	}
	w.pending, err = reminder.InAppDeliveryID(fact)
	if err == nil {
		err = w.writer.Ready(call)
	}
	if err == nil {
		err = w.attempts.DeliverInApp(call, w.store, w.writer, fact, w.owner)
	}
	return true, err
}

func runAdmissions(ctx context.Context, attempts *reminder.AttemptRecovery, store postgres.InAppAdmission, writer postgres.AdmissionWriter, failed func()) {
	w := admissionWorker{owner: uuid.New(), attempts: attempts, store: store, writer: writer}
	timer := time.NewTimer(0)
	defer timer.Stop()
	var nextSweep time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		var found bool
		var recoveryErr error
		if !time.Now().Before(nextSweep) {
			found, recoveryErr = w.recoverOne(ctx)
			if !found {
				nextSweep = time.Now().Add(time.Second)
			}
		}
		fresh, admitErr := w.admitOne(ctx)
		if ctx.Err() != nil {
			return
		}
		if recoveryErr != nil || admitErr != nil {
			failed()
		}
		if (fresh && admitErr == nil) || (found && recoveryErr == nil) {
			timer.Reset(0)
		} else {
			timer.Reset(time.Second)
		}
	}
}
