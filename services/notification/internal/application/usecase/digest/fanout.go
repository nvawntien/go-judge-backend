package digest

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

var ErrCommitUnresolved = errors.New("digest recipient commit unresolved")

// BatchEvidence contains the immutable source evidence for one local date.
// A frozen zero count closes the batch. A nonnil directory is a complete population.
type BatchEvidence struct {
	Counts    *CountsEvidence
	Directory *DirectorySnapshot
}

type DirectorySnapshot struct {
	SnapshotID, RequestID        uuid.UUID
	DueAt, ObservedAt, ExpiresAt time.Time
	Recipients                   []uuid.UUID
}

type RecipientKey struct {
	Date        string
	RecipientID uuid.UUID
}

type RecipientResult struct {
	TargetID   uuid.UUID
	Exists     bool
	ObservedAt time.Time
}

// BatchStore is the digest use case's own persistence boundary. Freeze methods
// accept identical evidence on replay and reject changes. Write methods must
// validate the run and its cutoff in storage as well as the in-process guard.
type BatchStore interface {
	Load(Run) (BatchEvidence, error)
	PrepareRequest(context.Context, Run, Source) (uuid.UUID, error)
	ReserveCall(context.Context, Run, Source, string) (CallReservation, error)
	FreezeCounts(Run, CountsEvidence) error
	FreezeDirectory(Run, uuid.UUID, DirectorySnapshot) error
	// ResolveInRun uses the held session. ResolveRecipient acquires its own
	// recovery lock on the primary. Both return a primary observation. An
	// observed absence proves that no earlier attempt for the key can still commit.
	ResolveInRun(Run, RecipientKey) (RecipientResult, error)
	ResolveRecipient(context.Context, RecipientKey) (RecipientResult, error)
	// CommitRecipient atomically commits the daily recipient, inbox item, and
	// version increment once, or returns the existing commit. It checks expiry and
	// admits before cutoff after taking blocking locks. A confirmed commit may
	// have no separate observation timestamp. Uncertainty must be resolved on
	// the primary before another attempt.
	CommitRecipient(Run, entity.Effect) (RecipientResult, error)
}

type Fanout struct {
	scheduler *Scheduler
	counts    CountsReader
	directory DirectoryReader
	store     BatchStore
}

func NewFanout(scheduler *Scheduler, counts CountsReader, directory DirectoryReader, store BatchStore) *Fanout {
	return &Fanout{scheduler: scheduler, counts: counts, directory: directory, store: store}
}

// The serial worker retains at most one uncertain recipient. Keep this state
// local to the worker so competing schedulers never share a pending key.
type fanoutWorker struct {
	*Fanout
	pending *RecipientKey
}

func (f *Fanout) RunDue(ctx context.Context) (bool, error) {
	return (&fanoutWorker{Fanout: f}).runDue(ctx)
}

func (f *fanoutWorker) runDue(ctx context.Context) (bool, error) {
	if f.pending != nil {
		// No previous date can admit replacement effects. Its committed rows
		// remain recoverable on the primary without blocking the next date.
		if f.pending.Date != f.scheduler.windowFor(f.scheduler.clock.Now()).Date {
			f.pending = nil
		} else if err := f.reconcile(ctx); err != nil {
			return false, err
		}
	}
	started, err := f.scheduler.RunDue(ctx, f.run)
	if f.pending != nil && ctx.Err() == nil {
		// The dedicated lock must be released before primary recovery can
		// take the same advisory key. Keep the original run failure visible.
		err = errors.Join(err, f.reconcile(ctx))
	}
	return started, err
}

func (f *fanoutWorker) reconcile(ctx context.Context) error {
	lookup, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	if _, err := f.Recover(lookup, *f.pending); err != nil {
		return errors.Join(ErrCommitUnresolved, err)
	}
	f.pending = nil
	return nil
}

// Run checks for due work at startup and on each wake from the owning runtime.
// Calls run serially. The caller cancels and joins Run before closing its clients.
// Failed attempts are reported and the next wake rechecks the same-day window.
func (f *Fanout) Run(ctx context.Context, wake <-chan time.Time, report func(error)) error {
	if wake == nil {
		return domain.ErrUnapproved
	}
	worker := fanoutWorker{Fanout: f}
running:
	for ctx.Err() == nil {
		if _, err := worker.runDue(ctx); err != nil && ctx.Err() == nil && report != nil {
			report(err)
		}
		select {
		case <-ctx.Done():
		case _, ok := <-wake:
			if !ok {
				break running
			}
		}
	}
	// Shutdown can race the COMMIT reply. Once the lease is released, use
	// only the bounded primary lookup, never a new run or recipient attempt.
	if worker.pending != nil {
		if err := worker.reconcile(context.WithoutCancel(ctx)); err != nil {
			if report != nil {
				report(err)
			}
			return errors.Join(context.Cause(ctx), err)
		}
	}
	return context.Cause(ctx)
}

