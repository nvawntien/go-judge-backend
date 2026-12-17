package practice

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/usecase/learning"
	"go-judge-system/services/learning/internal/domain"
)

type testSession struct {
	sarama.ConsumerGroupSession
	marked int
}

func (s *testSession) Claims() map[string][]int32 {
	return map[string][]int32{submissionTopic: {0}}
}
func (s *testSession) Context() context.Context                    { return context.Background() }
func (s *testSession) MarkMessage(*sarama.ConsumerMessage, string) { s.marked++ }

type assignedBoth struct{ *testSession }

func (s assignedBoth) Claims() map[string][]int32 {
	return map[string][]int32{SubmissionTopic: {0}, QuizTopic: {0}}
}

type testClaim struct {
	sarama.ConsumerGroupClaim
	topic    string
	messages chan *sarama.ConsumerMessage
}

func (c testClaim) Messages() <-chan *sarama.ConsumerMessage { return c.messages }
func (c testClaim) Topic() string                            { return c.topic }
func (c testClaim) Partition() int32                         { return 0 }

type activityGrades struct{ unavailable bool }

func (g *activityGrades) Difficulty(_ context.Context, item domain.Item, track contenttrack.Track, reservation string) (string, error) {
	if reservation != "" && reservation != contestID {
		return "", domain.ErrActivity
	}
	if !g.unavailable && track == contenttrack.BeyondLeetcode && item.Kind == domain.Problem && item.ID == "25" {
		return "easy", nil
	}
	if g.unavailable || track != contenttrack.DSA {
		return "", domain.ErrNotFound
	}
	if item.Kind == domain.Quiz && item.ID == quizID {
		return "medium", nil
	}
	if item.Kind == domain.Problem && item.ID == "23" {
		return "hard", nil
	}
	return "", domain.ErrActivity
}

