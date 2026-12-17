package application

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

type schedulerMemory struct {
	mu             sync.Mutex
	state          coreState
	now            time.Time
	reminders      map[string]domain.ReminderPublication
	published      []domain.ReminderPublication
	publishErr     error
	lost           bool
	clock          func() time.Time
	eligibilityErr error
	publishAction  func()
}

type schedulerMemoryTx struct {
	*coreTx
	owner        *schedulerMemory
	reminders    map[string]domain.ReminderPublication
	published    []domain.ReminderPublication
	streamLocked bool
}

func schedulerKey(revision int64, user string) string { return fmt.Sprintf("%d/%s", revision, user) }

func (s *schedulerMemory) Transact(ctx context.Context, contestID string, fn func(Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if contestID != coreContestID {
		return ErrConflict
	}
	state := s.state
	if state.contest != nil {
		c := *state.contest
		state.contest = &c
	}
	state.schedules = maps.Clone(state.schedules)
	state.registrations = maps.Clone(state.registrations)
	tx := &schedulerMemoryTx{coreTx: &coreTx{state: state, now: s.now}, owner: s, reminders: maps.Clone(s.reminders)}
	if err := fn(tx); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.state, s.reminders = tx.state, tx.reminders
	s.published = append(s.published, tx.published...)
	if s.lost {
		s.lost = false
		return ErrUnavailable
	}
	return nil
}

func (t *schedulerMemoryTx) Now() (time.Time, error) {
	if t.owner.clock != nil {
		return t.owner.clock(), nil
	}
	return t.owner.now, nil
}
func (t *schedulerMemoryTx) Registration(user string) (*domain.Registration, error) {
	if t.owner.eligibilityErr != nil {
		return nil, t.owner.eligibilityErr
	}
	return t.coreTx.Registration(user)
}
func (t *schedulerMemoryTx) Registrations(after string, limit int) ([]domain.Registration, error) {
	var users []string
	for user := range t.state.registrations {
		if user > after {
			users = append(users, user)
		}
	}
	sort.Strings(users)
	if len(users) > limit {
		users = users[:limit]
	}
	var result []domain.Registration
	for _, user := range users {
		result = append(result, t.state.registrations[user])
	}
	return result, nil
}
func (t *schedulerMemoryTx) ScheduledReminder(revision int64, user string) (*domain.ReminderPublication, error) {
	p, ok := t.reminders[schedulerKey(revision, user)]
	if !ok {
		return nil, nil
	}
	return &p, nil
}
func (t *schedulerMemoryTx) InsertScheduledReminder(p domain.ReminderPublication) error {
	if t.streamLocked {
		return errors.New("business write after stream lock")
	}
	k := schedulerKey(p.Reminder.Revision, p.Reminder.UserID)
	if _, ok := t.reminders[k]; ok {
		return ErrConflict
	}
	t.reminders[k] = p
	return nil
}
func (t *schedulerMemoryTx) PublishReminder(ctx context.Context, p domain.ReminderPublication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	t.streamLocked = true
	if t.owner.publishErr != nil {
		return t.owner.publishErr
	}
	t.published = append(t.published, p)
	if t.owner.publishAction != nil {
		t.owner.publishAction()
	}
	return nil
}

func TestSchedulerBlockedPublicationCrossingStartRollsBackWholePage(t *testing.T) {
	for _, mode := range []string{"catchup", "page"} {
		t.Run(mode, func(t *testing.T) {
			s, store, user := schedulerFixture(t)
			other := "c0000000-0000-4000-8000-000000000002"
			store.state.registrations[other] = domain.Registration{ID: "e0000000-0000-4000-8000-000000000002", UserID: other}
			store.publishAction = func() { store.now = store.state.schedules[1].StartsAt }
			if mode == "catchup" {
				if p, err := s.CatchUp(context.Background(), coreContestID, 1, user); err != ErrConflict || p != nil {
					t.Fatalf("catchup accepted cutoff: %+v %v", p, err)
				}
			} else {
				if p, err := s.ProcessPage(context.Background(), coreContestID, 1, "", 2); err != ErrConflict || len(p.Reminders) != 0 {
					t.Fatalf("page accepted cutoff: %+v %v", p, err)
				}
			}
			if len(store.reminders) != 0 || len(store.published) != 0 {
				t.Fatal("partial business or publication survived observed cutoff")
			}
		})
	}
}

func schedulerFixture(t *testing.T) (*Scheduler, *schedulerMemory, string) {
	t.Helper()
	core, base := newCoreFixture()
	confirmCoreDraft(t, core, 0, coreDraft(base.now.Add(20*time.Minute)))
	user := "c0000000-0000-4000-8000-000000000001"
	base.state.registrations[user] = domain.Registration{ID: "e0000000-0000-4000-8000-000000000001", UserID: user}
	s := &schedulerMemory{state: base.state, now: base.now, reminders: map[string]domain.ReminderPublication{}}
	allocated := 0
	return NewScheduler(s, func() (string, error) {
		allocated++
		return fmt.Sprintf("f0000000-0000-4000-8000-%012x", allocated), nil
	}), s, user
}

func TestSchedulerNormalCatchUpConcurrentAndImmutableRecovery(t *testing.T) {
	s, store, user := schedulerFixture(t)
	var wg sync.WaitGroup
	results := make(chan domain.ReminderPublication, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%2 == 0 {
				p, err := s.CatchUp(context.Background(), coreContestID, 1, user)
				if err != nil || p == nil {
					t.Errorf("catchup: %v", err)
					return
				}
				results <- *p
			} else {
				p, err := s.ProcessPage(context.Background(), coreContestID, 1, "", 1)
				if err != nil || len(p.Reminders) != 1 {
					t.Errorf("page: %+v %v", p, err)
					return
				}
				results <- p.Reminders[0]
			}
		}(i)
	}
	wg.Wait()
	close(results)
	var first *domain.ReminderPublication
	for p := range results {
		if first == nil {
			copy := p
			first = &copy
		} else if !reflect.DeepEqual(*first, p) {
			t.Fatal("concurrent replacement identity")
		}
	}
	if first == nil || len(store.reminders) != 1 || len(store.published) != 1 {
		t.Fatal("missing or duplicate publication")
	}
	if !first.RemindAt.Equal(first.StartsAt.Add(-30*time.Minute)) || !first.ExpiresAt.Equal(first.StartsAt) || !first.OccurredAt.Equal(store.now) {
		t.Fatal("incorrect immutable times")
	}
	store.now = first.StartsAt
	store.state.contest.CurrentRevision = 2
	recovered, err := s.CatchUp(context.Background(), coreContestID, 1, user)
	if err != nil || recovered == nil || !reflect.DeepEqual(*first, *recovered) || len(store.published) != 1 {
		t.Fatalf("late lost reply recovery: %+v %v", recovered, err)
	}
	recovered.PublicationID = "response mutation"
	again, err := s.CatchUp(context.Background(), coreContestID, 1, user)
	if err != nil || again.PublicationID != first.PublicationID {
		t.Fatal("returned record aliases durable identity")
	}
}

