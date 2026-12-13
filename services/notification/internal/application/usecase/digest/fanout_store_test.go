package digest_test

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type storedNotice struct {
	effect entity.Effect
	commit digest.RecipientResult
}

// memoryBatchStore models atomic writes and primary resolution for unit tests.
type memoryBatchStore struct {
	mu             sync.Mutex
	clock          entity.Clock
	batches        map[string]digest.BatchEvidence
	notices        map[digest.RecipientKey]storedNotice
	versions       map[uuid.UUID]int
	resolving      map[digest.RecipientKey]bool
	lostReply      map[digest.RecipientKey]bool // value indicates whether the write committed
	attempted      []entity.Effect
	beforeCommit   func(digest.Run, digest.RecipientKey) error
	afterAdmission func()
	rpcRequests    map[rpcKey]uuid.UUID
	rpcBudgets     map[rpcKey]rpcBudget
	prepareError   error
	reserveError   error
}

func newBatchStore(clock entity.Clock) *memoryBatchStore {
	return &memoryBatchStore{
		clock: clock, batches: make(map[string]digest.BatchEvidence),
		notices: make(map[digest.RecipientKey]storedNotice), versions: make(map[uuid.UUID]int),
		resolving: make(map[digest.RecipientKey]bool), lostReply: make(map[digest.RecipientKey]bool),
		rpcRequests: make(map[rpcKey]uuid.UUID), rpcBudgets: make(map[rpcKey]rpcBudget),
	}
}

func (s *memoryBatchStore) Load(run digest.Run) (digest.BatchEvidence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := run.Admit(); err != nil {
		return digest.BatchEvidence{}, err
	}
	batch := s.batches[run.Window().Date]
	if batch.Counts != nil {
		counts := *batch.Counts
		batch.Counts = &counts
	}
	if batch.Directory != nil {
		directory := *batch.Directory
		directory.Recipients = slices.Clone(directory.Recipients)
		batch.Directory = &directory
	}
	return batch, nil
}

func (s *memoryBatchStore) FreezeCounts(run digest.Run, counts digest.CountsEvidence) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := run.Admit(); err != nil {
		return err
	}
	date := run.Window().Date
	batch := s.batches[date]
	if batch.Counts != nil {
		if *batch.Counts != counts {
			return domain.ErrConflict
		}
		return nil
	}
	batch.Counts = &counts
	s.batches[date] = batch
	return nil
}

func (s *memoryBatchStore) FreezeDirectory(run digest.Run, countID uuid.UUID, snapshot digest.DirectorySnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := run.Admit(); err != nil {
		return err
	}
	date := run.Window().Date
	batch := s.batches[date]
	if batch.Counts == nil || batch.Counts.ID != countID || (batch.Counts.Problems == 0 && batch.Counts.Quizzes == 0) {
		return domain.ErrConflict
	}
	if prior := batch.Directory; prior != nil {
		if prior.SnapshotID != snapshot.SnapshotID || prior.RequestID != snapshot.RequestID ||
			!prior.DueAt.Equal(snapshot.DueAt) || !prior.ObservedAt.Equal(snapshot.ObservedAt) || !prior.ExpiresAt.Equal(snapshot.ExpiresAt) ||
			!slices.Equal(prior.Recipients, snapshot.Recipients) {
			return domain.ErrConflict
		}
		return nil
	}
	snapshot.Recipients = slices.Clone(snapshot.Recipients)
	batch.Directory = &snapshot
	s.batches[date] = batch
	return nil
}

func (s *memoryBatchStore) ResolveInRun(run digest.Run, key digest.RecipientKey) (digest.RecipientResult, error) {
	if err := run.Admit(); err != nil {
		return digest.RecipientResult{}, err
	}
	return s.ResolveRecipient(run.Context(), key)
}

