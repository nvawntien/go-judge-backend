package quiz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

const (
	contentID  = "20000000-0000-4000-8000-000000000001"
	quizID     = "10000000-0000-4000-8000-000000000001"
	revisionID = "10000000-0000-4000-8000-000000000002"
	attemptID  = "10000000-0000-4000-8000-000000000003"
	userID     = "10000000-0000-4000-8000-000000000004"
	otherID    = "10000000-0000-4000-8000-000000000005"
)

var instant = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

func revision(t *testing.T, id, content string, correct int, explanation string) reviewlifecycle.QuizRevision {
	t.Helper()
	r, err := reviewlifecycle.NewQuizRevision(id, content, 1, "dsa", "Which option?", []string{"first", "second", "third", "fourth"}, correct, explanation)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func input() Answer {
	return Answer{Actor: Actor{UserID: userID, Role: rbac.RoleUser}, QuizID: quizID, RevisionID: revisionID, AttemptID: attemptID, SelectedOption: 2}
}

// ownerDouble is a protocol double ONLY. Retained maps across Service instances
// do not prove process restart durability, database isolation or Outbox delivery.
type ownerDouble struct {
	hook                                                           func(string)
	mu                                                             sync.Mutex
	snapshot                                                       Snapshot
	history                                                        map[string]reviewlifecycle.QuizRevision
	receipts                                                       map[string]Receipt
	intents                                                        []AnsweredData
	readErr, currentErr, findErr, revisionErr, writeErr, commitErr error
	uncertain                                                      bool
	reads, transactions, inserts                                   int
}

func owner(t *testing.T) *ownerDouble {
	r := revision(t, revisionID, contentID, 2, "ORIGINAL PRIVATE EXPLANATION")
	return &ownerDouble{snapshot: Snapshot{QuizID: quizID, ContentID: contentID, Published: true, Track: contenttrack.DSA, Revision: r}, history: map[string]reviewlifecycle.QuizRevision{revisionID: r}, receipts: map[string]Receipt{}}
}
func (o *ownerDouble) Current(context.Context, string) (Snapshot, error) {
	o.reads++
	if o.hook != nil {
		o.hook("read")
	}
	return o.snapshot, o.readErr
}
func (o *ownerDouble) WithQuiz(ctx context.Context, _ string, fn func(AttemptTx) error) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.transactions++
	receipts := make(map[string]Receipt, len(o.receipts))
	for k, v := range o.receipts {
		receipts[k] = v
	}
	tx := &txDouble{o: o, receipts: receipts, intents: append([]AnsweredData(nil), o.intents...)}
	if err := fn(tx); err != nil {
		return err
	}
	if o.commitErr != nil && !o.uncertain {
		return o.commitErr
	}
	o.receipts = tx.receipts
	o.intents = tx.intents
	if o.hook != nil {
		o.hook("commit")
	}
	return o.commitErr
}

type txDouble struct {
	o        *ownerDouble
	receipts map[string]Receipt
	intents  []AnsweredData
}

func (tx *txDouble) Current(context.Context) (Snapshot, error) {
	if tx.o.hook != nil {
		tx.o.hook("current")
	}
	return tx.o.snapshot, tx.o.currentErr
}
func (tx *txDouble) FindAttempt(_ context.Context, id string) (Receipt, bool, error) {
	r, ok := tx.receipts[id]
	if tx.o.hook != nil {
		tx.o.hook("find")
	}
	return r, ok, tx.o.findErr
}
func (tx *txDouble) Revision(_ context.Context, id string) (reviewlifecycle.QuizRevision, error) {
	if tx.o.hook != nil {
		tx.o.hook("historical")
	}
	return tx.o.history[id], tx.o.revisionErr
}
func (tx *txDouble) InsertAttemptAndEnqueue(_ context.Context, r Receipt) error {
	tx.o.inserts++
	if _, found := tx.receipts[r.AttemptID]; found {
		return ErrConflict
	}
	tx.receipts[r.AttemptID] = r
	tx.intents = append(tx.intents, r.EventData())
	if tx.o.hook != nil {
		tx.o.hook("write")
	}
	return tx.o.writeErr
}
func service(o *ownerDouble) *Service { return New(o, o, func() time.Time { return instant }) }
func expectError(t *testing.T, got, want error) {
	t.Helper()
	if got != want {
		t.Fatalf("error = %v, want %v", got, want)
	}
}
func assertKeys(t *testing.T, v any, keys ...string) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err = json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if len(m) != len(keys) {
		t.Fatalf("unexpected fields: %s", b)
	}
	for _, key := range keys {
		if _, ok := m[key]; !ok {
			t.Fatalf("missing %s in %s", key, b)
		}
	}
	return string(b)
}
func assertNoResult(t *testing.T, r Result) {
	t.Helper()
	if r != (Result{}) {
		t.Fatalf("failure leaked result/feedback: %+v", r)
	}
}