func TestSchedulerExclusiveTriggerRevisionAndEligibility(t *testing.T) {
	for _, tc := range []string{"before-trigger", "at-trigger", "before-start", "at-start", "after-start", "obsolete", "unconfirmed", "missing-registration", "uncertain-registration"} {
		t.Run(tc, func(t *testing.T) {
			s, store, user := schedulerFixture(t)
			start := store.state.schedules[1].StartsAt
			want := false
			switch tc {
			case "before-trigger":
				store.now = start.Add(-30*time.Minute - time.Nanosecond)
			case "at-trigger":
				store.now = start.Add(-30 * time.Minute)
				want = true
			case "before-start":
				store.now = start.Add(-time.Nanosecond)
				want = true
			case "at-start":
				store.now = start
			case "after-start":
				store.now = start.Add(time.Nanosecond)
			case "obsolete":
				store.state.contest.CurrentRevision = 2
			case "unconfirmed":
				store.state.contest.Pending = &domain.Intent{}
			case "missing-registration":
				delete(store.state.registrations, user)
			case "uncertain-registration":
				store.eligibilityErr = ErrEligibilityUncertain
			}
			p, err := s.CatchUp(context.Background(), coreContestID, 1, user)
			if tc == "uncertain-registration" {
				if err != ErrUnavailable {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if (p != nil) != want || len(store.reminders) != map[bool]int{true: 1, false: 0}[want] {
				t.Fatalf("unexpected obligation: %+v %v", p, err)
			}
		})
	}
}

func TestSchedulerRollsBackPublicationAndRecoversLostCommit(t *testing.T) {
	s, store, user := schedulerFixture(t)
	store.publishErr = errors.New("private storage detail")
	p, err := s.CatchUp(context.Background(), coreContestID, 1, user)
	if err != ErrUnavailable || p != nil || len(store.reminders) != 0 || len(store.published) != 0 {
		t.Fatal("publication failure committed state")
	}
	store.publishErr = nil
	store.lost = true
	p, err = s.CatchUp(context.Background(), coreContestID, 1, user)
	if err != ErrUnavailable || p != nil || len(store.reminders) != 1 || len(store.published) != 1 {
		t.Fatal("incorrect uncertain commit response")
	}
	durable := store.published[0]
	store.now = durable.StartsAt
	p, err = s.CatchUp(context.Background(), coreContestID, 1, user)
	if err != nil || p == nil || !reflect.DeepEqual(durable, *p) || len(store.published) != 1 {
		t.Fatal("lost commit replaced event")
	}
}

func TestSchedulerBoundsPaginationAndBusinessBeforeStreamLocks(t *testing.T) {
	s, store, _ := schedulerFixture(t)
	for i := 2; i <= 4; i++ {
		user := fmt.Sprintf("c0000000-0000-4000-8000-%012x", i)
		store.state.registrations[user] = domain.Registration{ID: fmt.Sprintf("e0000000-0000-4000-8000-%012x", i), UserID: user}
	}
	first, err := s.ProcessPage(context.Background(), coreContestID, 1, "", 2)
	if err != nil || !first.More || len(first.Reminders) != 2 {
		t.Fatalf("first: %+v %v", first, err)
	}
	second, err := s.ProcessPage(context.Background(), coreContestID, 1, first.NextUserID, 2)
	if err != nil || second.More || len(second.Reminders) != 2 || second.NextUserID <= first.NextUserID || len(store.published) != 4 {
		t.Fatalf("second: %+v %v", second, err)
	}
	for _, limit := range []int{0, -1, MaxReminderPage + 1} {
		if _, err := s.ProcessPage(context.Background(), coreContestID, 1, "", limit); err != ErrInvalid {
			t.Fatal("unbounded page")
		}
	}
	if _, err := s.ProcessPage(context.Background(), coreContestID, 1, "not-a-uuid", 1); err != ErrInvalid {
		t.Fatal("invalid cursor")
	}
}

func TestSchedulerAllocatorAndFinalClockCannotCrossCutoff(t *testing.T) {
	for _, phase := range []string{"allocator", "prepublish"} {
		t.Run(phase, func(t *testing.T) {
			s, store, user := schedulerFixture(t)
			start := store.state.schedules[1].StartsAt
			original := s.newID
			calls := 0
			if phase == "allocator" {
				s.newID = func() (string, error) {
					calls++
					if calls == 3 {
						store.now = start
					}
					return original()
				}
			} else {
				store.clock = func() time.Time {
					calls++
					if calls >= 3 {
						return start
					}
					return store.now
				}
			}
			p, err := s.CatchUp(context.Background(), coreContestID, 1, user)
			if p != nil || len(store.reminders) != 0 || len(store.published) != 0 {
				t.Fatal("cutoff crossing wrote new obligation")
			}
			if phase == "prepublish" && err != ErrConflict {
				t.Fatal(err)
			}
		})
	}
}

func TestSchedulerFailsClosedOnMissingCapabilitiesCancellationAndCorruptRecovery(t *testing.T) {
	if _, err := NewScheduler(nil, nil).CatchUp(context.Background(), coreContestID, 1, "c0000000-0000-4000-8000-000000000001"); err != ErrUnavailable {
		t.Fatal("nil store")
	}
	s, store, user := schedulerFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.CatchUp(ctx, coreContestID, 1, user); err != ErrUnavailable || len(store.reminders) != 0 {
		t.Fatal("cancelled operation wrote")
	}
	p, err := s.CatchUp(context.Background(), coreContestID, 1, user)
	if err != nil {
		t.Fatal(err)
	}
	bad := *p
	bad.StartsAt = bad.StartsAt.Add(time.Nanosecond)
	store.reminders[schedulerKey(1, user)] = bad
	if _, err := s.CatchUp(context.Background(), coreContestID, 1, user); err != ErrConflict || len(store.published) != 1 {
		t.Fatal("corrupt history accepted")
	}
}
