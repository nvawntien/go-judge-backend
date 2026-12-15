package kafka

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/domain/entity"
	"os"
	"testing"
	"time"
)

type communityTime struct{}

func (communityTime) Now() time.Time { return time.Now() }

type communityAudience []uuid.UUID

func (a communityAudience) Followers(context.Context, uuid.UUID, time.Time) ([]uuid.UUID, error) {
	return a, nil
}

func TestCommunityPostgres(t *testing.T) {
	if os.Getenv("ASTRA_COMMUNITY_FIXTURE") != "1" {
		t.Skip("run scripts/test-discussion-postgres.sh")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, "postgres://notification_service@127.0.0.1:5432/notification_db?sslmode=disable")
	check(err)
	defer db.Close()
	check(postgres.VerifySchemaVersion(ctx, db, postgres.CommunitySchemaVersion))
	d, err := base.NewCommunityDecoder(os.DirFS("/tmp/events"))
	check(err)
	c := NewModerationConsumer(d, postgres.NewCommunityStore(db), communityTime{})
	author, active, muted := uuid.New(), uuid.New(), uuid.New()
	c.IncludeDiscussion(communityAudience{active, muted})
	store := postgres.NewInboxStore(db)
	prefs, err := store.CommunityPreferences(ctx, active, nil)
	check(err)
	if !prefs.Followers || !prefs.Discussions || !prefs.Publications {
		t.Fatal("default muted")
	}
	_, err = store.CommunityPreferences(ctx, muted, &entity.CommunityPreferences{})
	check(err)
	post := uuid.NewString()
	record := func(offset int64, kind string, to uuid.UUID) base.Record {
		data := map[string]string{"post_id": post, "user_id": to.String()}
		if kind == "replied" || kind == "commented" {
			data["comment_id"] = uuid.NewString()
		}
		body, err := json.Marshal(map[string]any{"specversion": "1.0", "id": uuid.NewString(), "source": "astracode/discussion-service", "type": "astracode.discussion." + kind + ".v1", "time": time.Now().UTC(), "subject": post, "datacontenttype": "application/json", "data": data})
		check(err)
		return base.Record{Position: entity.Position{Topic: DiscussionTopic, Offset: offset}, Key: post, Value: body}
	}
	published := record(1, "published", author)
	check(c.persist(ctx, published))
	check(c.persist(ctx, record(2, "commented", muted)))
	check(c.persist(ctx, record(3, "liked", active)))
	check(c.persist(ctx, record(4, "replied", active)))
	check(c.persist(ctx, record(5, "changes-requested", muted)))
	_, err = store.CommunityPreferences(ctx, muted, &prefs)
	check(err)
	published.Offset = 6
	check(c.persist(ctx, published))
	check(c.persist(ctx, record(7, "commented", muted)))
	var n, a, b, receipt, targets int
	check(db.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE recipient_id=$1),count(*) FILTER(WHERE recipient_id=$2),(SELECT count(*) FROM event_receipts),(SELECT count(*) FROM effect_receipts) FROM inbox_items`, active, muted).Scan(&n, &a, &b, &receipt, &targets))
	if n != 5 || a != 3 || b != 2 || receipt != 6 || targets != 5 {
		t.Fatal(n, a, b, receipt, targets)
	}
}