func (s *memoryBatchStore) ResolveRecipient(ctx context.Context, key digest.RecipientKey) (digest.RecipientResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return digest.RecipientResult{}, err
	}
	if s.resolving[key] {
		return digest.RecipientResult{}, digest.ErrCommitUnresolved
	}
	result := s.notices[key].commit
	result.ObservedAt = s.clock.Now()
	return result, nil
}

func (s *memoryBatchStore) CommitRecipient(run digest.Run, effect entity.Effect) (digest.RecipientResult, error) {
	key := digest.RecipientKey{Date: run.Window().Date, RecipientID: effect.RecipientID}
	if s.beforeCommit != nil {
		if err := s.beforeCommit(run, key); err != nil {
			return digest.RecipientResult{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := run.Admit(); err != nil {
		return digest.RecipientResult{}, err
	}
	now := s.clock.Now()
	batch := s.batches[key.Date]
	if batch.Directory == nil || !slices.Contains(batch.Directory.Recipients, effect.RecipientID) ||
		!now.Before(batch.Directory.ExpiresAt) || !now.Before(batch.Counts.ExpiresAt) {
		return digest.RecipientResult{}, domain.ErrConflict
	}
	s.attempted = append(s.attempted, effect)
	if s.resolving[key] {
		return digest.RecipientResult{}, digest.ErrCommitUnresolved
	}
	if prior, exists := s.notices[key]; exists {
		if prior.effect != effect {
			return digest.RecipientResult{}, domain.ErrConflict
		}
		return prior.commit, nil
	}
	commits, losesReply := s.lostReply[key]
	if losesReply {
		delete(s.lostReply, key)
		s.resolving[key] = true
	}
	if !losesReply || commits {
		if s.afterAdmission != nil {
			s.afterAdmission()
		}
		commit := digest.RecipientResult{TargetID: effect.TargetID, Exists: true}
		s.notices[key] = storedNotice{effect: effect, commit: commit}
		s.versions[key.RecipientID]++
		if !losesReply {
			return commit, nil
		}
	}
	return digest.RecipientResult{}, digest.ErrCommitUnresolved
}

type rpcKey struct {
	date   string
	source digest.Source
	token  string
}

type rpcBudget struct {
	total, inWindow int
	started         time.Time
}

func (s *memoryBatchStore) PrepareRequest(ctx context.Context, run digest.Run, source digest.Source) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := run.Admit(); err != nil {
		return uuid.Nil, err
	}
	if err := ctx.Err(); err != nil {
		return uuid.Nil, err
	}
	key := rpcKey{date: run.Window().Date, source: source}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte("moderator_daily/"+key.date+"/"+string(source)))
	s.rpcRequests[key] = id
	return id, s.prepareError
}

func (s *memoryBatchStore) ReserveCall(ctx context.Context, run digest.Run, source digest.Source, token string) (digest.CallReservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := run.Admit(); err != nil {
		return digest.CallReservation{}, err
	}
	if err := ctx.Err(); err != nil {
		return digest.CallReservation{}, err
	}
	key := rpcKey{date: run.Window().Date, source: source}
	id := s.rpcRequests[key]
	if id == uuid.Nil {
		return digest.CallReservation{}, domain.ErrConflict
	}
	key.token = token
	budget := s.rpcBudgets[key]
	now := s.clock.Now()
	if budget.total >= 9 {
		return digest.CallReservation{}, domain.ErrDeadline
	}
	if budget.started.IsZero() || !now.Before(budget.started.Add(5*time.Second)) {
		budget.started, budget.inWindow = now, 0
	}
	if budget.inWindow >= 3 {
		return digest.CallReservation{}, domain.ErrUnavailable
	}
	budget.total++
	budget.inWindow++
	s.rpcBudgets[key] = budget
	deadline := now.Add(2 * time.Second)
	for _, limit := range []time.Time{budget.started.Add(5 * time.Second), run.Window().CutoffAt} {
		if limit.Before(deadline) {
			deadline = limit
		}
	}
	return digest.CallReservation{RequestID: id, Ordinal: budget.total, Deadline: deadline}, s.reserveError
}
