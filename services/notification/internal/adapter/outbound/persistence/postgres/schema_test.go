package postgres

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-judge-system/services/notification/internal/domain/entity"
)

// Only the owning script can enroll a local disposable fixture; ordinary unit runs do not start resources.
func TestFoundationSchemaInvariants(t *testing.T) {
	if os.Getenv("NOTIFICATION_TEST_PORT") == "" {
		t.Skip("owning PostgreSQL fixture requires separate resource authorization")
	}
	if os.Getenv("NOTIFICATION_FIXTURE_ALLOW") != "1" || os.Getenv("NOTIFICATION_TEST_SOURCE") == "" {
		t.Fatal("fixture authorization/source missing")
	}
	port, err := strconv.Atoi(os.Getenv("NOTIFICATION_TEST_PORT"))
	if err != nil || port < 1 || port > 65535 {
		t.Fatal("invalid loopback fixture port")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dsn := fmt.Sprintf("host=127.0.0.1 port=%d user=notification_app password=%s dbname=notification_db sslmode=disable", port, os.Getenv("NOTIFICATION_TEST_PASSWORD"))
	pool, err := OpenRuntime(ctx, dsn, SchemaVersion)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var marker string
	err = pool.QueryRow(ctx, `SELECT shobj_description(oid,'pg_database') FROM pg_database WHERE datname=current_database()`).Scan(&marker)
	if err != nil || marker != "AstraCode disposable Notification fixture:"+os.Getenv("NOTIFICATION_TEST_SOURCE") {
		t.Fatal("untrusted fixture marker")
	}
	var count int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM event_receipts`).Scan(&count)
	if err != nil || count != 0 {
		t.Fatal("fixture is not empty")
	}
	t.Run("runtime_cannot_ddl_or_mutate_goose", func(t *testing.T) {
		for _, sql := range []string{`CREATE TABLE forbidden(id int)`, `UPDATE goose_db_version SET version_id=99`, `DROP TABLE event_receipts`, `DELETE FROM event_receipts`} {
			if _, err := pool.Exec(ctx, sql); err == nil {
				t.Fatal("runtime privilege violation")
			}
		}
	})
	t.Run("reject_wrong_version", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_ = tx.Rollback(ctx)
		bad := strings.Replace(dsn, "dbname=notification_db", "dbname=postgres", 1)
		p, e := OpenRuntime(ctx, bad, SchemaVersion)
		if e == nil {
			p.Close()
			t.Fatal("accepted foreign owning database")
		}
	})
	t.Run("atomicity_duplicates_conflicts_rollback", func(t *testing.T) {
		fact := entity.Fact{Source: "astracode/problem-service", ID: uuid.New(), Type: "astracode.problem.pre-check-completed.v1", Subject: "1", OccurredAt: time.Now()}
		fact.Digest[0] = 1
		effect := entity.Effect{RecipientID: uuid.New(), TargetID: uuid.New(), Channel: "in_app", LogicalKey: "foundation-synthetic"}
		d := entity.Disposition{Position: entity.Position{Topic: "astracode.problem.events", Partition: 0, Offset: 1}, Category: "completed", SeenAt: time.Now()}
		d.Digest[0] = 2
		store := Store{Pool: pool, Writer: testWriter{fact: fact}}
		result, e := store.ApplyFactOnce(ctx, fact, []entity.Effect{effect}, d)
		if e != nil || result.Existing {
			t.Fatalf("commit: %v", e)
		}
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r, e := store.ApplyFactOnce(ctx, fact, []entity.Effect{effect}, d)
				if e != nil {
					errs <- e
				} else if !r.Existing {
					errs <- fmt.Errorf("duplicate reapplied")
				}
			}()
		}
		wg.Wait()
		close(errs)
		for e := range errs {
			t.Fatal(e)
		}
		var n int
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM inbox_items`).Scan(&n)
		if n != 1 {
			t.Fatal("duplicate inbox")
		}
		changed := fact
		changed.Digest[1] = 9
		if _, e = store.ApplyFactOnce(ctx, changed, []entity.Effect{effect}, d); e == nil {
			t.Fatal("conflicting immutable fact accepted")
		}
		fail := fact
		fail.ID = uuid.New()
		failEffect := effect
		failEffect.TargetID = uuid.New()
		store.Writer = testWriter{fact: fail, fail: true}
		d.Position.Offset = 2
		if _, e = store.ApplyFactOnce(ctx, fail, []entity.Effect{failEffect}, d); e == nil {
			t.Fatal("failed writer committed")
		}
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM event_receipts WHERE event_id=$1`, fail.ID.String()).Scan(&n)
		if n != 0 {
			t.Fatal("receipt escaped rollback")
		}
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM transport_dispositions WHERE offset_value=2`).Scan(&n)
		if n != 0 {
			t.Fatal("disposition escaped rollback")
		}
		_, e = pool.Exec(ctx, `UPDATE inbox_items SET read_at=$1 WHERE id=$2`, time.Now(), effect.TargetID.String())
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, `UPDATE inbox_items SET read_at=NULL WHERE id=$1`, effect.TargetID.String()); e == nil {
			t.Fatal("first read overwritten")
		}
	})
	t.Run("deferred_receipt_requires_effect", func(t *testing.T) {
		tx, e := pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer rollback(tx)
		source := "astracode/problem-service"
		id := uuid.New()
		_, e = tx.Exec(ctx, `INSERT INTO event_receipts VALUES($1,$2,'type','1',$3,now(),now())`, source, id.String(), make([]byte, 32))
		if e != nil {
			t.Fatal(e)
		}
		_, e = tx.Exec(ctx, `INSERT INTO effect_receipts VALUES($1,$2,$3,'in_app',$4)`, source, id.String(), uuid.New().String(), uuid.New().String())
		if e != nil {
			t.Fatal(e)
		}
		if e = tx.Commit(ctx); e == nil {
			t.Fatal("orphan effect committed")
		}
	})
	t.Run("delivery_uniqueness_and_channel_constraints", func(t *testing.T) {
		sql := `INSERT INTO channel_deliveries(id,recipient_id,channel,contest_id,schedule_revision,reminder_id,reminder_kind,starts_at,remind_at,expires_at,state,next_eligible_at,retry_budget) VALUES($1,$2,'email',$3,1,$4,'starting_soon_30m',now()+interval '1 hour',now()+interval '30 minutes',now()+interval '1 hour','pending',now(),3)`
		user, contest, reminder := uuid.New(), uuid.New(), uuid.New()
		if _, e := pool.Exec(ctx, sql, uuid.New().String(), user.String(), contest.String(), reminder.String()); e != nil {
			t.Fatal(e)
		}
		if _, e := pool.Exec(ctx, sql, uuid.New().String(), user.String(), contest.String(), reminder.String()); e == nil {
			t.Fatal("logical reminder duplicate")
		}
		if _, e := pool.Exec(ctx, `UPDATE channel_deliveries SET state='effect_committed'`); e == nil {
			t.Fatal("channel mismatch")
		}
	})
}

