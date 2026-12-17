package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/google/uuid"
	"go-judge-system/pkg/outbox"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/entity"
	"gorm.io/gorm"
	"time"
)

const registeredType = "astracode.auth.user-registered.v1"
const verifiedType = "astracode.auth.user-verified.v1"
const changeType = "astracode.auth.entitlement-changed.v1"
const noticeType = "astracode.auth.premium-notice.v1"
const accountLane = "account-lifecycle"

func accountRegistry(enabled bool) (*outbox.Registry, error) {
	maps := []outbox.Mapping{{KeyFormat: outbox.UUIDKey, Producer: "auth", Kind: "user", Type: followType, Source: followSource, Destination: followTopic, Lane: followLane, Cohort: followLane, ValidateData: validateFollow}}
	if !enabled {
		return outbox.NewRegistry("auth-follow-v1", maps)
	}
	version := "auth-account-v3"
	kinds := []string{changeType, noticeType, verifiedType}
	if schema.AuthRuntimeVersion() == 8 {
		version = "auth-account-v4"
		kinds = append(kinds, registeredType)
	}
	for _, kind := range kinds {
		maps = append(maps, outbox.Mapping{KeyFormat: outbox.UUIDKey, Producer: "auth", Kind: "user", Type: kind, Source: followSource, Destination: followTopic, Lane: accountLane, Cohort: accountLane, ValidateData: func(raw json.RawMessage) error { return validatePremium(kind, raw) }})
	}
	return outbox.NewRegistry(version, maps)
}
func validatePremium(kind string, raw json.RawMessage) error {
	var d map[string]string
	if json.Unmarshal(raw, &d) != nil {
		return outbox.ErrInvalid
	}
	valid := func(s string) bool { v, e := uuid.Parse(s); return e == nil && v != uuid.Nil && v.String() == s }
	if !valid(d["user_id"]) {
		return outbox.ErrInvalid
	}
	if (kind == registeredType || kind == verifiedType) && len(d) == 1 {
		return nil
	}
	if kind == changeType && d["change"] == "revoked" && len(d) == 2 {
		return nil
	}
	end, e := time.Parse(time.RFC3339Nano, d["premium_until"])
	if e != nil || end.IsZero() || end.UTC().Format(time.RFC3339Nano) != d["premium_until"] {
		return outbox.ErrInvalid
	}
	if kind == changeType && len(d) == 3 && (d["change"] == "granted" || d["change"] == "extended") {
		return nil
	}
	if kind == noticeType && len(d) == 4 && valid(d["term_id"]) && (d["notice"] == entity.PremiumExpiring || d["notice"] == entity.PremiumExpired) {
		return nil
	}
	return outbox.ErrInvalid
}
func (s *followStore) accountEvent(ctx context.Context, tx *sql.Tx, id, kind string, at time.Time, data map[string]string) error {
	user := data["user_id"]
	env := map[string]any{"specversion": "1.0", "id": id, "source": followSource, "type": kind, "subject": user, "time": at.UTC(), "datacontenttype": "application/json", "data": data}
	if cid, origin := requestctx.Correlation(ctx); kind != noticeType && (origin == "gateway" || origin == "propagated") {
		env["correlationid"] = cid
	}
	raw, e := json.Marshal(env)
	if e != nil {
		return e
	}
	p, e := s.reg.Prepare(outbox.Fact{ID: id, EventID: id, Producer: "auth", Kind: "user", AggregateKey: user, Source: followSource, Time: at.UTC()}, []outbox.Input{{ID: id, Type: kind, Destination: followTopic, Key: user, Lane: accountLane, Payload: raw}})
	if e != nil {
		return e
	}
	return s.writer.Enqueue(ctx, tx, p)
}
func (s *followStore) term(ctx context.Context, tx *sql.Tx, a *entity.MembershipAudit) error {
	data := map[string]string{"user_id": a.UserID, "change": a.Change()}
	if a.PremiumUntil != nil {
		data["premium_until"] = a.PremiumUntil.UTC().Format(time.RFC3339Nano)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO premium_terms(user_id,term_id,expires_at) VALUES ($1,$2,$3)
 ON CONFLICT(user_id) DO UPDATE SET term_id=EXCLUDED.term_id,expires_at=EXCLUDED.expires_at,reminded=false,expired=false`, a.UserID, a.ID, a.PremiumUntil)
	if err != nil {
		return err
	}
	return s.accountEvent(ctx, tx, a.ID, changeType, a.CreatedAt, data)
}

func NewPremiumSchedule(db *gorm.DB) (outbound.PremiumSchedule, error) { return newFollowStore(db) }
func (s *followStore) PublishDue(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var held bool
	if err = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(624118310)").Scan(&held); err != nil || !held {
		return false, err
	}
	var user, term string
	var end, now time.Time
	var reminded bool
	err = tx.QueryRowContext(ctx, `SELECT t.user_id,t.term_id,t.expires_at,t.reminded
 FROM premium_terms t JOIN users u ON u.id=t.user_id AND u.premium_until=t.expires_at
 WHERE NOT t.expired AND t.expires_at IS NOT NULL AND
 (t.expires_at<=statement_timestamp() OR (NOT t.reminded AND t.expires_at<=statement_timestamp()+interval '72 hours'))
 ORDER BY t.expires_at,t.user_id LIMIT 1 FOR UPDATE OF u,t SKIP LOCKED`).Scan(&user, &term, &end, &reminded)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = tx.QueryRowContext(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		return false, err
	}
	kind := entity.DuePremiumNotice(end, now, reminded, false)
	if kind == "" {
		return false, nil
	}
	data := map[string]string{"user_id": user, "term_id": term, "premium_until": end.UTC().Format(time.RFC3339Nano), "notice": kind}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(noticeType+"/"+term+"/"+kind)).String()
	if err = s.accountEvent(ctx, tx, id, noticeType, now, data); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE premium_terms SET reminded=reminded OR $2, expired=$3 WHERE user_id=$1`, user, kind == entity.PremiumExpiring, kind == entity.PremiumExpired); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

type TermReader struct{ DB *gorm.DB }

func (r TermReader) CurrentTerm(ctx context.Context, user, term string, end time.Time) (time.Time, bool, error) {
	var now time.Time
	var current bool
	err := r.DB.WithContext(ctx).Raw(`SELECT clock_timestamp(), EXISTS (
 SELECT 1 FROM premium_terms t JOIN users u ON u.id=t.user_id
 WHERE t.user_id=? AND t.term_id=? AND t.expires_at=? AND u.premium_until=t.expires_at
 AND u.is_active AND NOT u.is_suspended)
 WHERE NOT pg_is_in_recovery() AND NOT current_setting('transaction_read_only')::boolean`, user, term, end).Row().Scan(&now, &current)
	return now, current, err
}
