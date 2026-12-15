package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"go-judge-system/pkg/moderation"
	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	"go-judge-system/services/discussion/internal/application/port"
	"go-judge-system/services/discussion/internal/domain"
)

type Store struct {
	db       *sql.DB
	registry *outbox.Registry
	writer   *shared.Store
}
type tx struct {
	*Store
	sql *sql.Tx
	ctx context.Context
}

func (s *Store) Write(ctx context.Context, fn func(port.Tx) error) error {
	t, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return domain.ErrUnavailable
	}
	defer t.Rollback()
	if e = fn(&tx{s, t, ctx}); e != nil {
		var pg *pgconn.PgError
		switch {
		case errors.Is(e, sql.ErrNoRows):
			return domain.ErrMissing
		case errors.As(e, &pg) && pg.Code == "23505":
			return domain.ErrConflict
		case errors.Is(e, domain.ErrInvalid), errors.Is(e, domain.ErrDenied), errors.Is(e, domain.ErrMissing), errors.Is(e, domain.ErrConflict):
			return e
		default:
			return domain.ErrUnavailable
		}
	}
	if t.Commit() != nil {
		return domain.ErrUnavailable
	}
	return nil
}
func (t *tx) Replay(actor, id string, hash [32]byte) (*port.Receipt, error) {
	// Serialize same-key retries before looking up the receipt. A hash collision only adds contention.
	if _, err := t.sql.ExecContext(t.ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", actor+"/"+id); err != nil {
		return nil, err
	}
	var prior []byte
	var r port.Receipt
	err := t.sql.QueryRowContext(t.ctx, "SELECT request_hash,post_id,target_id FROM discussion_receipts WHERE actor_id=$1 AND command_id=$2", actor, id).Scan(&prior, &r.PostID, &r.TargetID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(prior, hash[:]) {
		return nil, domain.ErrConflict
	}
	return &r, nil
}
func (t *tx) Save(actor, id string, hash [32]byte, r port.Receipt) error {
	return t.one("INSERT INTO discussion_receipts(actor_id,command_id,request_hash,target_id,post_id) VALUES($1,$2,$3,$4,$5)", actor, id, hash[:], r.TargetID, r.PostID)
}
func (t *tx) one(query string, args ...any) error {
	r, e := t.sql.ExecContext(t.ctx, query, args...)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (t *tx) Post(id string) (domain.Post, error) {
	var p domain.Post
	err := t.sql.QueryRowContext(t.ctx, `SELECT p.id,p.author_id,p.premium,coalesce(r.reviewer_id::text,''),coalesce(r.decision,''),r.hidden_at IS NOT NULL
 FROM discussion_posts p JOIN discussion_reviews r ON r.post_id=p.id WHERE p.id=$1 FOR UPDATE OF r`, id).Scan(&p.ID, &p.Author, &p.Premium, &p.Reviewer, &p.Decision, &p.Hidden)
	switch {
	case p.Decision != "":
		p.State = moderation.Decided
	case p.Reviewer != "":
		p.State = moderation.Claimed
	default:
		p.State = moderation.Pending
	}
	return p, err
}
func (t *tx) Submit(id, actor, prior string, d domain.Draft, paid bool) error {
	if err := t.one(`INSERT INTO discussion_posts(id,author_id,prior_id,title,teaser,body,tags,premium)
 VALUES($1,$2,NULLIF($3,'')::uuid,$4,$5,$6,$7,$8)`, id, actor, prior, d.Title, d.Teaser, d.Body, d.Tags, paid); err != nil {
		return err
	}
	return t.one("INSERT INTO discussion_reviews(post_id) VALUES($1)", id)
}
func (t *tx) Claim(id, actor string) error {
	return t.one("UPDATE discussion_reviews SET reviewer_id=$2 WHERE post_id=$1 AND reviewer_id IS NULL AND decision IS NULL", id, actor)
}
func (t *tx) Decide(id string, d moderation.Decision) error {
	return t.one(`UPDATE discussion_reviews SET decision_id=$2, decision=$3, category=NULLIF($4,''), feedback=coalesce($5::text,$6::text), decided_at=clock_timestamp()
 WHERE post_id=$1 AND reviewer_id IS NOT NULL AND decision IS NULL`, id, d.ID, d.Type, d.Category, d.Comment, d.Reason)
}
func (t *tx) Hide(id, actor string) error {
	return t.one("UPDATE discussion_reviews SET hidden_at=clock_timestamp(),hidden_by=$2 WHERE post_id=$1 AND decision='approved' AND hidden_at IS NULL", id, actor)
}
func (t *tx) Like(id, actor string, on bool) (bool, error) {
	stmt := "DELETE FROM discussion_likes WHERE post_id=$1 AND actor_id=$2"
	if on {
		stmt = "INSERT INTO discussion_likes(post_id,actor_id) VALUES($1,$2) ON CONFLICT DO NOTHING"
	}
	r, err := t.sql.ExecContext(t.ctx, stmt, id, actor)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}
func (t *tx) Comment(post, id string) (domain.Comment, error) {
	var c domain.Comment
	err := t.sql.QueryRowContext(t.ctx, `SELECT id,post_id,coalesce(parent_id::text,''),author_id,removed_at IS NOT NULL,EXISTS(SELECT FROM discussion_reports WHERE comment_id=c.id)
 FROM discussion_comments c WHERE post_id=$1 AND id=$2`, post, id).Scan(&c.ID, &c.PostID, &c.ParentID, &c.Author, &c.Removed, &c.Reported)
	return c, err
}
func (t *tx) AddComment(id, post, parent, actor, body string) error {
	return t.one("INSERT INTO discussion_comments(id,post_id,parent_id,author_id,body) VALUES($1,$2,NULLIF($3,'')::uuid,$4,$5)", id, post, parent, actor, body)
}
func (t *tx) Report(id, actor string) error {
	_, e := t.sql.ExecContext(t.ctx, "INSERT INTO discussion_reports(comment_id,reporter_id) VALUES($1,$2) ON CONFLICT DO NOTHING", id, actor)
	return e
}
func (t *tx) Remove(id, actor string) error {
	return t.one("UPDATE discussion_comments SET removed_by=$2,removed_at=clock_timestamp() WHERE id=$1 AND removed_at IS NULL AND EXISTS(SELECT FROM discussion_reports WHERE comment_id=$1)", id, actor)
}