type testWriter struct {
	fact entity.Fact
	fail bool
}

func (w testWriter) WriteSQL(ctx context.Context, tx pgx.Tx, e entity.Effect) error {
	if w.fail {
		return fmt.Errorf("synthetic owning write failure")
	}
	_, err := tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,source,event_id,fact_recipient,effect_kind,content_kind,content_id,review_id) VALUES($1,$2,'precheck_failed',$3,now(),now(),$4,$5,$2,'in_app','problem','1',$6)`, e.TargetID.String(), e.RecipientID.String(), e.LogicalKey, w.fact.Source, w.fact.ID.String(), uuid.New().String())
	return err
}

func TestFoundationVersionMismatch(t *testing.T) {
	if os.Getenv("NOTIFICATION_TEST_VERSION_REJECT") != "1" {
		t.Skip("owning script version-mismatch phase only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	port, e := strconv.Atoi(os.Getenv("NOTIFICATION_TEST_PORT"))
	if e != nil || port < 1 || port > 65535 || os.Getenv("NOTIFICATION_FIXTURE_ALLOW") != "1" {
		t.Fatal("invalid fixture enrollment")
	}
	dsn := fmt.Sprintf("host=127.0.0.1 port=%d user=notification_app password=%s dbname=notification_db sslmode=disable", port, os.Getenv("NOTIFICATION_TEST_PASSWORD"))
	conn, e := pgx.Connect(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close(ctx)
	var version int
	var marker string
	e = conn.QueryRow(ctx, `SELECT version_id,shobj_description((SELECT oid FROM pg_database WHERE datname=current_database()),'pg_database') FROM goose_db_version ORDER BY id DESC LIMIT 1`).Scan(&version, &marker)
	if e != nil || version != SchemaVersion+1 || marker != "AstraCode disposable Notification fixture:"+os.Getenv("NOTIFICATION_TEST_SOURCE") {
		t.Fatal("wrong mismatch fixture")
	}
	pool, e := OpenRuntime(ctx, dsn, SchemaVersion)
	if e == nil {
		pool.Close()
		t.Fatal("wrong schema version allowed")
	}
}
