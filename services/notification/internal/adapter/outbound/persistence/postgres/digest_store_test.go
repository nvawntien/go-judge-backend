package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type bridgeClock struct{ now time.Time }

func (c bridgeClock) Now() time.Time { return c.now }

type bridgeSession struct {
	date      string
	now       time.Time
	id        uuid.UUID
	lost      chan struct{}
	frozen    map[string]DigestEvidence
	members   []uuid.UUID
	committed map[uuid.UUID]DigestRecipientResult
	calls     []string
	writes    int
	closed    bool
	txErr     error
}

func newBridgeSession() *bridgeSession {
	due, _, _, _ := digestWindow("2026-12-11")
	return &bridgeSession{date: "2026-12-11", now: due.Add(time.Minute), id: uuid.New(),
		lost: make(chan struct{}), frozen: map[string]DigestEvidence{}, committed: map[uuid.UUID]DigestRecipientResult{}}
}
func (s *bridgeSession) Done() <-chan struct{}               { return s.lost }
func (s *bridgeSession) Close() error                        { s.closed = true; return nil }
func (s *bridgeSession) Binding() (string, int64, uuid.UUID) { return s.date, 1, s.id }
func (s *bridgeSession) PrepareRequest(_ context.Context, kind string) (uuid.UUID, error) {
	s.calls = append(s.calls, "prepare:"+kind)
	return DigestRequestID(s.date, kind), nil
}
func (s *bridgeSession) ReserveCall(_ context.Context, kind, token string) (DigestCall, error) {
	s.calls = append(s.calls, "reserve:"+kind+":"+token)
	return DigestCall{RequestID: DigestRequestID(s.date, kind), Ordinal: 1, Deadline: s.now.Add(2 * time.Second)}, nil
}
func (s *bridgeSession) LoadEvidence(_ context.Context, kind string) (DigestEvidence, []uuid.UUID, bool, error) {
	e, found := s.frozen[kind]
	return e, s.members, found, nil
}
func (s *bridgeSession) FreezeEvidence(_ context.Context, kind string, e DigestEvidence, complete bool, members []uuid.UUID) error {
	if !complete {
		return domain.ErrConflict
	}
	s.frozen[kind] = e
	if kind == "directory" {
		s.members = append([]uuid.UUID(nil), members...)
	}
	return nil
}
func (s *bridgeSession) ResolveRecipient(_ context.Context, recipient uuid.UUID) (DigestRecipientResult, error) {
	result := s.committed[recipient]
	result.ObservedAt = s.now
	return result, nil
}
func (s *bridgeSession) CommitRecipient(ctx context.Context, recipient uuid.UUID, writer DigestInboxWriter) (DigestRecipientResult, error) {
	if prior, ok := s.committed[recipient]; ok {
		return prior, nil
	}
	target := DigestTargetID(s.date, recipient)
	counts := s.frozen["counts"]
	tx := &bridgeTx{err: s.txErr}
	if err := writer.InsertDigestSQL(ctx, tx, s.date, recipient, target, counts.Problems, counts.Quizzes); err != nil {
		return DigestRecipientResult{}, err
	}
	s.writes += tx.calls
	result := DigestRecipientResult{TargetID: target, Exists: true}
	s.committed[recipient] = result
	return result, nil
}

type bridgeTx struct {
	pgx.Tx
	err   error
	calls int
	query string
	args  []any
}

func (tx *bridgeTx) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	tx.calls++
	tx.query, tx.args = query, args
	return pgconn.NewCommandTag("INSERT 0 1"), tx.err
}

type bridgeSources struct {
	session                     *bridgeSession
	t                           *testing.T
	countsCalls, directoryCalls int
	recipient                   uuid.UUID
}

func (b *bridgeSources) Snapshot(_ context.Context, request uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
	b.countsCalls++
	b.requireReservation("counts")
	window, _ := digest.SourceWindow(due)
	return digest.CountsEvidence{CountsSnapshot: entity.CountsSnapshot{ID: uuid.New(), RequestID: request,
		DueAt: due, ExpiresAt: window.CutoffAt, Problems: 2, Quizzes: 3}, ObservedAt: b.session.now.Add(123 * time.Nanosecond)}, nil
}
func (b *bridgeSources) ListSnapshot(_ context.Context, request, _ uuid.UUID, due time.Time, _ string) (digest.DirectoryPage, error) {
	b.directoryCalls++
	b.requireReservation("directory")
	window, _ := digest.SourceWindow(due)
	return digest.DirectoryPage{RecipientPage: entity.RecipientPage{SnapshotID: uuid.New(), RequestID: request,
		DueAt: due, ExpiresAt: window.CutoffAt, Recipients: []uuid.UUID{b.recipient}, Complete: true}, ObservedAt: b.session.now.Add(987 * time.Nanosecond)}, nil
}
func (b *bridgeSources) requireReservation(kind string) {
	b.t.Helper()
	calls := b.session.calls
	if len(calls) < 2 || calls[len(calls)-2] != "prepare:"+kind || calls[len(calls)-1] != "reserve:"+kind+":" {
		b.t.Fatalf("RPC preceded durable request/reservation: %v", calls)
	}
}
func bridgeStore(session *bridgeSession) *DigestBatchStore {
	return &DigestBatchStore{acquire: func(context.Context, string) (digestSession, error) { return session, nil }}
}

