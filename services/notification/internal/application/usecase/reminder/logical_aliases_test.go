package reminder

import (
	"context"
	"errors"
	"math"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

func logicalFixture() LogicalReminder {
	start := time.Date(2030, 1, 2, 9, 0, 0, 123456789, time.UTC)
	contest := uuid.New()
	return LogicalReminder{
		Fact:       entity.Fact{Source: "astracode/contest-service", ID: uuid.New(), Type: "astracode.contest.starting-soon.v1", Subject: contest.String(), Digest: [32]byte{1}, OccurredAt: start.Add(-30 * time.Minute)},
		ReminderID: uuid.New(), ContestID: contest, RecipientID: uuid.New(), ScheduleRevision: 9,
		StartsAt: start, RemindAt: start.Add(-30 * time.Minute), ExpiresAt: start,
	}
}
func logicalDisposition(offset int64) entity.Disposition {
	return entity.Disposition{Position: entity.Position{Topic: "astracode.contest.events", Partition: 0, Offset: offset}, Category: "completed", Digest: [32]byte{2}, SeenAt: time.Date(2030, 1, 2, 8, 45, 0, 0, time.UTC)}
}

// An owning transaction double, not SQL acceptance or physical delivery proof.
type logicalUOWDouble struct {
	mu          sync.Mutex
	receipts    map[uuid.UUID][32]byte
	obligations map[string]entity.Effect
	fail        error
	calls       int
	afterCommit func()
}

func newLogicalUOW() *logicalUOWDouble {
	return &logicalUOWDouble{receipts: make(map[uuid.UUID][32]byte), obligations: make(map[string]entity.Effect)}
}
func (u *logicalUOWDouble) ApplyFactOnce(_ context.Context, f entity.Fact, effects []entity.Effect, _ entity.Disposition) (entity.CommitResult, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.calls++
	if u.fail != nil {
		return entity.CommitResult{}, u.fail
	}
	if old, ok := u.receipts[f.ID]; ok {
		if old != f.Digest {
			return entity.CommitResult{}, domain.ErrConflict
		}
		return entity.CommitResult{Existing: true}, nil
	}
	u.receipts[f.ID] = f.Digest
	for _, effect := range effects {
		u.obligations[effect.LogicalKey] = effect
	}
	if u.afterCommit != nil {
		u.afterCommit()
	}
	return entity.CommitResult{}, nil
}
func (*logicalUOWDouble) RecordDisposition(context.Context, entity.Disposition) error {
	panic("not a completed fact transaction")
}

func TestLogicalNormalCatchUpSameChannelIdentity(t *testing.T) {
	r := logicalFixture()
	a, err := PlanLogicalReminder(r, r.RemindAt)
	if err != nil {
		t.Fatal(err)
	}
	r.Fact.ID = uuid.New()
	r.Fact.Digest = [32]byte{3}
	r.Fact.OccurredAt = r.RemindAt.Add(5 * time.Minute)
	b, err := PlanLogicalReminder(r, r.Fact.OccurredAt)
	if err != nil || !reflect.DeepEqual(a.Effects, b.Effects) {
		t.Fatalf("catch-up replaced logical identity: %v", err)
	}
	if len(a.Effects) != 2 || a.Effects[0].Channel != "in_app" || a.Effects[1].Channel != "email" || a.Effects[0].TargetID == a.Effects[1].TargetID || a.Effects[0].LogicalKey == a.Effects[1].LogicalKey {
		t.Fatal("channels not independent")
	}
	if a.Effects[0].Reference.StartsAt.Nanosecond() != 123456789 {
		t.Fatal("lost precision")
	}
	// A distinct revision is a distinct logical reminder, not lexical ordering.
	r.ScheduleRevision = 10
	next, err := PlanLogicalReminder(r, r.Fact.OccurredAt)
	if err != nil || a.Effects[0].TargetID == next.Effects[0].TargetID {
		t.Fatal("revision alias collision")
	}
}

func TestLogicalExclusiveExpiryAndMalformedFact(t *testing.T) {
	r := logicalFixture()
	for _, now := range []time.Time{r.ExpiresAt, r.ExpiresAt.Add(time.Nanosecond)} {
		plan, err := PlanLogicalReminder(r, now)
		if err != nil || len(plan.Effects) != 0 {
			t.Fatalf("expired effect: %v", err)
		}
	}
	if _, err := PlanLogicalReminder(r, r.RemindAt.Add(-time.Nanosecond)); !errors.Is(err, domain.ErrDeadline) {
		t.Fatalf("early event admitted: %v", err)
	}
	for name, mutate := range map[string]func(*LogicalReminder){
		"nil reminder":    func(x *LogicalReminder) { x.ReminderID = uuid.Nil },
		"recipient":       func(x *LogicalReminder) { x.RecipientID = uuid.Nil },
		"revision":        func(x *LogicalReminder) { x.ScheduleRevision = 0 },
		"subject":         func(x *LogicalReminder) { x.Fact.Subject = uuid.New().String() },
		"source":          func(x *LogicalReminder) { x.Fact.Source = "unknown" },
		"digest":          func(x *LogicalReminder) { x.Fact.Digest = [32]byte{} },
		"expiry":          func(x *LogicalReminder) { x.ExpiresAt = x.ExpiresAt.Add(time.Nanosecond) },
		"trigger":         func(x *LogicalReminder) { x.RemindAt = x.RemindAt.Add(time.Nanosecond) },
		"late occurrence": func(x *LogicalReminder) { x.Fact.OccurredAt = x.ExpiresAt },
	} {
		t.Run(name, func(t *testing.T) {
			x := r
			mutate(&x)
			if _, err := PlanLogicalReminder(x, r.RemindAt); !errors.Is(err, domain.ErrConflict) {
				t.Fatalf("accepted malformed fact: %v", err)
			}
		})
	}
}

func TestLogicalConcurrentAliasesAndImmutableReplay(t *testing.T) {
	r := logicalFixture()
	u := newLogicalUOW()
	var wg sync.WaitGroup
	failures := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			x := r
			if i%2 != 0 {
				x.Fact.ID = uuid.New()
				x.Fact.Digest = [32]byte{3}
			}
			_, err := CommitLogicalReminder(context.Background(), u, x, r.RemindAt, logicalDisposition(int64(i)))
			failures <- err
		}(i)
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(u.obligations) != 2 {
		t.Fatal("aliases duplicated logical channels")
	}
	r.Fact.Digest = [32]byte{4}
	if _, err := CommitLogicalReminder(context.Background(), u, r, r.RemindAt, logicalDisposition(21)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("conflict acknowledged: %v", err)
	}
	if len(u.obligations) != 2 {
		t.Fatal("conflict changed effects")
	}
	// No delivery attempt/outcome state is read or mutated by alias ingestion.
}

