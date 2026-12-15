package postgres

import (
	"context"
	"database/sql"
	"errors"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// Only publication fields belong in the frozen snapshot. Never include draft
// owner information, source, credentials or private object locations.
const codingPublicFields = `jsonb_build_object(
 'slug',p.title_slug,'title',p.title,'difficulty',p.difficulty,'track',p.track,
 'input',p.input_format,'output',p.output_format,'examples',p.examples,
 'constraints',p.constraints,'hints',p.hints,'time',p.time_limit,'memory',p.memory_limit,
 'tags',coalesce((SELECT jsonb_agg(t.id ORDER BY t.id) FROM public.problem_tags pt JOIN public.tags t ON t.id=pt.tag_id WHERE pt.problem_id=p.id),'[]'::jsonb))`

const codingSnapshot = `pr.statement=p.description AND pr.metadata->'publication'=` + codingPublicFields + `
 AND tc.zip_object_key=ds.object_key AND tc.test_count=ds.test_count
 AND tc.version::text=pr.metadata->>'dataset_version'
 AND NOT EXISTS(SELECT FROM public.problem_contest_reservation_claims reserved WHERE reserved.problem_id=p.id)
 AND NOT EXISTS(SELECT FROM public.problem_tags pt LEFT JOIN public.tags t ON t.id=pt.tag_id
 WHERE pt.problem_id=p.id AND (t.id IS NULL OR NOT t.is_active OR t.deleted_at IS NOT NULL))`

const codingApprovalSQL = `SELECT p.id FROM public.review_contents c
 JOIN public.problems p ON p.id=c.problem_id AND p.author_id=c.author_id::text AND p.track=c.track
 JOIN public.content_reviews r ON r.id=c.current_review_id AND r.content_id=c.id AND r.author_id=c.author_id AND r.revision_id=c.draft_revision_id
 JOIN public.problem_review_revisions pr ON pr.content_id=c.id AND pr.revision_id=r.revision_id AND pr.problem_id=p.id
 JOIN public.problem_testcase_revisions ds ON ds.id=pr.dataset_id AND ds.id=r.dataset_id AND ds.problem_id=p.id
 JOIN public.test_cases tc ON tc.problem_id=p.id
 JOIN public.review_prechecks pc ON pc.id=r.successful_precheck_id AND pc.review_id=r.id AND pc.content_id=c.id AND pc.revision_id=r.revision_id
 JOIN public.review_reference_dispatches j ON j.review_id=r.id AND j.attempt_id=pc.attempt_id
 JOIN public.review_reference_claims k ON k.attempt_id=j.attempt_id
 WHERE c.id=$1 AND c.author_id=$2 AND c.kind='problem' AND c.public_revision_id IS NULL
 AND r.id=$3 AND r.state='claimed' AND r.claimed_by=$4 AND r.revision_id=$5
 AND ds.id=$6 AND pr.reference_solution_revision_id=$7 AND r.reference_solution_revision_id=$7
 AND pc.dataset_id=ds.id AND pc.reference_solution_revision_id=$7 AND pc.outcome='passed'
 AND pc.completed_at BETWEEN k.claimed_at AND r.pending_at AND pc.completed_at<j.deadline
 AND p.is_hidden AND p.deleted_at IS NULL AND ` + codingSnapshot + `
 FOR UPDATE OF p NOWAIT FOR SHARE OF tc NOWAIT`

const codingPublishPointer = `UPDATE public.review_contents SET public_revision_id=$2,draft_revision_id=NULL
 WHERE id=$1 AND kind='problem' AND draft_revision_id=$2 AND current_review_id=$3 AND public_revision_id IS NULL`
const codingPublishProblem = `UPDATE public.problems SET is_hidden=false,updated_at=clock_timestamp()
 WHERE id=$1 AND deleted_at IS NULL AND is_hidden`

func (t *reviewTransaction) checkCodingApproval(ctx context.Context, b d.FrozenBinding) (int64, error) {
	var problem int64
	err := t.tx.QueryRowContext(ctx, codingApprovalSQL, b.ContentID, t.command.AuthorID, b.ReviewID, t.command.ActorID, b.RevisionID, b.DatasetID, b.ReferenceSolutionRevisionID).Scan(&problem)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, d.ErrConflict
	}
	if err != nil {
		return 0, reviewUnitError(ctx, err)
	}
	// A tag may be deactivated without taking the problem lock. Check again
	// under the tag locks and retain them to the decision commit.
	var active bool
	err = t.tx.QueryRowContext(ctx, `SELECT coalesce(bool_and(is_active AND deleted_at IS NULL),true)
 FROM (SELECT t.is_active,t.deleted_at FROM public.problem_tags pt JOIN public.tags t ON t.id=pt.tag_id
 WHERE pt.problem_id=$1 ORDER BY t.id FOR SHARE OF t,pt NOWAIT) locked`, problem).Scan(&active)
	if err != nil {
		return 0, reviewUnitError(ctx, err)
	}
	if !active {
		return 0, d.ErrConflict
	}
	return problem, nil
}
