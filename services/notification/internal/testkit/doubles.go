// Package testkit contains deterministic synthetic doubles; it is never composed into the service.
package testkit

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"sync"
	"time"
)

type Clock struct {
	mu  sync.Mutex
	now time.Time
}

func NewClock(now time.Time) *Clock      { return &Clock{now: now} }
func (c *Clock) Now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *Clock) Advance(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.now = c.now.Add(d) }

type Revocations struct {
	mu     sync.Mutex
	cutoff int64
	fail   bool
}

func (r *Revocations) Cutoff(context.Context, uuid.UUID) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fail {
		return 0, domain.ErrUnavailable
	}
	return r.cutoff, nil
}
func (r *Revocations) Set(cutoff int64, fail bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cutoff = cutoff
	r.fail = fail
}
func Actor() auth.Actor {
	return auth.Actor{UserID: uuid.MustParse("11111111-1111-4111-8111-111111111111"), Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
}

type MemoryTransactions struct {
	mu           sync.Mutex
	facts        map[string][32]byte
	effects      map[string]entity.Effect
	dispositions map[entity.Position]entity.Disposition
	fail         bool
}

func NewTransactions() *MemoryTransactions {
	return &MemoryTransactions{facts: map[string][32]byte{}, effects: map[string]entity.Effect{}, dispositions: map[entity.Position]entity.Disposition{}}
}
func (m *MemoryTransactions) FailNext() { m.mu.Lock(); defer m.mu.Unlock(); m.fail = true }
func (m *MemoryTransactions) Counts() (int, int, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.facts), len(m.effects), len(m.dispositions)
}
func (m *MemoryTransactions) ApplyFactOnce(ctx context.Context, f entity.Fact, effects []entity.Effect, d entity.Disposition) (entity.CommitResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil {
		return entity.CommitResult{}, ctx.Err()
	}
	if m.fail {
		m.fail = false
		return entity.CommitResult{}, domain.ErrUnavailable
	}
	key := f.Source + f.ID.String()
	digest, exists := m.facts[key]
	if exists && digest != f.Digest {
		return entity.CommitResult{}, domain.ErrConflict
	}
	if !exists {
		for _, e := range effects {
			m.effects[key+e.RecipientID.String()+e.Channel] = e
		}
		m.facts[key] = f.Digest
	}
	m.dispositions[d.Position] = d
	return entity.CommitResult{Existing: exists}, nil
}
func (m *MemoryTransactions) RecordDisposition(ctx context.Context, d entity.Disposition) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if m.fail {
		m.fail = false
		return domain.ErrUnavailable
	}
	m.dispositions[d.Position] = d
	return nil
}

type RPC struct {
	Counts    entity.CountsSnapshot
	Page      entity.RecipientPage
	Recipient entity.EmailRecipient
	State     entity.AttemptState
	Err       error
}

func (r *RPC) Snapshot(context.Context, uuid.UUID, time.Time) (entity.CountsSnapshot, error) {
	return r.Counts, r.Err
}
func (r *RPC) ListSnapshot(context.Context, uuid.UUID, uuid.UUID, time.Time, string) (entity.RecipientPage, error) {
	return r.Page, r.Err
}
func (r *RPC) ResolveCurrent(context.Context, uuid.UUID) (entity.EmailRecipient, error) {
	return r.Recipient, r.Err
}
func (r *RPC) Authorize(context.Context, entity.ReminderBinding) (entity.AttemptState, error) {
	return r.State, r.Err
}
func (r *RPC) Resolve(context.Context, entity.ReminderBinding, bool) (entity.AttemptState, error) {
	return r.State, r.Err
}
func (r *RPC) RecordOutcome(context.Context, entity.OutcomeEvidence) (entity.AttemptState, error) {
	return r.State, r.Err
}