func TestCreditCutover(t *testing.T) {
	port := os.Getenv("LEARNING_CREDIT_FIXTURE_PORT")
	if port == "" {
		t.Skip("requires disposable credit fixture")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		t.Fatal("invalid fixture")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("pgx", fmt.Sprintf("host=127.0.0.1 port=%d dbname=learning_credit_test user=credit_fixture sslmode=disable", n))
	must(err)
	defer db.Close()
	var safe bool
	must(db.QueryRow(`SELECT current_database()='learning_credit_test' AND current_user='credit_fixture' AND NOT rolsuper AND shobj_description(oid_db,'pg_database')='disposable credit integration' AND NOT EXISTS(SELECT FROM learning_roadmaps) FROM pg_roles CROSS JOIN (SELECT oid AS oid_db FROM pg_database WHERE datname=current_database()) d WHERE rolname=current_user`).Scan(&safe))
	if !safe {
		t.Fatal("wrong fixture")
	}
	ctx := context.Background()
	store, err := postgres.NewCreditStore(db)
	must(err)
	svc := learning.NewService(store)
	staff := domain.Actor{UserID: "author", Role: rbac.RoleModerator}
	alice := domain.Actor{UserID: userID, Role: rbac.RoleUser}
	node := domain.Node{ID: "a", Reading: "Read", Title: "First", Practice: []domain.Item{{Kind: domain.Problem, ID: "17"}}}
	d := dto.Definition{ID: "r", Title: "R", Track: contenttrack.DSA, Published: true, Nodes: []domain.Node{node}}
	must(svc.Create(ctx, staff, d))
	must(svc.MarkReading(ctx, alice, "r", "a", time.Now))
	d.ID = "second"
	must(svc.Create(ctx, staff, d))
	rec := submission("42", "17", "accepted")
	sum := sha256.Sum256([]byte(rec.value))
	row := HistoryRow{Position: 1, Key: rec.key, EventID: eventID, AttemptID: attemptID, Value: []byte(rec.value), Digest: sum[:]}
	h := Handler{Projection: learning.NewPracticeProjection(store)}
	session := new(testSession)
	send := func(r record) error {
		ch := make(chan *sarama.ConsumerMessage, 1)
		ch <- &sarama.ConsumerMessage{Topic: r.topic, Key: []byte(r.key), Value: []byte(r.value)}
		close(ch)
		return h.ConsumeClaim(session, testClaim{topic: r.topic, messages: ch})
	}
	count := func(table string, want int) {
		t.Helper()
		var got int
		must(db.QueryRow("SELECT count(*) FROM " + table).Scan(&got))
		if got != want {
			t.Fatalf("%s = %d want %d", table, got, want)
		}
	}
	// Reading is already complete. A legacy solve here would suppress the
	// subsequent evidence-driven transition without recording its receipt.
	effects := func(want int) {
		t.Helper()
		for _, table := range []string{"learning_solved_items", "learning_practice_event_receipts", "learning_node_completions", "outbox_facts", "outbox_publications"} {
			count(table, want)
		}
	}
	if err := h.Projection.ApplySolved(ctx, userID, node.Practice[0]); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("legacy solve on credit store returned %v, want forbidden", err)
	}
	effects(0)
	// Faults use fixture-only revocations on a separate administrative connection.
	owner, err := sql.Open("pgx", fmt.Sprintf("host=127.0.0.1 port=%d dbname=learning_credit_test user=postgres sslmode=disable", n))
	must(err)
	defer owner.Close()
	for _, table := range []string{"learning_solved_items", "learning_node_completions", "outbox_publications", "learning_practice_event_receipts"} {
		_, err = owner.Exec("REVOKE INSERT ON " + table + " FROM credit_fixture")
		must(err)
		if send(rec) == nil || session.marked != 0 {
			t.Fatal("failed delivery acknowledged")
		}
		_, err = owner.Exec("GRANT INSERT ON " + table + " TO credit_fixture")
		must(err)
		effects(0)
	}
	h.SubmissionHistory = func(_ context.Context, after int64, limit int) ([]HistoryRow, error) {
		if limit != 100 {
			t.Fatal("wrong limit")
		}
		if after == 0 {
			return []HistoryRow{row}, nil
		}
		return nil, nil
	}
	must(h.Setup(session))
	if session.marked != 0 {
		t.Fatal("history recovery marked a live offset")
	}
	effects(1)
	var event string
	must(db.QueryRow("SELECT event_id FROM learning_node_completions").Scan(&event))
	store, err = postgres.NewCreditStore(db)
	must(err)
	h.Projection = learning.NewPracticeProjection(store)
	must(send(rec))
	if !errors.Is(send(submission("42", "18", "accepted")), domain.ErrConflict) || session.marked != 1 {
		t.Fatal("conflict advanced offset")
	}
	effects(1)
	var persisted string
	must(db.QueryRow("SELECT event_id FROM outbox_facts").Scan(&persisted))
	if persisted != event {
		t.Fatal("publication identity changed")
	}
	must(svc.MarkReading(ctx, alice, "second", "a", time.Now))
	must(svc.MarkReading(ctx, alice, "second", "a", time.Now))
	count("outbox_publications", 2)
	d.Nodes = []domain.Node{{ID: "fresh", Title: "New", Reading: "Other"}}
	must(svc.Update(ctx, staff, d))
	d.Nodes = []domain.Node{node}
	if svc.Update(ctx, staff, d) == nil {
		t.Fatal("retired ID reused")
	}
	count("learning_node_completions", 2)
	// Later failures and concurrent recovery must not revoke or inflate credit.
	wrong := submission("42", "17", "wrong_answer")
	wrong.value = strings.ReplaceAll(wrong.value, eventID, "a1111111-1111-4111-8111-111111111112")
	must(send(wrong))
	done := make(chan error, 1)
	go func() { _, err := h.recover(ctx, 0); done <- err }()
	must(send(rec))
	must(<-done)
	count("learning_solved_items", 1)
	count("outbox_publications", 2)
	count("learning_practice_event_receipts", 2)
	row.Position = 2
	if pos, err := h.recover(ctx, 0); err == nil || pos != 0 {
		t.Fatal("gap skipped")
	}
	row.Position = 1
	row.Digest = nil
	if pos, err := h.recover(ctx, 0); err == nil || pos != 0 {
		t.Fatal("digest ignored")
	}

	// A committed Quiz result and a non-Contest solve are both required.
	// The two owner contracts may reuse an attempt UUID across sources.
	mixed := domain.Node{ID: "both", Reading: "Practice", Title: "Mixed", Practice: []domain.Item{
		{Kind: domain.Problem, ID: "23"}, {Kind: domain.Quiz, ID: quizID},
	}}
	must(svc.Create(ctx, staff, dto.Definition{ID: "mixed", Title: "Mixed practice", Track: contenttrack.DSA, Published: true, Nodes: []domain.Node{mixed}}))
	must(svc.Follow(ctx, alice, "mixed", true, time.Now))
	must(svc.MarkReading(ctx, alice, "mixed", "both", time.Now))
	check := func(solved, complete int) {
		t.Helper()
		views, err := svc.Continue(ctx, alice, time.Now)
		must(err)
		if len(views) != 1 || views[0].Completed != complete || len(views[0].Nodes) != 1 || views[0].Nodes[0].SolvedPractice != solved || (views[0].Next == nil) != (complete == 1) {
			t.Fatalf("unexpected mixed progress: %+v", views)
		}
		count("outbox_publications", 2+complete)
		count("learning_node_completions", 2+complete)
	}
	accepted := replace(t, submission("43", "23", "accepted"), eventID, "a1111111-1111-4111-8111-111111111113")
	accepted = replace(t, accepted, attemptID, "c3333333-3333-4333-8333-333333333334")
	contest := replace(t, accepted, "a1111111-1111-4111-8111-111111111113", "a1111111-1111-4111-8111-111111111114")
	contest = replace(t, contest, "c3333333-3333-4333-8333-333333333334", "c3333333-3333-4333-8333-333333333335")
	contest = replace(t, contest, `"track":"dsa"`, `"track":"dsa","contest_id":"`+contestID+`","admitted_at":"`+occurred+`"`)
	must(send(contest))
	check(0, 0)
	correct := replace(t, quiz("true"), "beyond-leetcode", "dsa")
	// Broker bytes have no authority without the matching private owner record.
	owners := map[string]ReadPage{}
	activityDB, err := sql.Open("pgx", fmt.Sprintf("host=127.0.0.1 port=%d dbname=learning_activity_test user=activity_fixture sslmode=disable", n))
	must(err)
	defer activityDB.Close()
	must(activityDB.QueryRow(`SELECT current_database()='learning_activity_test' AND current_user='activity_fixture' AND NOT rolsuper AND shobj_description(d.oid,'pg_database')='disposable activity integration' FROM pg_roles r, pg_database d WHERE r.rolname=current_user AND d.datname=current_database()`).Scan(&safe))
	if !safe {
		t.Fatal("wrong activity fixture")
	}
	ledger := postgres.NewActivityLedger(activityDB)
	grades := &activityGrades{unavailable: true}
	checkXP := func(want int64) {
		t.Helper()
		at, err := time.Parse(time.RFC3339, occurred)
		must(err)
		summary, err := ledger.Achievements(ctx, uuid.MustParse(userID), at)
		must(err)
		if summary.XP != want || summary.Current != min(1, int(want)) {
			t.Fatalf("unexpected achievement %+v", summary)
		}
	}
	v := Verified{Projection: h.Projection, Owners: owners, Activity: learning.NewPracticeActivity(ledger, grades)}
	deliver := func(r record) error {
		ch := make(chan *sarama.ConsumerMessage, 1)
		ch <- &sarama.ConsumerMessage{Topic: r.topic, Key: []byte(r.key), Value: []byte(r.value)}
		close(ch)
		return v.ConsumeClaim(session, testClaim{topic: r.topic, messages: ch})
	}
	empty := func(context.Context, int64, int) ([]HistoryRow, error) { return nil, nil }
	owners[SubmissionTopic] = empty
	marked := session.marked
	if !errors.Is(deliver(accepted), domain.ErrConflict) || session.marked != marked {
		t.Fatal("unconfirmed broker record marked")
	}
	check(0, 0)
	for _, r := range []record{accepted, correct} {
		f, err := decode(r)
		must(err)
		sum := sha256.Sum256([]byte(r.value))
		owners[r.topic] = func(_ context.Context, after int64, _ int) ([]HistoryRow, error) {
			if after > 0 {
				return nil, nil
			}
			return []HistoryRow{{Position: 1, Key: r.key, EventID: f.EventID, AttemptID: f.AttemptID, Value: []byte(r.value), Digest: sum[:]}}, nil
		}
	}
	// Practice commits first. Classification failure must retain the broker offset.
	if !errors.Is(deliver(accepted), domain.ErrNotFound) || session.marked != marked {
		t.Fatal("missing grade acknowledged")
	}
	check(1, 0)
	checkXP(0)
	grades.unavailable = false
	must(deliver(accepted))
	checkXP(40)
	check(1, 0)
	if !errors.Is(deliver(replace(t, accepted, `"problem_id":23`, `"problem_id":24`)), domain.ErrConflict) || session.marked != marked+1 {
		t.Fatal("forged body acknowledged")
	}
	// Reuse the first Submission event UUID. Receipts are scoped by owner.
	before := session.marked
	_, err = owner.Exec("REVOKE INSERT ON outbox_publications FROM credit_fixture")
	must(err)
	if deliver(correct) == nil || session.marked != before {
		t.Fatal("failed quiz completion acknowledged")
	}
	check(1, 0)
	_, err = owner.Exec("GRANT INSERT ON outbox_publications TO credit_fixture")
	must(err)
	checkXP(40)
	must(deliver(correct))
	checkXP(45)
	grades.unavailable = true // replay must resolve through retained receipts
	check(2, 1)
	store, err = postgres.NewCreditStore(db)
	must(err)
	svc = learning.NewService(store)
	v.Projection = learning.NewPracticeProjection(store)
	before = session.marked
	must(v.Setup(assignedBoth{session}))
	if session.marked != before {
		t.Fatal("recovery marked live offset")
	}
	must(deliver(correct))
	must(deliver(accepted))
	check(2, 1)
	checkXP(45)
	count("learning_practice_event_receipts", 5)
	other, err := svc.Read(ctx, domain.Actor{UserID: "b2222222-2222-4222-8222-222222222223", Role: rbac.RoleUser}, "mixed", time.Now)
	must(err)
	if other.Completed != 0 || other.Nodes[0].SolvedPractice != 0 || other.Followed {
		t.Fatal("practice credit leaked across learners")
	}

	grades.unavailable = false
	paid := replace(t, submission("44", "25", "accepted"), "dsa", "beyond-leetcode")
	paid = replace(t, paid, eventID, "a1111111-1111-4111-8111-111111111115")
	paid = replace(t, paid, attemptID, "c3333333-3333-4333-8333-333333333336")
	premium := alice
	premium.PremiumUntil = time.Now().Add(time.Hour)
	paidNode := domain.Node{ID: "os", Reading: "Practice", Title: "Systems", Practice: []domain.Item{{Kind: domain.Problem, ID: "25"}}}
	must(svc.Create(ctx, staff, dto.Definition{ID: "systems", Title: "Systems", Track: contenttrack.BeyondLeetcode, Published: true, Nodes: []domain.Node{paidNode}}))
	must(svc.MarkReading(ctx, premium, "systems", "os", time.Now))
	f, err := decode(paid)
	must(err)
	digest := sha256.Sum256([]byte(paid.value))
	prior := owners[paid.topic]
	owners[paid.topic] = func(ctx context.Context, after int64, limit int) ([]HistoryRow, error) {
		rows, e := prior(ctx, after, limit)
		if e != nil || after >= 2 {
			return rows, e
		}
		return append(rows, HistoryRow{Position: 2, Key: paid.key, EventID: f.EventID, AttemptID: f.AttemptID, Value: []byte(paid.value), Digest: digest[:]}), nil
	}
	must(deliver(paid))
	must(deliver(paid))
	view, err := svc.Read(ctx, premium, "systems", time.Now)
	must(err)
	if view.Completed != 1 || view.Nodes[0].SolvedPractice != 1 {
		t.Fatal("verified paid credit missing")
	}
	count("learning_node_completions", 4)
	count("learning_practice_event_receipts", 6)
	checkXP(55)
	// A sparse Contest history must never advance roadmap progress. A later
	// practice success for the same problem already holds the first award.
	cf, err := decode(contest)
	must(err)
	original := sha256.Sum256([]byte(contest.value))
	v.Contest = func(_ context.Context, after int64, limit int) ([]HistoryRow, error) {
		if after >= cf.AttemptRevision {
			return nil, nil
		}
		if limit == 1 && after != cf.AttemptRevision-1 {
			t.Fatal("live lookup used a shared cursor")
		}
		return []HistoryRow{{Position: cf.AttemptRevision, Key: contest.key, EventID: cf.EventID, AttemptID: cf.AttemptID, Value: []byte(contest.value), Digest: original[:]}}, nil
	}
	before = session.marked
	if !errors.Is(deliver(replace(t, contest, "accepted", "wrong_answer")), ErrInvalid) || session.marked != before {
		t.Fatal("forged contest verdict acknowledged")
	}
	must(deliver(contest))
	grades.unavailable = true
	must(v.Setup(assignedBoth{session}))
	must(deliver(contest))
	checkXP(55)
	count("learning_node_completions", 4)
	count("learning_practice_event_receipts", 6)
	var participation int
	must(activityDB.QueryRow("SELECT count(*) FROM learning_activity_receipts WHERE owner='contest' AND user_id=$1 AND event_id=$2 AND points=0", userID, cf.EventID).Scan(&participation))
	if participation != 1 {
		t.Fatal("expected one participation receipt")
	}
}