func TestLogicalFrontierHoldsUnresolvedPrefixAndGeneration(t *testing.T) {
	r := logicalFixture()
	u := newLogicalUOW()
	frontier := base.NewFrontier(7, 3)
	for _, offset := range []int64{10, 12, 20} {
		if err := frontier.Observe(7, offset); err != nil {
			t.Fatal(err)
		}
	}
	u.fail = errors.New("private SQL error")
	if _, err := CommitLogicalReminder(context.Background(), u, r, r.RemindAt, logicalDisposition(10)); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("raw error: %v", err)
	}
	u.fail = nil
	if _, err := CommitLogicalReminder(context.Background(), u, r, r.RemindAt, logicalDisposition(12)); err != nil {
		t.Fatal(err)
	}
	if err := frontier.Durable(7, 12); err != nil {
		t.Fatal(err)
	}
	var marked []int64
	mark := func(offset int64) { marked = append(marked, offset) }
	if err := frontier.Acknowledge(7, mark); err != nil {
		t.Fatal(err)
	}
	if len(marked) != 0 {
		t.Fatal("advanced beyond unresolved observed record")
	}
	// Owning replay resolves the first commit, then only the durable prefix advances.
	if _, err := CommitLogicalReminder(context.Background(), u, r, r.RemindAt, logicalDisposition(10)); err != nil {
		t.Fatal(err)
	}
	if err := frontier.Durable(7, 10); err != nil {
		t.Fatal(err)
	}
	if err := frontier.Acknowledge(7, mark); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(marked, []int64{13}) {
		t.Fatalf("noncontiguous frontier: %v", marked)
	}
	frontier.Revoke(7)
	if err := frontier.Durable(7, 20); err == nil {
		t.Fatal("old generation remained live")
	}
	if err := frontier.Acknowledge(7, mark); err == nil {
		t.Fatal("revoked generation acknowledged")
	}
}

func TestLogicalCancellationAndUncertainCommitNeverAdvertiseSuccess(t *testing.T) {
	r := logicalFixture()
	u := newLogicalUOW()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := CommitLogicalReminder(ctx, u, r, r.RemindAt, logicalDisposition(1)); !errors.Is(err, context.Canceled) || u.calls != 0 {
		t.Fatalf("cancelled dispatched: %v", err)
	}
	if _, err := CommitLogicalReminder(context.Background(), nil, r, r.RemindAt, logicalDisposition(1)); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatal(err)
	}
	for _, err := range []error{domain.ErrStaleFence, domain.ErrConflict, context.DeadlineExceeded} {
		u.fail = err
		if _, got := CommitLogicalReminder(context.Background(), u, r, r.RemindAt, logicalDisposition(1)); !errors.Is(got, err) {
			t.Fatalf("lost failure: %v", got)
		}
	}
}

