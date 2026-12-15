package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"gorm.io/gorm"
	"time"
)

const followType = "astracode.auth.user-followed.v1"
const followSource = "astracode/auth-service"
const followTopic = "astracode.auth.events"
const followLane = "user-follow"

type followStore struct {
	db     *sql.DB
	reg    *outbox.Registry
	writer *shared.Store
}

func validateFollow(raw json.RawMessage) error {
	var data map[string]string
	if json.Unmarshal(raw, &data) != nil || len(data) != 2 || data["user_id"] == data["follower_id"] {
		return outbox.ErrInvalid
	}
	for _, key := range []string{"user_id", "follower_id"} {
		id, err := uuid.Parse(data[key])
		if err != nil || id == uuid.Nil || id.String() != data[key] {
			return outbox.ErrInvalid
		}
	}
	return nil
}
func NewFollowStore(primary *gorm.DB) (outbound.FollowStore, error) {
	return newFollowStore(primary)
}
func FollowPublications(primary *gorm.DB) (outbox.Store, error) {
	s, err := newFollowStore(primary)
	if err != nil {
		return nil, err
	}
	return s.writer, nil
}
func newFollowStore(primary *gorm.DB) (*followStore, error) {
	db, err := primary.DB()
	if err != nil {
		return nil, err
	}
	reg, err := outbox.NewRegistry("auth-follow-v1", []outbox.Mapping{{KeyFormat: outbox.UUIDKey, Producer: "auth", Kind: "user", Type: followType, Source: followSource, Destination: followTopic, Lane: followLane, Cohort: followLane, ValidateData: validateFollow}})
	if err != nil {
		return nil, err
	}
	writer, err := shared.New(db, reg)
	if err != nil {
		return nil, err
	}
	return &followStore{db, reg, writer}, nil
}
func (s *followStore) Following(ctx context.Context, actor, target string) (bool, error) {
	var present bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM user_follows WHERE follower_id=a.id AND user_id=t.id)
 FROM users a CROSS JOIN users t WHERE a.id=$1 AND t.username=$2 AND a.id<>t.id
 AND a.is_active AND NOT a.is_suspended AND t.is_active AND NOT t.is_suspended`, actor, target).Scan(&present)
	if errors.Is(err, sql.ErrNoRows) {
		return false, domain.ErrUserNotFound
	}
	return present, err
}
func (s *followStore) SetFollowing(ctx context.Context, actor, target string, on bool) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// Lock both account states in UUID order before changing either edge.
	rows, err := tx.QueryContext(ctx, `SELECT id,username FROM users WHERE (id=$1 OR username=$2)
 AND is_active AND NOT is_suspended ORDER BY id FOR UPDATE`, actor, target)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var found bool
	var recipient string
	for rows.Next() {
		var id, name string
		if err = rows.Scan(&id, &name); err != nil {
			return false, err
		}
		if id == actor {
			found = true
		} else if name == target {
			recipient = id
		}
	}
	if err = rows.Err(); err != nil {
		return false, err
	}
	if !found || recipient == "" {
		return false, domain.ErrUserNotFound
	}
	if !on {
		if _, err = tx.ExecContext(ctx, "DELETE FROM user_follows WHERE follower_id=$1 AND user_id=$2", actor, recipient); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	event := uuid.NewString()
	var at time.Time
	err = tx.QueryRowContext(ctx, `INSERT INTO user_follows(follower_id,user_id,event_id,created_at)
 VALUES ($1,$2,$3,clock_timestamp()) ON CONFLICT(follower_id,user_id) DO NOTHING RETURNING created_at`, actor, recipient, event).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return true, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	at = at.UTC()
	envelope := map[string]any{"specversion": "1.0", "id": event, "source": followSource, "type": followType, "subject": recipient, "time": at, "datacontenttype": "application/json", "data": map[string]string{"user_id": recipient, "follower_id": actor}}
	if id, source := requestctx.Correlation(ctx); source == "gateway" || source == "propagated" {
		envelope["correlationid"] = id
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return false, err
	}
	prepared, err := s.reg.Prepare(outbox.Fact{ID: event, EventID: event, Producer: "auth", Kind: "user", AggregateKey: recipient, Source: followSource, Time: at}, []outbox.Input{{ID: event, Type: followType, Destination: followTopic, Key: recipient, Lane: followLane, Payload: payload}})
	if err != nil {
		return false, err
	}
	if err = s.writer.Enqueue(ctx, tx, prepared); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
func (s *followStore) ListConnections(ctx context.Context, target string, incoming bool, after string, limit int) ([]string, error) {
	src, dst := "follower_id", "user_id"
	if incoming {
		src, dst = dst, src
	}
	// A null lateral result distinguishes an empty list from a hidden profile.
	rows, err := s.db.QueryContext(ctx, `SELECT page.username FROM users u LEFT JOIN LATERAL (
 SELECT v.username FROM user_follows f JOIN users v ON v.id=f.`+dst+`
 WHERE f.`+src+`=u.id AND v.is_active AND NOT v.is_suspended
 AND v.username COLLATE "C">$2 ORDER BY v.username COLLATE "C" LIMIT $3
 ) page ON true WHERE u.username=$1 AND u.is_active AND NOT u.is_suspended
 ORDER BY page.username COLLATE "C"`, target, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := make([]string, 0, limit)
	found := false
	for rows.Next() {
		var name sql.NullString
		if err = rows.Scan(&name); err != nil {
			return nil, err
		}
		found = true
		if name.Valid {
			names = append(names, name.String)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, domain.ErrUserNotFound
	}
	return names, nil
}