func TestPublishedReadProjectionAndSecrecy(t *testing.T) {
	for _, actor := range []Actor{{}, input().Actor, {UserID: userID, Role: rbac.RoleModerator}, {UserID: userID, Role: rbac.RoleAdmin}} {
		o := owner(t)
		d, err := service(o).Read(context.Background(), actor, quizID)
		if err != nil {
			t.Fatal(err)
		}
		if d.Options != o.snapshot.Revision.Options() || d.Question != o.snapshot.Revision.Question() {
			t.Fatal("wrong projection")
		}
		body := assertKeys(t, d, "quiz_id", "revision_id", "track", "question", "options")
		if strings.Contains(body, "PRIVATE") || strings.Contains(body, "correct") || strings.Contains(body, "explanation") {
			t.Fatal(body)
		}
	}
}
func TestEveryReadAndAnswerRequiresCurrentPublicationAndContainment(t *testing.T) {
	for _, role := range []rbac.Role{rbac.RoleUser, rbac.RoleModerator, rbac.RoleAdmin} {
		for _, state := range []struct {
			name      string
			published bool
			track     contenttrack.Track
		}{{"hidden/deleted", false, contenttrack.DSA}, {"premium", true, contenttrack.BeyondLeetcode}, {"unknown", true, "corrupt"}, {"missing", true, ""}, {"reserved", true, "system-design"}} {
			t.Run(string(role)+"/"+state.name, func(t *testing.T) {
				o := owner(t)
				o.snapshot.Published = state.published
				o.snapshot.Track = state.track
				in := input()
				in.Actor.Role = role
				in.Actor.PremiumUntil = instant.Add(time.Hour)
				d, err := service(o).Read(context.Background(), in.Actor, quizID)
				expectError(t, err, ErrNotFound)
				if d != (Detail{}) {
					t.Fatal("denied detail leaked")
				}
				r, err := service(o).Evaluate(context.Background(), in)
				expectError(t, err, ErrNotFound)
				assertNoResult(t, r)
				if o.inserts != 0 {
					t.Fatal("denied write")
				}
			})
		}
	}
}
func TestAccessExpiryUsesCurrentClockAndPreservesDSAContainment(t *testing.T) {
	o := owner(t)
	now := instant
	calls := 0
	s := New(o, o, func() time.Time { calls++; return now })
	in := input()
	in.Actor.PremiumUntil = instant.Add(time.Second)
	if _, err := s.Read(context.Background(), in.Actor, quizID); err != nil {
		t.Fatal(err)
	}
	now = in.Actor.PremiumUntil
	if _, err := s.Evaluate(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("clock calls %d", calls)
	}
	// DSA stays free at expiry. Exact premium policy boundary is checked separately
	// because temporary containment forbids successful premium reads even before it.
	for _, delta := range []time.Duration{-time.Nanosecond, 0, time.Nanosecond} {
		now = in.Actor.PremiumUntil.Add(delta)
		want := contenttrack.Teaser
		if delta < 0 {
			want = contenttrack.Full
		}
		if got := contenttrack.TrackAccess(contenttrack.BeyondLeetcode, in.Actor.Role, in.Actor.PremiumUntil, now); got != want {
			t.Fatalf("expiry %v: %v", delta, got)
		}
		o.snapshot.Track = contenttrack.BeyondLeetcode
		_, err := s.Read(context.Background(), in.Actor, quizID)
		expectError(t, err, ErrNotFound)
		r, err := s.Evaluate(context.Background(), in)
		expectError(t, err, ErrNotFound)
		assertNoResult(t, r)
	}
	if o.inserts != 1 {
		t.Fatal("premium write or replay bypass")
	}
}
func TestMalformedIDsAndOptionsNeverReachOwner(t *testing.T) {
	bad := []string{"", "not-a-uuid", "00000000-0000-0000-0000-000000000000", "10000000000040008000000000000001", "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA", " " + quizID}
	for field := 0; field < 3; field++ {
		for _, id := range bad {
			o := owner(t)
			in := input()
			switch field {
			case 0:
				in.QuizID = id
			case 1:
				in.RevisionID = id
			case 2:
				in.AttemptID = id
			}
			r, err := service(o).Evaluate(context.Background(), in)
			expectError(t, err, ErrInvalid)
			assertNoResult(t, r)
			if o.transactions != 0 {
				t.Fatal("invalid ID reached owner")
			}
		}
	}
	for _, option := range []int{-1, 0, 5, 100} {
		o := owner(t)
		in := input()
		in.SelectedOption = option
		r, err := service(o).Evaluate(context.Background(), in)
		expectError(t, err, ErrInvalid)
		assertNoResult(t, r)
		if o.transactions != 0 {
			t.Fatal("invalid option reached owner")
		}
	}
	for _, id := range bad {
		o := owner(t)
		_, err := service(o).Read(context.Background(), Actor{}, id)
		expectError(t, err, ErrInvalid)
		if o.reads != 0 {
			t.Fatal("invalid ID reached reader")
		}
	}
}
func TestOnlyTrustedSupportedAuthenticatedActorsAnswer(t *testing.T) {
	for _, a := range []Actor{{}, {UserID: userID}, {Role: rbac.RoleUser}, {UserID: "bad", Role: rbac.RoleUser}, {UserID: userID, Role: "contributor"}, {PremiumUntil: instant.Add(time.Hour)}} {
		o := owner(t)
		in := input()
		in.Actor = a
		r, err := service(o).Evaluate(context.Background(), in)
		expectError(t, err, ErrUnauthenticated)
		assertNoResult(t, r)
		if o.transactions != 0 {
			t.Fatal("untrusted actor reached owner")
		}
		if a != (Actor{}) {
			_, err = service(o).Read(context.Background(), a, quizID)
			expectError(t, err, ErrUnauthenticated)
			if o.reads != 0 {
				t.Fatal("malformed actor reached reader")
			}
		}
	}
}
func TestEvaluateAuthoritativeRevisionAllOptionsAndEventSecrecy(t *testing.T) {
	for option := 1; option <= 4; option++ {
		o := owner(t)
		in := input()
		in.SelectedOption = option
		r, err := service(o).Evaluate(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		if r.Correct != (option == 2) || r.CorrectOption != 2 || r.Explanation != "ORIGINAL PRIVATE EXPLANATION" {
			t.Fatal("not graded/projected from authoritative revision")
		}
		assertKeys(t, r, "quiz_attempt_id", "quiz_id", "revision_id", "selected_option", "correct", "correct_option", "explanation")
		if len(o.receipts) != 1 || len(o.intents) != 1 {
			t.Fatal("missing attempt/event intent")
		}
		data := assertKeys(t, o.intents[0], "user_id", "quiz_id", "quiz_attempt_id", "correct", "track")
		if strings.Contains(data, "PRIVATE") || strings.Contains(data, "explanation") || strings.Contains(data, "selected_option") || strings.Contains(data, "correct_option") {
			t.Fatal(data)
		}
		if o.intents[0].Correct != r.Correct || o.intents[0].AttemptID != attemptID || o.intents[0].Track != contenttrack.DSA {
			t.Fatal("event data mismatch")
		}
	}
}
func TestNewAttemptRejectsStaleRevisionAndReplayReturnsOriginalFeedback(t *testing.T) {
	o := owner(t)
	in := input()
	s := service(o)
	original, err := s.Evaluate(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	o.snapshot.Revision = revision(t, otherID, contentID, 1, "REPLACEMENT EXPLANATION")
	o.history[otherID] = o.snapshot.Revision
	fresh := in
	fresh.AttemptID = otherID
	r, err := s.Evaluate(context.Background(), fresh)
	expectError(t, err, ErrConflict)
	assertNoResult(t, r)
	if o.inserts != 1 {
		t.Fatal("stale write")
	}
	// New service has no local replay state. Retained double is not DB evidence.
	replay, err := service(o).Evaluate(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if replay != original || o.inserts != 1 || len(o.intents) != 1 {
		t.Fatal("replay regraded or leaked replacement feedback")
	}
	fresh.RevisionID = otherID
	r, err = s.Evaluate(context.Background(), fresh)
	if err != nil {
		t.Fatal(err)
	}
	if r.Correct || r.CorrectOption != 1 || r.Explanation != "REPLACEMENT EXPLANATION" {
		t.Fatal("fresh revision ignored")
	}
}
func TestReplayConflictsBindEntireInputAndRevealNothing(t *testing.T) {
	mutations := map[string]func(*Answer){"actor": func(in *Answer) { in.Actor.UserID = otherID }, "quiz": func(in *Answer) { in.QuizID = otherID }, "revision": func(in *Answer) { in.RevisionID = otherID }, "option": func(in *Answer) { in.SelectedOption = 1 }}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			o := owner(t)
			s := service(o)
			in := input()
			if _, err := s.Evaluate(context.Background(), in); err != nil {
				t.Fatal(err)
			}
			mutate(&in)
			if name == "quiz" {
				o.snapshot.QuizID = otherID
			}
			r, err := s.Evaluate(context.Background(), in)
			expectError(t, err, ErrConflict)
			assertNoResult(t, r)
			if o.inserts != 1 || len(o.intents) != 1 {
				t.Fatal("conflict wrote result")
			}
		})
	}
}
func TestReplaySuppressedAfterPublicationOrAccessLoss(t *testing.T) {
	for _, hide := range []bool{false, true} {
		o := owner(t)
		s := service(o)
		in := input()
		if _, err := s.Evaluate(context.Background(), in); err != nil {
			t.Fatal(err)
		}
		if hide {
			o.snapshot.Published = false
		} else {
			o.snapshot.Track = contenttrack.BeyondLeetcode
			in.Actor.PremiumUntil = instant
		}
		r, err := s.Evaluate(context.Background(), in)
		expectError(t, err, ErrNotFound)
		assertNoResult(t, r)
		if o.inserts != 1 {
			t.Fatal("saved result bypassed access")
		}
	}
}
func TestCorruptAuthoritativeStateFailsClosed(t *testing.T) {
	for _, rev := range []reviewlifecycle.QuizRevision{{}, revision(t, revisionID, otherID, 2, "wrong content")} {
		o := owner(t)
		o.snapshot.Revision = rev
		d, err := service(o).Read(context.Background(), Actor{}, quizID)
		expectError(t, err, ErrUnavailable)
		if d != (Detail{}) {
			t.Fatal("corrupt detail leaked")
		}
		r, err := service(o).Evaluate(context.Background(), input())
		expectError(t, err, ErrUnavailable)
		assertNoResult(t, r)
		if o.inserts != 0 {
			t.Fatal("corrupt content graded")
		}
	}
	for _, corrupt := range []string{"missing history", "wrong historical identity", "changed historical key", "wrong saved track", "wrong saved result"} {
		t.Run(corrupt, func(t *testing.T) {
			o := owner(t)
			s := service(o)
			in := input()
			if _, err := s.Evaluate(context.Background(), in); err != nil {
				t.Fatal(err)
			}
			saved := o.receipts[attemptID]
			switch corrupt {
			case "missing history":
				delete(o.history, revisionID)
			case "wrong historical identity":
				o.history[revisionID] = revision(t, otherID, contentID, 2, "wrong")
			case "changed historical key":
				o.history[revisionID] = revision(t, revisionID, contentID, 1, "wrong")
			case "wrong saved track":
				saved.Track = contenttrack.BeyondLeetcode
			case "wrong saved result":
				saved.Correct = false
			}
			o.receipts[attemptID] = saved
			r, err := s.Evaluate(context.Background(), in)
			expectError(t, err, ErrUnavailable)
			assertNoResult(t, r)
			if o.inserts != 1 {
				t.Fatal("corrupt saved result written")
			}
		})
	}
}
func TestSanitizedErrorsAndRollbackNeverReturnFeedback(t *testing.T) {
	secret := errors.New("PRIVATE EXPLANATION SQL credentials answer key")
	for _, stage := range []string{"read", "current", "find", "historical", "write", "commit"} {
		t.Run(stage, func(t *testing.T) {
			o := owner(t)
			s := service(o)
			in := input()
			switch stage {
			case "read":
				o.readErr = secret
				d, err := s.Read(context.Background(), Actor{}, quizID)
				expectError(t, err, ErrUnavailable)
				if d != (Detail{}) {
					t.Fatal("read leaked")
				}
				return
			case "current":
				o.currentErr = secret
			case "find":
				o.findErr = secret
			case "historical":
				if _, err := s.Evaluate(context.Background(), in); err != nil {
					t.Fatal(err)
				}
				o.revisionErr = secret
			case "write":
				o.writeErr = secret
			case "commit":
				o.commitErr = secret
			}
			r, err := s.Evaluate(context.Background(), in)
			expectError(t, err, ErrUnavailable)
			assertNoResult(t, r)
			want := 0
			if stage == "historical" {
				want = 1
			}
			if len(o.receipts) != want || len(o.intents) != want {
				t.Fatal("partial attempt/intent left")
			}
		})
	}
	o := owner(t)
	o.readErr = fmt.Errorf("secret SQL: %w", ErrNotFound)
	_, err := service(o).Read(context.Background(), Actor{}, quizID)
	expectError(t, err, ErrNotFound)
}
func TestAmbiguousCommitSameAttemptRecoversOriginalFeedback(t *testing.T) {
	o := owner(t)
	in := input()
	o.commitErr = errors.New("commit acknowledgement lost")
	o.uncertain = true
	r, err := service(o).Evaluate(context.Background(), in)
	expectError(t, err, ErrUnavailable)
	assertNoResult(t, r)
	if len(o.receipts) != 1 || len(o.intents) != 1 {
		t.Fatal("bad uncertain protocol")
	}
	o.commitErr = nil
	r, err = service(o).Evaluate(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Correct || r.CorrectOption != 2 || r.Explanation != "ORIGINAL PRIVATE EXPLANATION" || o.inserts != 1 || len(o.intents) != 1 {
		t.Fatal("retry duplicated or lost original feedback")
	}
}
func TestConcurrentSameAttemptProtocolDouble(t *testing.T) {
	o := owner(t)
	s := service(o)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := s.Evaluate(context.Background(), input())
			if err != nil || !r.Correct {
				t.Errorf("%+v %v", r, err)
			}
		}()
	}
	wg.Wait()
	if o.inserts != 1 || len(o.intents) != 1 {
		t.Fatal("duplicate intent in serialized double")
	}
}
func TestMissingDependenciesRemainUnavailable(t *testing.T) {
	o := owner(t)
	for _, s := range []*Service{nil, New(nil, nil, nil), New(nil, o, func() time.Time { return instant }), New(o, nil, func() time.Time { return instant }), New(o, o, nil)} {
		if s == nil || s.reader == nil || s.now == nil {
			_, err := s.Read(context.Background(), Actor{}, quizID)
			expectError(t, err, ErrUnavailable)
		}
		if s == nil || s.attempts == nil || s.now == nil {
			r, err := s.Evaluate(context.Background(), input())
			expectError(t, err, ErrUnavailable)
			assertNoResult(t, r)
		}
	}
}

