package directory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	d "go-judge-system/services/auth/internal/domain/directory"
)

type memoryDirectory struct {
	mu             sync.Mutex
	rows           map[uuid.UUID]d.Snapshot
	members        []uuid.UUID
	calls, created int
	failure        error
	entered        chan struct{}
}

func (s *memoryDirectory) Snapshot(ctx context.Context, b d.Binding, create bool) (d.Snapshot, error) {
	if s.entered != nil {
		s.entered <- struct{}{}
		<-ctx.Done()
		return d.Snapshot{}, ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.failure != nil {
		return d.Snapshot{}, s.failure
	}
	if s.rows == nil {
		s.rows = map[uuid.UUID]d.Snapshot{}
	}
	if row, ok := s.rows[b.RequestID]; ok {
		return row, nil
	}
	if !create {
		return d.Snapshot{}, d.ErrBinding
	}
	row := d.Snapshot{ID: uuid.New(), Binding: b, ObservedAt: b.DueAt.Add(time.Minute), ExpiresAt: b.DueAt.Add(15 * time.Minute), Members: append([]uuid.UUID(nil), s.members...)}
	s.rows[b.RequestID] = row
	s.created++
	return row, nil
}

var directoryDue = time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)

const directoryCaller = "spiffe://astracode/service/notification"

func directoryFixture(t *testing.T, n int) (*ListDigestRecipients, *memoryDirectory, d.Request) {
	t.Helper()
	s := &memoryDirectory{}
	for i := 0; i < n; i++ {
		s.members = append(s.members, uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprint(i))))
	}
	sort.Slice(s.members, func(i, j int) bool { return s.members[i].String() < s.members[j].String() })
	u, e := NewListDigestRecipients(s, func() time.Time { return directoryDue.Add(time.Minute) }, make([]byte, 32), 1, nil)
	if e != nil {
		t.Fatal(e)
	}
	return u, s, d.Request{RequestID: uuid.New().String(), DueAt: directoryDue}
}
func TestDirectoryCompleteImmutablePaginationAndRestart(t *testing.T) {
	u, s, request := directoryFixture(t, 10000)
	first, e := u.Execute(context.Background(), directoryCaller, request)
	if e != nil {
		t.Fatal(e)
	}
	s.members = nil // Role/activation changes after observation cannot replace this population.
	restarted, e := NewListDigestRecipients(s, u.now, make([]byte, 32), 1, nil)
	if e != nil {
		t.Fatal(e)
	}
	replay, e := restarted.Execute(context.Background(), directoryCaller, request)
	if e != nil || replay.SnapshotID != first.SnapshotID || replay.NextPageToken != first.NextPageToken || !replay.ObservedAt.Equal(first.ObservedAt) {
		t.Fatal("lost-response restart changed immutable first page")
	}
	seen := map[string]bool{}
	page := first
	pages := 0
	previous := ""
	for {
		pages++
		for _, id := range page.UserIDs {
			if seen[id] || (previous != "" && previous >= id) {
				t.Fatal("population duplicated or unordered")
			}
			seen[id] = true
			previous = id
		}
		if page.NextPageToken == "" {
			break
		}
		id := page.SnapshotID.String()
		request.SnapshotID = &id
		request.PageToken = page.NextPageToken
		next, e := restarted.Execute(context.Background(), directoryCaller, request)
		if e != nil {
			t.Fatal(e)
		}
		if next.SnapshotID != first.SnapshotID || !next.ObservedAt.Equal(first.ObservedAt) || !next.ExpiresAt.Equal(first.ExpiresAt) {
			t.Fatal("metadata changed between pages")
		}
		page = next
	}
	if len(seen) != 10000 || pages != 100 || s.created != 1 {
		t.Fatal("population truncated or recreated")
	}
}
func TestDirectoryEmptyPopulationIsAuthoritative(t *testing.T) {
	u, _, r := directoryFixture(t, 0)
	p, e := u.Execute(context.Background(), directoryCaller, r)
	if e != nil || len(p.UserIDs) != 0 || p.NextPageToken != "" || p.SnapshotID == uuid.Nil {
		t.Fatal("empty authoritative snapshot not complete")
	}
}

