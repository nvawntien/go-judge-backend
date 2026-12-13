package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// DigestBatchStore connects the feature's private ports to the owning session
// helpers. Construction does not start a scheduler or apply candidate schema.
type DigestBatchStore struct {
	pool    *pgxpool.Pool
	acquire func(context.Context, string) (digestSession, error)
}

type digestSession interface {
	Done() <-chan struct{}
	Close() error
	Binding() (string, int64, uuid.UUID)
	PrepareRequest(context.Context, string) (uuid.UUID, error)
	ReserveCall(context.Context, string, string) (DigestCall, error)
	LoadEvidence(context.Context, string) (DigestEvidence, []uuid.UUID, bool, error)
	FreezeEvidence(context.Context, string, DigestEvidence, bool, []uuid.UUID) error
	ResolveRecipient(context.Context, uuid.UUID) (DigestRecipientResult, error)
	CommitRecipient(context.Context, uuid.UUID, DigestInboxWriter) (DigestRecipientResult, error)
}

type digestLease struct {
	owner   *DigestBatchStore
	session digestSession
}

func (l *digestLease) Lost() <-chan struct{} { return l.session.Done() }
func (l *digestLease) Release() error        { return digestCandidateErrorOrNil(l.session.Close()) }

var _ digest.RunLock = (*DigestBatchStore)(nil)
var _ digest.BatchStore = (*DigestBatchStore)(nil)

func NewDigestBatchStore(pool *pgxpool.Pool) *DigestBatchStore {
	return &DigestBatchStore{pool: pool, acquire: func(ctx context.Context, date string) (digestSession, error) {
		return AcquireDigestSession(ctx, pool, date)
	}}
}

func (s *DigestBatchStore) TryAcquire(ctx context.Context, key digest.LockKey) (digest.Lease, error) {
	if key.Kind != "moderator_daily" {
		return nil, domain.ErrConflict
	}
	if _, _, _, err := digestWindow(key.Date); err != nil {
		return nil, domain.ErrConflict
	}
	if s == nil || s.acquire == nil {
		return nil, domain.ErrUnavailable
	}
	session, err := s.acquire(ctx, key.Date)
	if errors.Is(err, domain.ErrStaleFence) {
		// Acquisition uses this result solely for an already-held advisory lock.
		// RunLock represents contention as a skipped run, without an error.
		return nil, nil
	}
	if err != nil {
		return nil, digestCandidateError(err)
	}
	if session == nil {
		return nil, domain.ErrUnavailable
	}
	date, generation, id := session.Binding()
	if date != key.Date || generation <= 0 || id == uuid.Nil {
		_ = session.Close()
		return nil, domain.ErrConflict
	}
	return &digestLease{owner: s, session: session}, nil
}

func (s *DigestBatchStore) session(run digest.Run) (digestSession, error) {
	if err := run.Admit(); err != nil {
		return nil, err
	}
	lease, ok := run.Lease().(*digestLease)
	if !ok || lease.owner != s || lease.session == nil {
		return nil, domain.ErrStaleFence
	}
	date, generation, id := lease.session.Binding()
	if date != run.Window().Date || generation <= 0 || id == uuid.Nil {
		return nil, domain.ErrStaleFence
	}
	return lease.session, nil
}

func (s *DigestBatchStore) Load(run digest.Run) (digest.BatchEvidence, error) {
	var batch digest.BatchEvidence
	session, err := s.session(run)
	if err != nil {
		return batch, err
	}
	counts, _, found, err := session.LoadEvidence(run.Context(), "counts")
	if err != nil {
		return batch, digestCandidateError(err)
	}
	if found {
		batch.Counts = &digest.CountsEvidence{CountsSnapshot: entity.CountsSnapshot{
			ID: counts.SnapshotID, RequestID: counts.RequestID, DueAt: run.Window().DueAt,
			ExpiresAt: counts.ExpiresAt, Problems: counts.Problems, Quizzes: counts.Quizzes,
		}, ObservedAt: counts.ObservedAt}
	}
	directory, members, found, err := session.LoadEvidence(run.Context(), "directory")
	if err != nil {
		return digest.BatchEvidence{}, digestCandidateError(err)
	}
	if found {
		if batch.Counts == nil {
			return digest.BatchEvidence{}, domain.ErrConflict
		}
		batch.Directory = &digest.DirectorySnapshot{SnapshotID: directory.SnapshotID,
			RequestID: directory.RequestID, DueAt: run.Window().DueAt, ObservedAt: directory.ObservedAt,
			ExpiresAt: directory.ExpiresAt, Recipients: append([]uuid.UUID(nil), members...)}
	}
	return batch, nil
}

func (s *DigestBatchStore) PrepareRequest(ctx context.Context, run digest.Run, source digest.Source) (uuid.UUID, error) {
	session, err := s.session(run)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := session.PrepareRequest(ctx, string(source))
	return id, digestCandidateErrorOrNil(err)
}

func (s *DigestBatchStore) ReserveCall(ctx context.Context, run digest.Run, source digest.Source, token string) (digest.CallReservation, error) {
	session, err := s.session(run)
	if err != nil {
		return digest.CallReservation{}, err
	}
	call, err := session.ReserveCall(ctx, string(source), token)
	if err != nil {
		return digest.CallReservation{}, digestCandidateError(err)
	}
	return digest.CallReservation{RequestID: call.RequestID, Ordinal: call.Ordinal, Deadline: call.Deadline}, nil
}