func TestPublicQuizAndInternalContentIdentityAreDistinct(t *testing.T) {
	o := owner(t)
	if o.snapshot.QuizID == o.snapshot.ContentID {
		t.Fatal("fixture must use distinct public and internal identities")
	}
	d, err := service(o).Read(context.Background(), Actor{}, quizID)
	if err != nil || d.QuizID != quizID || o.snapshot.Revision.ContentID() != contentID {
		t.Fatalf("association: %+v %v", d, err)
	}
	for _, kind := range []string{"wrong public quiz", "invalid public quiz", "wrong anchor", "invalid anchor"} {
		t.Run(kind, func(t *testing.T) {
			o := owner(t)
			switch kind {
			case "wrong public quiz":
				o.snapshot.QuizID = otherID
			case "invalid public quiz":
				o.snapshot.QuizID = "invalid"
			case "wrong anchor":
				o.snapshot.ContentID = otherID
			case "invalid anchor":
				o.snapshot.ContentID = "invalid"
			}
			d, err := service(o).Read(context.Background(), Actor{}, quizID)
			expectError(t, err, ErrUnavailable)
			if d != (Detail{}) {
				t.Fatal("bad identity leaked detail")
			}
			r, err := service(o).Evaluate(context.Background(), input())
			expectError(t, err, ErrUnavailable)
			assertNoResult(t, r)
			if o.inserts != 0 {
				t.Fatal("bad identity graded")
			}
		})
	}
	o = owner(t)
	s := service(o)
	if _, err = s.Evaluate(context.Background(), input()); err != nil {
		t.Fatal(err)
	}
	// A historical revision for the public ID, instead of the internal anchor,
	// must never supply feedback to a replay.
	o.history[revisionID] = revision(t, revisionID, quizID, 2, "WRONG ANCHOR EXPLANATION")
	r, err := s.Evaluate(context.Background(), input())
	expectError(t, err, ErrUnavailable)
	assertNoResult(t, r)
}