func TestLogicalLostCommitResponseRecoversSameReceipt(t *testing.T) {
	r := logicalFixture()
	u := newLogicalUOW()
	ctx, cancel := context.WithCancel(context.Background())
	u.afterCommit = cancel
	if _, err := CommitLogicalReminder(ctx, u, r, r.RemindAt, logicalDisposition(1)); !errors.Is(err, context.Canceled) {
		t.Fatalf("uncertain COMMIT advertised: %v", err)
	}
	u.afterCommit = nil
	result, err := CommitLogicalReminder(context.Background(), u, r, r.RemindAt, logicalDisposition(1))
	if err != nil || !result.Existing || len(u.obligations) != 2 {
		t.Fatalf("recovery replaced logical receipt: %v", err)
	}
}

func TestLogicalCommitRejectsOffsetWithoutRepresentableSuccessor(t *testing.T) {
	r := logicalFixture()
	u := newLogicalUOW()
	_, err := CommitLogicalReminder(context.Background(), u, r, r.RemindAt, logicalDisposition(math.MaxInt64))
	if !errors.Is(err, domain.ErrConflict) || u.calls != 0 {
		t.Fatalf("unacknowledgeable position reached the transaction: err=%v, calls=%d", err, u.calls)
	}
}

func TestLogicalExpiredReplayCommitsDispositionWithoutEffects(t *testing.T) {
	r := logicalFixture()
	u := testkit.NewTransactions()
	ctx := context.Background()
	u.FailNext()
	_, err := CommitLogicalReminder(ctx, u, r, r.ExpiresAt, logicalDisposition(1))
	if !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("unexpected failure: %v", err)
	}
	if facts, effects, dispositions := u.Counts(); facts != 0 || effects != 0 || dispositions != 0 {
		t.Fatalf("failed transaction persisted counts %d/%d/%d", facts, effects, dispositions)
	}
	for offset := int64(1); offset <= 2; offset++ {
		result, err := CommitLogicalReminder(ctx, u, r, r.ExpiresAt, logicalDisposition(offset))
		if err != nil || result.Existing != (offset == 2) {
			t.Fatalf("unexpected replay result %+v, %v", result, err)
		}
	}
	if facts, effects, dispositions := u.Counts(); facts != 1 || effects != 0 || dispositions != 2 {
		t.Fatalf("expired fact or duplicate wrote wrong counts %d/%d/%d", facts, effects, dispositions)
	}
}

func TestLogicalRevokedClaimCannotAcknowledgeLateCommit(t *testing.T) {
	r := logicalFixture()
	u := newLogicalUOW()
	const oldGeneration, newGeneration, offset = 7, 8, 10
	old := base.NewFrontier(oldGeneration, 1)
	if err := old.Observe(oldGeneration, offset); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u.afterCommit = func() {
		old.Revoke(oldGeneration)
		cancel()
	}
	if _, err := CommitLogicalReminder(ctx, u, r, r.RemindAt, logicalDisposition(offset)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled claim reported success: %v", err)
	}
	if err := old.Durable(oldGeneration, offset); err == nil {
		t.Fatal("revoked claim accepted a late completion")
	}
	var marks []int64
	mark := func(next int64) { marks = append(marks, next) }
	if err := old.Acknowledge(oldGeneration, mark); err == nil || len(marks) != 0 {
		t.Fatal("revoked claim acknowledged an offset")
	}

	u.afterCommit = nil
	next := base.NewFrontier(newGeneration, 1)
	if err := next.Observe(newGeneration, offset); err != nil {
		t.Fatal(err)
	}
	result, err := CommitLogicalReminder(context.Background(), u, r, r.RemindAt, logicalDisposition(offset))
	if err != nil || !result.Existing || len(u.obligations) != 2 {
		t.Fatalf("new claim failed to recover the committed receipt without new obligations: %v", err)
	}
	if err := next.Durable(newGeneration, offset); err != nil {
		t.Fatal(err)
	}
	if err := next.Acknowledge(newGeneration, mark); err != nil || !reflect.DeepEqual(marks, []int64{offset + 1}) {
		t.Fatalf("new claim did not acknowledge the recovered offset: marks=%v, err=%v", marks, err)
	}
}