func (s *DigestBatchStore) FreezeCounts(run digest.Run, counts digest.CountsEvidence) error {
	session, err := s.session(run)
	if err != nil {
		return err
	}
	if !counts.DueAt.Equal(run.Window().DueAt) {
		return domain.ErrConflict
	}
	return digestCandidateErrorOrNil(session.FreezeEvidence(run.Context(), "counts", DigestEvidence{
		RequestID: counts.RequestID, SnapshotID: counts.ID, ObservedAt: counts.ObservedAt,
		ExpiresAt: counts.ExpiresAt, Problems: counts.Problems, Quizzes: counts.Quizzes,
	}, true, nil))
}

func (s *DigestBatchStore) FreezeDirectory(run digest.Run, countsID uuid.UUID, directory digest.DirectorySnapshot) error {
	session, err := s.session(run)
	if err != nil {
		return err
	}
	counts, _, found, err := session.LoadEvidence(run.Context(), "counts")
	if err != nil {
		return digestCandidateError(err)
	}
	if !found || counts.SnapshotID != countsID || !directory.DueAt.Equal(run.Window().DueAt) {
		return domain.ErrConflict
	}
	return digestCandidateErrorOrNil(session.FreezeEvidence(run.Context(), "directory", DigestEvidence{
		RequestID: directory.RequestID, SnapshotID: directory.SnapshotID,
		ObservedAt: directory.ObservedAt, ExpiresAt: directory.ExpiresAt,
	}, true, directory.Recipients))
}

func (s *DigestBatchStore) ResolveInRun(run digest.Run, key digest.RecipientKey) (digest.RecipientResult, error) {
	session, err := s.session(run)
	if err != nil {
		return digest.RecipientResult{}, err
	}
	if key.Date != run.Window().Date {
		return digest.RecipientResult{}, domain.ErrConflict
	}
	result, err := session.ResolveRecipient(run.Context(), key.RecipientID)
	return digestResult(result, err)
}

func (s *DigestBatchStore) ResolveRecipient(ctx context.Context, key digest.RecipientKey) (digest.RecipientResult, error) {
	if s == nil {
		return digest.RecipientResult{}, domain.ErrUnavailable
	}
	result, err := ResolveDigestRecipient(ctx, s.pool, key.Date, key.RecipientID)
	return digestResult(result, err)
}

func (s *DigestBatchStore) CommitRecipient(run digest.Run, effect entity.Effect) (digest.RecipientResult, error) {
	session, err := s.session(run)
	if err != nil {
		return digest.RecipientResult{}, err
	}
	if !validDigestEffect(run.Window().Date, effect) {
		return digest.RecipientResult{}, domain.ErrConflict
	}
	result, err := session.CommitRecipient(run.Context(), effect.RecipientID, digestInboxWriter{effect: effect})
	return digestResult(result, err)
}

func digestResult(result DigestRecipientResult, err error) (digest.RecipientResult, error) {
	if err != nil {
		return digest.RecipientResult{}, digestCandidateError(err)
	}
	return digest.RecipientResult{TargetID: result.TargetID, Exists: result.Exists, ObservedAt: result.ObservedAt}, nil
}

func validDigestEffect(date string, effect entity.Effect) bool {
	target := DigestTargetID(date, effect.RecipientID)
	return effect.RecipientID != uuid.Nil && effect.Reference.ProblemCount >= 0 && effect.Reference.QuizCount >= 0 &&
		effect.Reference.ProblemCount <= digest.MaxExactCount && effect.Reference.QuizCount <= digest.MaxExactCount &&
		(effect.Reference.ProblemCount > 0 || effect.Reference.QuizCount > 0) && effect == (entity.Effect{
		RecipientID: effect.RecipientID, TargetID: target, Channel: string(entity.InApp), Kind: entity.ModeratorDigest,
		Reference:  entity.Reference{BatchDate: date, ProblemCount: effect.Reference.ProblemCount, QuizCount: effect.Reference.QuizCount},
		LogicalKey: "digest:" + target.String(),
	})
}

type digestInboxWriter struct{ effect entity.Effect }

// InsertDigestSQL inserts only the inbox row; the existing session owns daily
// uniqueness, admission, transaction completion and the one version increment.
func (w digestInboxWriter) InsertDigestSQL(ctx context.Context, tx pgx.Tx, date string, recipient, target uuid.UUID, problems, quizzes int64) error {
	e := w.effect
	if tx == nil || !validDigestEffect(date, e) || recipient != e.RecipientID || target != e.TargetID ||
		problems != e.Reference.ProblemCount || quizzes != e.Reference.QuizCount {
		return domain.ErrConflict
	}
	due, _, _, err := digestWindow(date)
	if err != nil {
		return domain.ErrConflict
	}
	_, err = tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,batch_date,digest_recipient,problem_count,quiz_count)
 VALUES($1,$2,'moderator_digest',$3,$4,clock_timestamp(),$5,$2,$6,$7)`, target, recipient, e.LogicalKey, due, date, problems, quizzes)
	return digestCandidateErrorOrNil(err)
}