func TestCanceledEntryDoesNotInvokeIgnoringCancelOwner(t *testing.T) {
	o := owner(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d, err := service(o).Read(ctx, Actor{}, quizID)
	expectError(t, err, ErrUnavailable)
	if d != (Detail{}) {
		t.Fatal("canceled detail leaked")
	}
	r, err := service(o).Evaluate(ctx, input())
	expectError(t, err, ErrUnavailable)
	assertNoResult(t, r)
	if o.reads != 0 || o.transactions != 0 {
		t.Fatal("canceled entry reached ignoring-cancel adapter")
	}
}

func TestCancellationAfterIgnoringCancelStorageSuppressesSuccess(t *testing.T) {
	for _, stage := range []string{"read", "current", "find", "historical", "write", "commit"} {
		t.Run(stage, func(t *testing.T) {
			o := owner(t)
			s := service(o)
			in := input()
			if stage == "historical" {
				if _, err := s.Evaluate(context.Background(), in); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			o.hook = func(where string) {
				if where == stage {
					cancel()
				}
			}
			if stage == "read" {
				d, err := s.Read(ctx, Actor{}, quizID)
				expectError(t, err, ErrUnavailable)
				if d != (Detail{}) {
					t.Fatal("canceled detail leaked")
				}
				return
			}
			r, err := s.Evaluate(ctx, in)
			expectError(t, err, ErrUnavailable)
			assertNoResult(t, r)
			if stage == "commit" {
				// Cancellation after a confirmed storage write is uncertain to the caller.
				// Retry only the same identity; recover once, with exact retained feedback.
				o.hook = nil
				r, err = service(o).Evaluate(context.Background(), in)
				if err != nil {
					t.Fatal(err)
				}
				if r.CorrectOption != 2 || r.Explanation != "ORIGINAL PRIVATE EXPLANATION" || o.inserts != 1 || len(o.intents) != 1 {
					t.Fatal("canceled-commit retry did not recover same attempt")
				}
			} else if stage != "historical" && (len(o.receipts) != 0 || len(o.intents) != 0) {
				t.Fatal("callback cancellation left partial transaction")
			}
		})
	}
}

func TestReadCancellationImmediatelyBeforeProjection(t *testing.T) {
	o := owner(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := New(o, o, func() time.Time { cancel(); return instant })
	d, err := s.Read(ctx, Actor{}, quizID)
	expectError(t, err, ErrUnavailable)
	if d != (Detail{}) {
		t.Fatal("pre-return cancellation leaked detail")
	}
}

func TestPremiumQuizReadGradeAndReplayAtExpiry(t *testing.T) {
	o := owner(t)
	r, err := reviewlifecycle.NewQuizRevision(revisionID, contentID, 1, "beyond-leetcode", "Question", []string{"A", "B", "C", "D"}, 2, "Private explanation")
	if err != nil {
		t.Fatal(err)
	}
	o.snapshot.Track, o.snapshot.Revision = contenttrack.BeyondLeetcode, r
	o.history[revisionID] = r
	in := input()
	now := instant
	s := New(o, o, func() time.Time { return now })
	for _, actor := range []Actor{{}, in.Actor} {
		d, err := s.Read(context.Background(), actor, quizID)
		if !errors.Is(err, ErrNotFound) || d != (Detail{}) {
			t.Fatal("locked read")
		}
	}
	in.Actor.PremiumUntil = instant.Add(time.Minute)
	d, err := s.Read(context.Background(), in.Actor, quizID)
	if err != nil || d.Track != contenttrack.BeyondLeetcode || d.Question != "Question" {
		t.Fatalf("paid read %v", err)
	}
	if _, err = s.Evaluate(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	now = in.Actor.PremiumUntil
	result, err := s.Evaluate(context.Background(), in)
	expectError(t, err, ErrNotFound)
	assertNoResult(t, result)
	if o.inserts != 1 {
		t.Fatal("unexpected durable attempts")
	}
}
