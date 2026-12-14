//go:build learning_outbox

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

func (s *testSession) Context() context.Context                    { return context.Background() }
func (s *testSession) MarkMessage(*sarama.ConsumerMessage, string) { s.marked++ }

type testClaim struct {
	sarama.ConsumerGroupClaim
	messages chan *sarama.ConsumerMessage
}

func (c testClaim) Messages() <-chan *sarama.ConsumerMessage { return c.messages }
func (c testClaim) Topic() string                            { return submissionTopic }
func (c testClaim) Partition() int32                         { return 0 }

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
	row := HistoryRow{1, rec.key, eventID, attemptID, []byte(rec.value), sum[:]}
	h := Handler{Projection: learning.NewPracticeProjection(store)}
	session := new(testSession)
	send := func(r record) error {
		ch := make(chan *sarama.ConsumerMessage, 1)
		ch <- &sarama.ConsumerMessage{Topic: r.topic, Key: []byte(r.key), Value: []byte(r.value)}
		close(ch)
		return h.ConsumeClaim(session, testClaim{messages: ch})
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
	pos, err := h.recover(ctx, 0)
	must(err)
	if pos != 1 {
		t.Fatal(pos)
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
	if pos, err = h.recover(ctx, 0); err == nil || pos != 0 {
		t.Fatal("gap skipped")
	}
	row.Position = 1
	row.Digest = nil
	if pos, err = h.recover(ctx, 0); err == nil || pos != 0 {
		t.Fatal("digest ignored")
	}
}
