package postgres

import (
	"context"
	"database/sql"
	"errors"

	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
)

// ModerationDetailRepository reads immutable historical decision/revision and
// current canonical access facts in one primary statement snapshot. It does not
// require that this historical review still be the current review cycle.
type ModerationDetailRepository struct{ primary *sql.DB }

var _ outbound.ModerationDetailRepository = (*ModerationDetailRepository)(nil)

func NewModerationDetailRepository(primary *sql.DB) *ModerationDetailRepository {
	return &ModerationDetailRepository{primary: primary}
}

const moderationDetailReadSQL = `SELECT d.review_id::text,d.id::text,c.id::text,v.id::text,c.kind,
 CASE c.kind WHEN 'problem' THEN p.id::text WHEN 'quiz' THEN q.id::text END,
 d.decision_type,d.category,d.reason,d.comment,d.decided_at,
 CASE c.kind WHEN 'problem' THEN p.author_id WHEN 'quiz' THEN q.author_id::text END,
 CASE c.kind WHEN 'problem' THEN p.track WHEN 'quiz' THEN q.track END,
 CASE c.kind WHEN 'problem' THEN p.is_hidden WHEN 'quiz' THEN q.is_hidden END,
 CASE c.kind WHEN 'problem' THEN p.deleted_at IS NOT NULL WHEN 'quiz' THEN q.deleted_at IS NOT NULL END,
 (r.state='decided' AND r.author_id=c.author_id AND r.kind=c.kind AND d.content_id=r.content_id AND d.revision_id=r.revision_id AND v.content_id=c.id AND v.kind=c.kind
  AND CASE c.kind
   WHEN 'problem' THEN c.problem_id=p.id AND c.quiz_id IS NULL AND c.author_id::text=p.author_id AND c.track=p.track
    AND pr.revision_id IS NOT NULL AND pr.kind='problem' AND pr.content_id=c.id AND pr.problem_id=p.id
   WHEN 'quiz' THEN c.quiz_id=q.id AND c.problem_id IS NULL AND c.author_id=q.author_id AND c.track=q.track
    AND qr.revision_id IS NOT NULL AND qr.kind='quiz'
   ELSE false END)
 FROM public.review_decisions d
 LEFT JOIN public.content_reviews r ON r.id=d.review_id
 LEFT JOIN public.review_contents c ON c.id=r.content_id
 LEFT JOIN public.content_revisions v ON v.id=r.revision_id
 LEFT JOIN public.problem_review_revisions pr ON pr.revision_id=v.id
 LEFT JOIN public.quiz_revisions qr ON qr.revision_id=v.id
 LEFT JOIN public.problems p ON p.id=c.problem_id
 LEFT JOIN public.quizzes q ON q.id=c.quiz_id
 WHERE d.review_id=$1 AND d.id=$2`

func (p *ModerationDetailRepository) Read(ctx context.Context, reviewID, decisionID string) (moderationdetail.Record, error) {
	var r moderationdetail.Record
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if !moderationdetail.ValidID(reviewID) || !moderationdetail.ValidID(decisionID) {
		return r, moderationdetail.ErrInvalid
	}
	if p == nil || p.primary == nil {
		return r, moderationdetail.ErrUnavailable
	}
	var category, reason, comment sql.NullString
	var valid sql.NullBool
	err := p.primary.QueryRowContext(ctx, moderationDetailReadSQL, reviewID, decisionID).Scan(&r.ReviewID, &r.DecisionID, &r.ContentID, &r.RevisionID, &r.Kind, &r.Subject, &r.Decision, &category, &reason, &comment, &r.DecidedAt, &r.AuthorID, &r.Track, &r.Hidden, &r.Deleted, &valid)
	if err != nil {
		if ctx.Err() != nil {
			return moderationdetail.Record{}, ctx.Err()
		}
		if errors.Is(err, sql.ErrNoRows) {
			return moderationdetail.Record{}, moderationdetail.ErrNotFound
		}
		return moderationdetail.Record{}, moderationdetail.ErrUnavailable
	}
	r.Category = category.String
	if reason.Valid {
		text := reason.String
		r.Reason = &text
	}
	if comment.Valid {
		text := comment.String
		r.Comment = &text
	}
	if !valid.Valid || !valid.Bool || r.Validate() != nil || r.ReviewID != reviewID || r.DecisionID != decisionID {
		return moderationdetail.Record{}, moderationdetail.ErrUnavailable
	}
	if r.Deleted {
		return moderationdetail.Record{}, moderationdetail.ErrNotFound
	}
	if err := ctx.Err(); err != nil {
		return moderationdetail.Record{}, err
	}
	return r, nil
}