func TestDirectorySigningAuthorityIsFrozenAcrossRestart(t *testing.T) {
	u, s, r := directoryFixture(t, 101)
	first, err := u.Execute(context.Background(), directoryCaller, r)
	if err != nil {
		t.Fatal(err)
	}
	rotated := make([]byte, 32)
	rotated[0] = 1
	other, err := NewListDigestRecipients(s, u.now, rotated, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Execute(context.Background(), directoryCaller, r); !errors.Is(err, d.ErrBinding) {
		t.Fatal("key change silently reissued page tokens", err)
	}
	unchanged, err := NewListDigestRecipients(s, u.now, make([]byte, 32), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := unchanged.Execute(context.Background(), directoryCaller, r)
	if err != nil || replay.NextPageToken != first.NextPageToken || replay.SnapshotID != first.SnapshotID {
		t.Fatal("stable signing authority did not recover identical page")
	}
}

func TestDirectoryPageSizeBoundsAndStableReplay(t *testing.T) {
	for _, tc := range []struct {
		size  uint32
		count int
		ok    bool
	}{{1, 100, true}, {1, 101, false}, {50, 5000, true}, {50, 5001, false}, {0, 10000, true}} {
		t.Run(fmt.Sprintf("size%d_count%d", tc.size, tc.count), func(t *testing.T) {
			u, _, r := directoryFixture(t, tc.count)
			r.PageSize = tc.size
			page, err := u.Execute(context.Background(), directoryCaller, r)
			if !tc.ok {
				if !errors.Is(err, d.ErrCapacity) || page.SnapshotID != uuid.Nil || page.NextPageToken != "" {
					t.Fatal("oversize population returned false completeness")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			effective := int(tc.size)
			if effective == 0 {
				effective = 100
			}
			if len(page.UserIDs) != effective {
				t.Fatal("requested page size changed")
			}
			replay, err := u.Execute(context.Background(), directoryCaller, r)
			if err != nil || replay.SnapshotID != page.SnapshotID || replay.NextPageToken != page.NextPageToken || fmt.Sprint(replay.UserIDs) != fmt.Sprint(page.UserIDs) {
				t.Fatal("immutable replay changed")
			}
		})
	}
}

func TestDirectoryRecoveredPopulationMustFitEffectivePageSize(t *testing.T) {
	u, s, r := directoryFixture(t, 101)
	if _, err := u.Execute(context.Background(), directoryCaller, r); err != nil {
		t.Fatal(err)
	}
	key := uuid.MustParse(r.RequestID)
	row := s.rows[key]
	row.Binding.PageSize = 1
	s.rows[key] = row
	r.PageSize = 1
	if _, err := u.Execute(context.Background(), directoryCaller, r); !errors.Is(err, d.ErrCapacity) {
		t.Fatal("recovered population exceeded100pages", err)
	}
}
func TestDirectoryInputBindingAndExpiry(t *testing.T) {
	u, s, r := directoryFixture(t, 101)
	first, e := u.Execute(context.Background(), directoryCaller, r)
	if e != nil {
		t.Fatal(e)
	}
	id := first.SnapshotID.String()
	empty := ""
	tests := []struct {
		name   string
		mutate func(*d.Request)
		want   error
	}{
		{"noncanonical", func(r *d.Request) { r.RequestID = "bad" }, d.ErrInvalid},
		{"wrong_due", func(r *d.Request) { r.DueAt = r.DueAt.Add(time.Nanosecond) }, d.ErrInvalid},
		{"historical", func(r *d.Request) { r.DueAt = r.DueAt.Add(-24 * time.Hour) }, d.ErrBinding},
		{"oversize", func(r *d.Request) { r.PageSize = 101 }, d.ErrInvalid},
		{"empty_snapshot", func(r *d.Request) { r.SnapshotID = &empty; r.PageToken = first.NextPageToken }, d.ErrInvalid},
		{"missing_token", func(r *d.Request) { r.SnapshotID = &id }, d.ErrInvalid},
		{"mixed_request", func(r *d.Request) {
			r.RequestID = uuid.New().String()
			r.SnapshotID = &id
			r.PageToken = first.NextPageToken
		}, d.ErrBinding},
		{"changed_size", func(r *d.Request) { r.PageSize = 50; r.SnapshotID = &id; r.PageToken = first.NextPageToken }, d.ErrBinding},
		{"tampered_token", func(r *d.Request) { r.SnapshotID = &id; r.PageToken = first.NextPageToken + "x" }, d.ErrBinding},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			copy := r
			tc.mutate(&copy)
			if _, e := u.Execute(context.Background(), directoryCaller, copy); !errors.Is(e, tc.want) {
				t.Fatalf("wrong error %v", e)
			}
		})
	}
	u.now = func() time.Time { return directoryDue.Add(15 * time.Minute) }
	before := s.calls
	if _, e := u.Execute(context.Background(), directoryCaller, r); !errors.Is(e, d.ErrBinding) || s.calls != before {
		t.Fatal("exclusive cutoff admitted store work")
	}
}
func TestDirectoryAdmissionIsBoundedAndCancellationReleases(t *testing.T) {
	u, s, r := directoryFixture(t, 0)
	s.entered = make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, e := u.Execute(ctx, directoryCaller, r); done <- e }()
	<-s.entered
	if _, e := u.Execute(context.Background(), directoryCaller, r); !errors.Is(e, d.ErrCapacity) {
		t.Fatal("unbounded admission")
	}
	cancel()
	if e := <-done; !errors.Is(e, context.Canceled) {
		t.Fatal("cancellation hidden")
	}
	s.entered = nil
	if _, e := u.Execute(context.Background(), directoryCaller, r); e != nil {
		t.Fatal("slot leaked")
	}
}
func TestDirectoryErrorsAndTelemetryContainNoPrivateCause(t *testing.T) {
	u, s, r := directoryFixture(t, 0)
	s.failure = errors.New("private-address@example.invalid raw SQL token")
	var labels []string
	u.observe = func(s string) { labels = append(labels, s) }
	_, e := u.Execute(context.Background(), directoryCaller, r)
	if e != d.ErrUnavailable || errors.Unwrap(e) != nil || len(labels) != 1 || labels[0] != "unavailable" {
		t.Fatal("private cause escaped boundary")
	}
}
func TestDirectoryRejectsMalformedFrozenPopulation(t *testing.T) {
	for _, kind := range []string{"duplicate", "nil", "wrong_binding", "wrong_expiry"} {
		t.Run(kind, func(t *testing.T) {
			u, s, r := directoryFixture(t, 2)
			_, e := u.Execute(context.Background(), directoryCaller, r)
			if e != nil {
				t.Fatal(e)
			}
			id := uuid.MustParse(r.RequestID)
			row := s.rows[id]
			switch kind {
			case "duplicate":
				row.Members[1] = row.Members[0]
			case "nil":
				row.Members[0] = uuid.Nil
			case "wrong_binding":
				row.Binding.Caller = "other"
			case "wrong_expiry":
				row.ExpiresAt = row.ExpiresAt.Add(time.Second)
			}
			s.rows[id] = row
			if _, e := u.Execute(context.Background(), directoryCaller, r); e == nil {
				t.Fatal("malformed population accepted")
			}
		})
	}
}
