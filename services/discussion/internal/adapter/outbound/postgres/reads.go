package postgres

import (
	"context"
	"database/sql"
	"encoding/json"

	"go-judge-system/services/discussion/internal/application/port"
	"go-judge-system/services/discussion/internal/domain"
)

// Never search protected Markdown when only the public preview is available.
const articles = `WITH visible AS (
 SELECT p.*, r.reviewer_id,r.decision,r.hidden_at,r.feedback,
 CASE WHEN $1='public' THEN r.decided_at ELSE p.submitted_at END AS sort_time,
 (NOT p.premium OR $3) AS full_access
 FROM discussion_posts p JOIN discussion_reviews r ON p.id=r.post_id
 WHERE CASE $1
 WHEN 'public' THEN r.decision='approved' AND r.hidden_at IS NULL
 WHEN 'published' THEN r.decision='approved' AND r.hidden_at IS NULL AND p.author_id<>NULLIF($2,'')::uuid
 WHEN 'queue' THEN r.decision IS NULL AND p.author_id<>NULLIF($2,'')::uuid
 WHEN 'history' THEN p.author_id=NULLIF($2,'')::uuid
 ELSE false END
 AND ($4='' OR p.id=NULLIF($4,'')::uuid)
)
SELECT v.id,v.title,v.teaser,v.premium,NOT full_access,
 CASE WHEN full_access THEN author_id::text ELSE '' END,
 CASE WHEN full_access AND ($4<>'' OR $1<>'public') THEN body ELSE '' END,
 CASE WHEN full_access THEN to_json(tags) ELSE '[]'::json END,
 CASE WHEN full_access THEN (SELECT count(*) FROM discussion_likes WHERE post_id=v.id) END AS likes,
 full_access AND EXISTS(SELECT FROM discussion_likes WHERE post_id=v.id AND actor_id=NULLIF($2,'')::uuid),
 CASE WHEN $1='public' THEN '' WHEN hidden_at IS NOT NULL THEN 'hidden'
 WHEN decision IS NOT NULL THEN decision WHEN reviewer_id IS NULL THEN 'pending' ELSE 'claimed' END,
 CASE WHEN $1='history' AND full_access THEN coalesce(feedback,'') ELSE '' END,
 $1='queue' AND reviewer_id IS NULL, $1='queue' AND coalesce(reviewer_id=NULLIF($2,'')::uuid,false),
 $1='history' AND full_access AND coalesce(decision='changes_requested',false) AND NOT EXISTS(SELECT FROM discussion_posts next WHERE next.prior_id=v.id)
 FROM visible v
 WHERE ($5='' OR (full_access AND $5=ANY(tags)))
 AND ($6='' OR strpos(lower(title),lower($6))>0 OR strpos(lower(teaser),lower($6))>0
 OR (full_access AND strpos(lower(body),lower($6))>0))`

func (s *Store) Read(ctx context.Context, f port.Filter) (port.Page, error) {
	var empty port.Page
	out := port.Page{Items: []port.Article{}}
	t, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return empty, domain.ErrUnavailable
	}
	defer t.Rollback()
	if f.Scope != "reports" {
		offset := (f.Page - 1) * 20
		if f.PostID != "" {
			offset = 0
		}
		order := " ORDER BY sort_time DESC,id LIMIT 21 OFFSET $7"
		if f.Sort == "popular" {
			order = " ORDER BY likes DESC NULLS LAST,sort_time DESC,id LIMIT 21 OFFSET $7"
		}
		rows, e := t.QueryContext(ctx, articles+order, f.Scope, f.Viewer, f.Premium, f.PostID, f.Tag, f.Text, offset)
		if e != nil {
			return empty, domain.ErrUnavailable
		}
		defer rows.Close()
		for rows.Next() {
			var p port.Article
			var tags []byte
			if rows.Scan(&p.ID, &p.Title, &p.Teaser, &p.Premium, &p.Locked, &p.AuthorID, &p.Body, &tags, &p.Likes, &p.Liked, &p.Status, &p.Feedback, &p.CanClaim, &p.CanDecide, &p.CanRevise) != nil || json.Unmarshal(tags, &p.Tags) != nil {
				return empty, domain.ErrUnavailable
			}
			if len(out.Items) == 20 {
				out.More = true
				continue
			}
			out.Items = append(out.Items, p)
		}
		if rows.Err() != nil {
			return empty, domain.ErrUnavailable
		}
		if f.PostID != "" && len(out.Items) == 0 {
			return empty, domain.ErrMissing
		}
	}
	if f.Scope == "reports" || f.PostID != "" && !out.Items[0].Locked {
		rows, e := t.QueryContext(ctx, `SELECT id,post_id,coalesce(parent_id::text,''),
 CASE WHEN removed_at IS NULL THEN author_id::text ELSE '' END,
 CASE WHEN removed_at IS NULL THEN body ELSE '' END,removed_at IS NOT NULL
 FROM discussion_comments c WHERE
 CASE WHEN $1='reports' THEN removed_at IS NULL AND EXISTS(SELECT FROM discussion_reports WHERE comment_id=c.id)
 ELSE post_id=NULLIF($2,'')::uuid END ORDER BY created_at,id LIMIT 21 OFFSET $3`, f.Scope, f.PostID, (f.Page-1)*20)
		if e != nil {
			return empty, domain.ErrUnavailable
		}
		defer rows.Close()
		for rows.Next() {
			var c port.Comment
			if rows.Scan(&c.ID, &c.PostID, &c.Parent, &c.AuthorID, &c.Body, &c.Removed) != nil {
				return empty, domain.ErrUnavailable
			}
			if len(out.Comments) == 20 {
				out.More = true
				continue
			}
			out.Comments = append(out.Comments, c)
		}
		if rows.Err() != nil {
			return empty, domain.ErrUnavailable
		}
	}
	if t.Commit() != nil {
		return empty, domain.ErrUnavailable
	}
	return out, nil
}