// Recover verifies a known recipient's commit even after cutoff. It does not
// start a run, obtain fresh source evidence, or submit a recipient effect.
func (f *Fanout) Recover(ctx context.Context, key RecipientKey) (RecipientResult, error) {
	date, err := time.ParseInLocation(time.DateOnly, key.Date, f.scheduler.location)
	if err != nil || key.RecipientID == uuid.Nil {
		return RecipientResult{}, domain.ErrConflict
	}
	result, err := f.store.ResolveRecipient(ctx, key)
	return resolvedResult(f.scheduler.windowFor(date), key, result, err)
}

func (f *fanoutWorker) run(run Run) error {
	if err := run.Admit(); err != nil {
		return err
	}
	batch, err := f.store.Load(run)
	if err != nil {
		return err
	}
	if batch.Counts == nil && batch.Directory != nil {
		return domain.ErrConflict
	}
	counts, err := f.prepareCounts(run, batch.Counts)
	if err != nil {
		return err
	}
	if counts.Problems == 0 && counts.Quizzes == 0 {
		if batch.Directory != nil {
			return domain.ErrConflict
		}
		return nil
	}
	directory, err := f.prepareDirectory(run, counts, batch.Directory)
	if err != nil {
		return err
	}
	for _, recipient := range directory.Recipients {
		if err := f.applyRecipient(run, counts, directory, recipient); err != nil {
			return err
		}
	}
	return nil
}

func (f *fanoutWorker) applyRecipient(run Run, counts CountsEvidence, directory DirectorySnapshot, recipient uuid.UUID) error {
	window := run.Window()
	if err := run.Admit(); err != nil {
		return err
	}
	key := RecipientKey{Date: window.Date, RecipientID: recipient}
	prior, err := f.store.ResolveInRun(run, key)
	prior, err = resolvedResult(window, key, prior, err)
	if err != nil || prior.Exists {
		return err
	}
	if err := run.Admit(); err != nil {
		return err
	}
	now := run.clock.Now()
	if !now.Before(counts.ExpiresAt) || !now.Before(directory.ExpiresAt) {
		return domain.ErrUnavailable
	}
	target := recipientTarget(key)
	commit, err := f.store.CommitRecipient(run, entity.Effect{
		RecipientID: recipient,
		TargetID:    target,
		Channel:     string(entity.InApp),
		Kind:        entity.ModeratorDigest,
		Reference:   entity.Reference{BatchDate: window.Date, ProblemCount: counts.Problems, QuizCount: counts.Quizzes},
		LogicalKey:  "digest:" + target.String(),
	})
	if err != nil {
		if errors.Is(err, domain.ErrUnavailable) || errors.Is(err, ErrCommitUnresolved) ||
			errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			f.pending = &key
		}
		return err
	}
	if !commit.Exists {
		f.pending = &key
		return ErrCommitUnresolved
	}
	if commit.TargetID != target || (!commit.ObservedAt.IsZero() && commit.ObservedAt.Before(window.DueAt)) {
		return domain.ErrConflict
	}
	return nil
}

func resolvedResult(window Window, key RecipientKey, result RecipientResult, err error) (RecipientResult, error) {
	if err != nil {
		return RecipientResult{}, err
	}
	if result.ObservedAt.IsZero() {
		return RecipientResult{}, ErrCommitUnresolved
	}
	if (result.Exists && (result.TargetID != recipientTarget(key) || result.ObservedAt.Before(window.DueAt))) ||
		(!result.Exists && result.TargetID != uuid.Nil) {
		return RecipientResult{}, domain.ErrConflict
	}
	return result, nil
}

func recipientTarget(key RecipientKey) uuid.UUID {
	return dailyID(key.Date, "recipient/"+key.RecipientID.String())
}

func dailyID(date, purpose string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(digestKind+"/"+date+"/"+purpose))
}
