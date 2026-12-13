package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// CommunityReviewLookup reads current owning review metadata from the primary.
// It is not a queue, eligibility/precheck authority or content/body reader.
// The existing Community application performs actor and TrackAccess checks;
// its owning UoW rechecks the binding under locks before any mutation.
type CommunityReviewLookup struct{ primary *sql.DB }

var _ community.ReviewLookup = (*CommunityReviewLookup)(nil)

// NewCommunityReviewLookup requires the owning Problem primary pool. Registration
// awaits the coordinated lifecycle schema promotion; runtime never executes DDL.
func NewCommunityReviewLookup(primary *sql.DB) *CommunityReviewLookup {
	return &CommunityReviewLookup{primary: primary}
}

// LEFT JOINs retain corrupt/missing witnesses instead of treating them as absent
// reviews. The consistency expression checks typed ownership and frozen input
// identities without projecting statement, testcase, solution or decision text.
const communityReviewLookupSQL = `SELECT r.id::text,r.content_id::text,r.revision_id::text,r.kind,
 r.dataset_id::text,r.reference_solution_revision_id::text,r.validator_revision,
 CASE c.kind WHEN 'problem' THEN p.author_id WHEN 'quiz' THEN q.author_id::text END,
 CASE c.kind WHEN 'problem' THEN p.track WHEN 'quiz' THEN q.track END,
 CASE c.kind WHEN 'problem' THEN p.id::text WHEN 'quiz' THEN q.id::text END,
 CASE c.kind WHEN 'problem' THEN p.deleted_at IS NOT NULL WHEN 'quiz' THEN q.deleted_at IS NOT NULL END,
 c.current_review_id::text,r.state,
 (c.id=r.content_id AND c.kind=r.kind AND c.author_id=r.author_id
  AND v.id=r.revision_id AND v.content_id=c.id AND v.kind=c.kind
  AND CASE c.kind
   WHEN 'problem' THEN c.problem_id=p.id AND c.problem_id>0 AND c.quiz_id IS NULL
    AND c.author_id::text=p.author_id AND c.track=p.track
    AND pr.revision_id=v.id AND pr.kind='problem' AND pr.content_id=c.id AND pr.problem_id=p.id
    AND pr.dataset_id=r.dataset_id AND pr.reference_solution_revision_id=r.reference_solution_revision_id
    AND r.validator_revision IS NULL AND qr.revision_id IS NULL
    AND ds.id=r.dataset_id AND ds.problem_id=p.id
    AND rs.id=r.reference_solution_revision_id AND rs.content_id=c.id AND rs.problem_id=p.id
   WHEN 'quiz' THEN c.quiz_id=q.id AND c.problem_id IS NULL
    AND c.author_id=q.author_id AND c.track=q.track
    AND qr.revision_id=v.id AND qr.kind='quiz' AND qr.validator_revision=r.validator_revision
    AND r.dataset_id IS NULL AND r.reference_solution_revision_id IS NULL AND pr.revision_id IS NULL
   ELSE false END)
 FROM public.content_reviews r
 LEFT JOIN public.review_contents c ON c.id=r.content_id
 LEFT JOIN public.content_revisions v ON v.id=r.revision_id
 LEFT JOIN public.problem_review_revisions pr ON pr.revision_id=v.id
 LEFT JOIN public.quiz_revisions qr ON qr.revision_id=v.id
 LEFT JOIN public.problems p ON p.id=c.problem_id
 LEFT JOIN public.quizzes q ON q.id=c.quiz_id
 LEFT JOIN public.problem_testcase_revisions ds ON ds.id=r.dataset_id
 LEFT JOIN public.reference_solution_revisions rs ON rs.id=r.reference_solution_revision_id
 WHERE r.id=$1`

func communityLookupUUID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

func (p *CommunityReviewLookup) Get(ctx context.Context, reviewID string) (community.Review, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return community.Review{}, err
	}
	if !communityLookupUUID(reviewID) {
		return community.Review{}, reviewlifecycle.ErrInvalid
	}
	if p == nil || p.primary == nil {
		return community.Review{}, reviewlifecycle.ErrUnavailable
	}
	var result community.Review
	var dataset, reference, validator, current sql.NullString
	var consistent sql.NullBool
	var state reviewlifecycle.State
	err := p.primary.QueryRowContext(ctx, communityReviewLookupSQL, reviewID).Scan(
		&result.Binding.ReviewID, &result.Binding.ContentID, &result.Binding.RevisionID, &result.Binding.Kind,
		&dataset, &reference, &validator, &result.AuthorID, &result.Track, &result.Subject, &result.Deleted,
		&current, &state, &consistent,
	)
	// Cancellation after successful I/O must never escape as successful metadata.
	if errCtx := ctx.Err(); errCtx != nil {
		return community.Review{}, errCtx
	}
	if errors.Is(err, sql.ErrNoRows) {
		return community.Review{}, domain.ErrProblemNotFound
	}
	if err != nil {
		return community.Review{}, reviewlifecycle.ErrUnavailable
	}
	result.Binding.DatasetID = dataset.String
	result.Binding.ReferenceSolutionRevisionID = reference.String
	result.Binding.ValidatorRevision = validator.String
	if !consistent.Valid || !consistent.Bool || result.Binding.Validate() != nil || result.Binding.ReviewID != reviewID || !communityLookupUUID(result.AuthorID) || !result.Track.Valid() {
		return community.Review{}, reviewlifecycle.ErrUnavailable
	}
	switch result.Binding.Kind {
	case reviewlifecycle.Problem:
		id, err := strconv.ParseInt(result.Subject, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != result.Subject || !dataset.Valid || !reference.Valid || validator.Valid {
			return community.Review{}, reviewlifecycle.ErrUnavailable
		}
	case reviewlifecycle.Quiz:
		if !communityLookupUUID(result.Subject) || dataset.Valid || reference.Valid || !validator.Valid {
			return community.Review{}, reviewlifecycle.ErrUnavailable
		}
	}
	switch state {
	case reviewlifecycle.Precheck, reviewlifecycle.PrecheckFailed, reviewlifecycle.Pending, reviewlifecycle.Claimed, reviewlifecycle.Decided, reviewlifecycle.Superseded:
	default:
		return community.Review{}, reviewlifecycle.ErrUnavailable
	}
	if current.Valid && !communityLookupUUID(current.String) {
		return community.Review{}, reviewlifecycle.ErrUnavailable
	}
	if !current.Valid || current.String != reviewID || state == reviewlifecycle.Superseded || result.Deleted {
		return community.Review{}, domain.ErrProblemNotFound
	}
	if err := ctx.Err(); err != nil {
		return community.Review{}, err
	}
	return result, nil
}