func TestDigestBatchStoreContentionSkipsRun(t *testing.T) {
	session := newBridgeSession()
	store := &DigestBatchStore{acquire: func(context.Context, string) (digestSession, error) {
		return nil, domain.ErrStaleFence
	}}
	scheduler, err := digest.NewScheduler(bridgeClock{session.now}, store)
	if err != nil {
		t.Fatal(err)
	}
	started, err := scheduler.RunDue(context.Background(), func(digest.Run) error {
		t.Fatal("contender started work")
		return nil
	})
	if started || err != nil {
		t.Fatalf("started=%v err=%v", started, err)
	}
}

// This exercises Member3's actual scheduler/fanout against the bridge and a
// session double. It proves wiring/replay, not PostgreSQL transaction atomicity.
func TestDigestBatchStoreFanoutAndFrozenReplay(t *testing.T) {
	session := newBridgeSession()
	store := bridgeStore(session)
	scheduler, err := digest.NewScheduler(bridgeClock{session.now}, store)
	if err != nil {
		t.Fatal(err)
	}
	sources := &bridgeSources{session: session, t: t, recipient: uuid.New()}
	fanout := digest.NewFanout(scheduler, sources, sources, store)
	for range 2 {
		started, err := fanout.RunDue(context.Background())
		if err != nil || !started {
			t.Fatalf("started=%v err=%v", started, err)
		}
	}
	if sources.countsCalls != 1 || sources.directoryCalls != 1 || session.writes != 1 || !session.closed {
		t.Fatalf("counts=%d directory=%d writes=%d closed=%v", sources.countsCalls, sources.directoryCalls, session.writes, session.closed)
	}
	if session.frozen["counts"].ObservedAt.Nanosecond() != 123 || session.frozen["directory"].ObservedAt.Nanosecond() != 987 {
		t.Fatal("native evidence was truncated")
	}
}

func TestDigestBatchStoreRejectsForeignLeaseAndChangedSnapshots(t *testing.T) {
	session := newBridgeSession()
	store := bridgeStore(session)
	scheduler, _ := digest.NewScheduler(bridgeClock{session.now}, store)
	_, err := scheduler.RunDue(context.Background(), func(run digest.Run) error {
		if _, err := bridgeStore(session).Load(run); !errors.Is(err, domain.ErrStaleFence) {
			t.Fatalf("foreign lease: %v", err)
		}
		if _, err := store.ResolveInRun(run, digest.RecipientKey{Date: "2026-12-10", RecipientID: uuid.New()}); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("wrong day: %v", err)
		}
		session.frozen["counts"] = DigestEvidence{SnapshotID: uuid.New()}
		if err := store.FreezeDirectory(run, uuid.New(), digest.DirectorySnapshot{DueAt: run.Window().DueAt}); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("changed counts: %v", err)
		}
		close(session.lost)
		if _, err := store.Load(run); !errors.Is(err, domain.ErrStaleFence) {
			t.Fatalf("lost lease: %v", err)
		}
		return nil
	})
	if !errors.Is(err, domain.ErrStaleFence) {
		t.Fatal(err)
	}
}

func TestDigestInboxWriterKeepsTransactionOwnershipAndSafeErrors(t *testing.T) {
	session := newBridgeSession()
	recipient := uuid.New()
	target := DigestTargetID(session.date, recipient)
	effect := entity.Effect{RecipientID: recipient, TargetID: target, Channel: "in_app", Kind: entity.ModeratorDigest,
		Reference: entity.Reference{BatchDate: session.date, ProblemCount: 2, QuizCount: 3}, LogicalKey: "digest:" + target.String()}
	writer := digestInboxWriter{effect: effect}
	tx := &bridgeTx{}
	if err := writer.InsertDigestSQL(context.Background(), tx, session.date, recipient, target, 2, 3); err != nil {
		t.Fatal(err)
	}
	if tx.calls != 1 || !strings.Contains(tx.query, "INSERT INTO inbox_items") || strings.Contains(tx.query, "recipient_state") || len(tx.args) != 7 {
		t.Fatalf("unexpected writer SQL: %s args=%v", tx.query, tx.args)
	}
	if err := writer.InsertDigestSQL(context.Background(), tx, session.date, recipient, target, 9, 3); !errors.Is(err, domain.ErrConflict) || tx.calls != 1 {
		t.Fatalf("mismatched authoritative counts: %v", err)
	}
	effect.Reference.Subject = "private details"
	if validDigestEffect(session.date, effect) {
		t.Fatal("accepted private/unrelated reference fields")
	}
	tx.err = errors.New("private database details")
	if err := writer.InsertDigestSQL(context.Background(), tx, session.date, recipient, target, 2, 3); err != domain.ErrUnavailable {
		t.Fatalf("unsafe error: %v", err)
	}
}

func TestDigestBatchStoreResultPreservesLateCommitWithoutInventingTime(t *testing.T) {
	target := uuid.New()
	result, err := digestResult(DigestRecipientResult{TargetID: target, Exists: true}, nil)
	if err != nil || result.TargetID != target || !result.Exists || !result.ObservedAt.IsZero() {
		t.Fatalf("%+v %v", result, err)
	}
	observed := time.Date(2026, 12, 11, 2, 16, 0, 123, time.UTC)
	result, err = digestResult(DigestRecipientResult{TargetID: target, Exists: true, ObservedAt: observed}, nil)
	if err != nil || !result.ObservedAt.Equal(observed) {
		t.Fatalf("%+v %v", result, err)
	}
}
