package community

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type moderatorReadDouble struct {
	rows   []ModeratorRecord
	record ModeratorRecord
	err    error
	calls  int
	limit  int
	after  *ReviewCursor
	cancel context.CancelFunc
}

func (s *moderatorReadDouble) Queue(_ context.Context, after *ReviewCursor, limit int) ([]ModeratorRecord, error) {
	s.calls++
	s.after = after
	s.limit = limit
	if s.cancel != nil {
		s.cancel()
	}
	return s.rows, s.err
}
func (s *moderatorReadDouble) Detail(context.Context, string) (ModeratorRecord, error) {
	s.calls++
	if s.cancel != nil {
		s.cancel()
	}
	return s.record, s.err
}
func moderatorRecord(t *testing.T) ModeratorRecord {
	t.Helper()
	r := ModeratorRecord{ReviewID: uuid.NewString(), ContentID: uuid.NewString(), RevisionID: uuid.NewString(), QuizID: uuid.NewString(), Kind: reviewlifecycle.Quiz, State: reviewlifecycle.Pending, Track: contenttrack.DSA, PendingAt: time.Date(2026, 12, 13, 1, 2, 3, 123456000, time.UTC), Consistent: true}
	q, err := reviewlifecycle.NewQuizRevision(r.RevisionID, r.ContentID, 1, "dsa", "private submitted question", []string{"a", "b", "c", "d"}, 2, "private submitted explanation")
	if err != nil {
		t.Fatal(err)
	}
	r.Quiz = &q
	return r
}
func TestModeratorReadsAuthorizeBeforeStorage(t *testing.T) {
	for _, actor := range []Actor{{}, {ID: uuid.NewString(), Role: rbac.RoleUser}, {ID: uuid.NewString(), Role: "spoofed"}} {
		s := &moderatorReadDouble{}
		u := NewModeratorReads(s)
		if _, err := u.Queue(context.Background(), actor, 20, ""); err == nil {
			t.Fatal("queue authorized")
		}
		if _, err := u.Detail(context.Background(), actor, uuid.NewString()); err == nil {
			t.Fatal("detail authorized")
		}
		if s.calls != 0 {
			t.Fatal("unauthorized storage read")
		}
	}
}
func TestModeratorReadsActionsAndExactPrivateRevision(t *testing.T) {
	actor := Actor{ID: uuid.NewString(), Role: rbac.RoleModerator}
	for _, state := range []reviewlifecycle.State{reviewlifecycle.Pending, reviewlifecycle.Claimed, reviewlifecycle.Decided} {
		for _, mine := range []bool{false, true} {
			r := moderatorRecord(t)
			r.State = state
			if state != reviewlifecycle.Pending {
				r.ClaimedBy = uuid.NewString()
				if mine {
					r.ClaimedBy = actor.ID
				}
			}
			if state == reviewlifecycle.Decided {
				r.DecisionID = uuid.NewString()
			}
			s := &moderatorReadDouble{record: r}
			d, err := NewModeratorReads(s).Detail(context.Background(), actor, r.ReviewID)
			if err != nil {
				t.Fatal(err)
			}
			if d.Review.CanClaim != (state == reviewlifecycle.Pending) || d.Review.CanDecide != (state == reviewlifecycle.Claimed && mine) {
				t.Fatalf("wrong actions: %+v", d.Review)
			}
			if state == reviewlifecycle.Decided {
				if d.Quiz != nil || d.DecisionID == nil || *d.DecisionID != r.DecisionID {
					t.Fatal("terminal disclosure or lost receipt")
				}
			} else if d.Quiz == nil || d.Quiz.CorrectOption != 2 || d.Quiz.Question != r.Quiz.Question() {
				t.Fatal("lost exact submitted payload")
			}
			b, _ := json.Marshal(d)
			if strings.Contains(string(b), r.ClaimedBy) && r.ClaimedBy != "" {
				t.Fatal("staff identity disclosed")
			}
		}
	}
}
func TestModeratorQueueBoundedCursorAndPrivacy(t *testing.T) {
	a := Actor{ID: uuid.NewString(), Role: rbac.RoleAdmin}
	r1 := moderatorRecord(t)
	r2 := moderatorRecord(t)
	r2.PendingAt = r1.PendingAt.Add(time.Microsecond)
	s := &moderatorReadDouble{rows: []ModeratorRecord{r1, r2}}
	u := NewModeratorReads(s)
	p, err := u.Queue(context.Background(), a, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.NextCursor == nil || s.limit != 2 {
		t.Fatal("unbounded or missing lookahead")
	}
	b, _ := json.Marshal(p)
	for _, private := range []string{"question", "correct_option", "explanation", r1.Quiz.Question(), r1.Quiz.Explanation()} {
		if strings.Contains(string(b), private) {
			t.Fatal("queue payload leak")
		}
	}
	s.rows = []ModeratorRecord{r2}
	p2, err := u.Queue(context.Background(), a, 1, *p.NextCursor)
	if err != nil || len(p2.Items) != 1 || p2.NextCursor != nil || s.after == nil || s.after.ReviewID != r1.ReviewID || !s.after.PendingAt.Equal(r1.PendingAt) {
		t.Fatal("cursor lost exact position", err)
	}
	for _, bad := range []string{"invalid", strings.Repeat("x", 129), base64.RawURLEncoding.EncodeToString([]byte("2026-12-13T01:02:03+00:00|" + r1.ReviewID))} {
		if _, err := u.Queue(context.Background(), a, 20, bad); !errors.Is(err, reviewlifecycle.ErrInvalid) {
			t.Fatal("bad cursor accepted")
		}
	}
	for _, n := range []int{0, -1, 101} {
		if _, err := u.Queue(context.Background(), a, n, ""); !errors.Is(err, reviewlifecycle.ErrInvalid) {
			t.Fatal("bad limit accepted")
		}
	}
}
func TestModeratorReadsCorruptionAndCancellationFailClosed(t *testing.T) {
	a := Actor{ID: uuid.NewString(), Role: rbac.RoleModerator}
	ctx := context.Background()
	for _, change := range []func(*ModeratorRecord){func(r *ModeratorRecord) { r.Consistent = false }, func(r *ModeratorRecord) { r.Kind = reviewlifecycle.Problem }, func(r *ModeratorRecord) { r.State = reviewlifecycle.Superseded }, func(r *ModeratorRecord) { r.Track = contenttrack.BeyondLeetcode }, func(r *ModeratorRecord) { r.Quiz = nil }, func(r *ModeratorRecord) { r.RevisionID = uuid.NewString() }, func(r *ModeratorRecord) { r.ClaimedBy = uuid.NewString() }} {
		r := moderatorRecord(t)
		change(&r)
		s := &moderatorReadDouble{record: r}
		if _, err := NewModeratorReads(s).Detail(ctx, a, r.ReviewID); !errors.Is(err, reviewlifecycle.ErrUnavailable) {
			t.Fatalf("corrupt detail returned: %v", err)
		}
	}
	r := moderatorRecord(t)
	s := &moderatorReadDouble{rows: []ModeratorRecord{r, r}}
	if _, err := NewModeratorReads(s).Queue(ctx, a, 2, ""); !errors.Is(err, reviewlifecycle.ErrUnavailable) {
		t.Fatal("duplicate cursor accepted")
	}
	s = &moderatorReadDouble{err: errors.New("private storage diagnostic")}
	if _, err := NewModeratorReads(s).Detail(ctx, a, r.ReviewID); err != reviewlifecycle.ErrUnavailable {
		t.Fatal("raw storage error exposed")
	}
	s.err = domain.ErrProblemNotFound
	if _, err := NewModeratorReads(s).Detail(ctx, a, r.ReviewID); err != domain.ErrProblemNotFound {
		t.Fatal("not found lost")
	}
	c, cancel := context.WithCancel(ctx)
	s = &moderatorReadDouble{record: r, cancel: cancel}
	if _, err := NewModeratorReads(s).Detail(c, a, r.ReviewID); !errors.Is(err, context.Canceled) {
		t.Fatal("success after canceled read")
	}
}
