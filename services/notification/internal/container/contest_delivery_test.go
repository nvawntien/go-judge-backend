//go:build contest_delivery

package container

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	rpc "go-judge-system/services/notification/internal/adapter/outbound/grpc"
	"go-judge-system/services/notification/internal/adapter/outbound/mail"
	pg "go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

// The disposable database lives on a private Unix socket. Only loopback
// authorities, the synthetic local Kafka project and MailHog are allowed.
func TestContestDeliveryLocal(t *testing.T) {
	dir := os.Getenv("CONTEST_DELIVERY_DIR")
	id := os.Getenv("CONTEST_DELIVERY_ID")
	if !regexp.MustCompile(`^/tmp/contest-delivery[.][A-Za-z0-9]+$`).MatchString(dir) || uuid.Validate(id) != nil {
		t.Fatal("requires isolated local delivery fixture")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	connect := func(role string) *pgxpool.Pool {
		pool, err := pgxpool.New(ctx, fmt.Sprintf("host=%s/socket dbname=notification_db user=%s sslmode=disable", dir, role))
		check(err)
		t.Cleanup(pool.Close)
		return pool
	}
	db, writer := connect("delivery_runtime"), connect("inbox_writer")
	cert, err := tls.LoadX509KeyPair(dir+"/notification.pem", dir+"/notification.key")
	check(err)
	raw, err := os.ReadFile(dir + "/ca.pem")
	check(err)
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(raw) {
		t.Fatal("private roots")
	}
	identity := func(name string) *tls.Config {
		return &tls.Config{Certificates: []tls.Certificate{cert}, ServerName: name + ".local", RootCAs: roots, MinVersion: tls.VersionTLS13}
	}
	authority, err := rpc.NewContestReminderAuthority("127.0.0.1:19472", identity("contest"))
	check(err)
	defer authority.Close()
	recipients, err := rpc.NewAuthEmailRecipient("127.0.0.1:19471", identity("auth"))
	check(err)
	defer recipients.Close()
	attempts := reminder.NewAttemptRecovery(authority)
	cfg := mail.Config{Host: "127.0.0.1", Port: 1025, Security: "none", From: "contest@example.invalid", Timeout: 5 * time.Second, HelperPath: dir + "/smtp-attempt"}
	worker, err := NewEmailWorker(cfg, db, uuid.New(), recipients, attempts, wallClock{})
	check(err)
	decoder, err := base.NewDecoder(os.DirFS(testkit.EventAssets()))
	check(err)
	client, err := sarama.NewClient([]string{"127.0.0.1:9094"}, nil)
	check(err)
	defer client.Close()
	consumer, err := sarama.NewConsumerFromClient(client)
	check(err)
	defer consumer.Close()
	parts, err := client.Partitions(kafka.ReminderTopic)
	check(err)
	var facts []reminder.LogicalReminder
	for _, p := range parts {
		oldest, err := client.GetOffset(kafka.ReminderTopic, p, sarama.OffsetOldest)
		check(err)
		end, err := client.GetOffset(kafka.ReminderTopic, p, sarama.OffsetNewest)
		check(err)
		if oldest >= end {
			continue
		}
		reader, err := consumer.ConsumePartition(kafka.ReminderTopic, p, oldest)
		check(err)
		for offset := oldest; offset < end; {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case msg := <-reader.Messages():
				if msg == nil {
					t.Fatal("consumer closed")
				}
				offset = msg.Offset + 1
				if string(msg.Key) != id {
					continue
				}
				pos := entity.Position{Topic: msg.Topic, Partition: p, Offset: msg.Offset}
				decoded := decoder.Decode(base.Record{Position: pos, Key: id, Value: msg.Value})
				if decoded.Category == "unselected" {
					continue
				}
				if decoded.Fact == nil {
					t.Fatal("rejected event", decoded.Category)
				}
				if decoded.Fact.Type != "astracode.contest.starting-soon.v1" {
					continue
				}
				fact, err := kafka.ProjectContestReminder(decoded)
				check(err)
				now := time.Now().UTC()
				disp := entity.Disposition{Position: pos, Digest: decoded.Digest, Category: "completed", SeenAt: now}
				_, err = pg.CommitReminderIntake(ctx, db, fact, now, disp, reminder.InitialAttemptBudget)
				check(err)
				facts = append(facts, fact)
			}
		}
		check(reader.Close())
	}
	if len(facts) != 2 {
		t.Fatalf("expected two reminder records, got %d", len(facts))
	}
	admission := pg.InAppAdmission{Pool: db}
	// Both database and client share the local kernel clock. Reject any clock
	// sample outside the measured round trip (allowing PostgreSQL precision).
	serialized := pg.AdmissionWriter{Primary: db, Writer: writer, Health: func(ctx context.Context) (pg.AdmissionClock, error) {
		before := time.Now().UTC()
		var sample time.Time
		err := db.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&sample)
		after := time.Now().UTC()
		if err != nil || sample.Before(before.Add(-time.Microsecond)) || sample.After(after) || after.Sub(before) > time.Second {
			return pg.AdmissionClock{}, fmt.Errorf("unhealthy primary clock")
		}
		return pg.AdmissionClock{CheckedAt: sample, ValidUntil: sample.Add(2 * time.Second), Skew: after.Sub(before) + time.Microsecond}, nil
	}}
	ids, err := worker.Store.DueEmailIDs(ctx, 4)
	check(err)
	for _, delivery := range ids {
		_, state, err := worker.ClaimAndProcess(ctx, delivery)
		if err != nil || state.Outcome == nil {
			t.Errorf("email delivery %v", err)
			continue
		}
		t.Log("email", state.Outcome.Outcome)
	}
	for range facts {
		fact, ok, err := admission.DueInApp(ctx, uuid.Nil)
		check(err)
		if !ok {
			break
		}
		if err := attempts.DeliverInApp(ctx, admission, serialized, fact, uuid.New()); err != nil {
			t.Errorf("inbox delivery %v", err)
		}
	}
	if _, due, err := admission.DueInApp(ctx, uuid.Nil); err != nil || due {
		t.Fatal("unfinished obligations", err)
	}
	var inbox, reports int
	check(db.QueryRow(ctx, "SELECT count(*) FROM inbox_items WHERE contest_id=$1 AND kind='contest_starting_soon'", id).Scan(&inbox))
	check(db.QueryRow(ctx, "SELECT count(*) FROM attempt_evidence WHERE ((channel='email' AND outcome='relay_accepted') OR (channel='in_app' AND outcome='effect_committed')) AND NOT report_pending AND contest_committed_at IS NOT NULL AND outcome_revision>0").Scan(&reports))
	if inbox != 2 || reports != 4 {
		t.Fatalf("inbox %d, confirmed outcomes %d", inbox, reports)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:8025/api/v2/messages", nil)
	check(err)
	clientHTTP := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := clientHTTP.Do(req)
	check(err)
	defer resp.Body.Close()
	var messages struct {
		Items []struct {
			To      []struct{ Mailbox, Domain string }
			Content struct{ Headers map[string][]string }
		}
	}
	check(json.NewDecoder(resp.Body).Decode(&messages))
	got := map[string]int{}
	for _, msg := range messages.Items {
		if sub := msg.Content.Headers["Subject"]; len(sub) == 1 && sub[0] == "AstraCode contest reminder" && len(msg.To) == 1 && msg.To[0].Domain == "example.invalid" {
			got[msg.To[0].Mailbox]++
		}
	}
	if got["contest_learner_a"] != 1 || got["contest_learner_b"] != 1 {
		t.Fatal("missing or duplicate messages in isolated sink")
	}
}
