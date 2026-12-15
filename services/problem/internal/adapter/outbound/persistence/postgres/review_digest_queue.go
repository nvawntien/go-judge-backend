package postgres

import (
	"context"
	"database/sql"

	digest "go-judge-system/services/problem/internal/domain/reviewdigest"
)

// The private Digest runtime selects this observer after schema enrollment.
// Its per-call audit protects the result against missing or inconsistent rows.
// One statement observes both populations and every current authority witness;
// malformed rows never vanish through an inner join or become successful zeros.
const reviewLifecycleQueueSQL = `WITH observed AS MATERIALIZED (
 SELECT statement_timestamp() AS started, clock_timestamp() AS sampled, pg_current_snapshot()::text AS mvcc
), authority AS MATERIALIZED (
 SELECT c.id,c.kind,c.author_id,c.track,c.problem_id,c.quiz_id,c.current_review_id,
 p.id AS actual_problem,p.author_id AS problem_author,p.track AS problem_track,p.deleted_at AS problem_deleted,
 q.id AS actual_quiz,q.author_id AS quiz_author,q.track AS quiz_track,q.deleted_at AS quiz_deleted,
 r.id AS review_id,r.content_id AS review_content,r.revision_id,r.author_id AS review_author,r.kind AS review_kind,
 r.state,r.submitted_at,r.pending_at,r.claimed_by,r.claimed_at,r.dataset_id,r.reference_solution_revision_id,r.validator_revision,
 v.id AS actual_revision,v.kind AS revision_kind,v.content_id AS revision_content,
 pr.revision_id AS problem_payload,pr.dataset_id AS payload_dataset,pr.reference_solution_revision_id AS payload_solution,
 qr.revision_id AS quiz_payload,qr.validator_revision AS payload_validator,
 a.id AS admission_id,a.review_id AS admission_review,a.content_id AS admission_content,a.revision_id AS admission_revision,
 a.author_id AS admission_author,a.observed_at AS admission_observed,a.valid_until AS admission_until,
 k.id AS precheck_id,k.outcome,k.review_id AS precheck_review,k.content_id AS precheck_content,k.revision_id AS precheck_revision,
 k.dataset_id AS checked_dataset,k.reference_solution_revision_id AS checked_solution,k.validator_revision AS checked_validator,
 d.id AS decision_id,d.content_id AS decision_content,d.revision_id AS decision_revision,
 held.author_id AS reservation_author,
 terminal.id AS terminal_id,terminal.outcome AS terminal_outcome
 FROM public.review_contents c
 LEFT JOIN public.problems p ON p.id=c.problem_id
 LEFT JOIN public.quizzes q ON q.id=c.quiz_id
 LEFT JOIN public.content_reviews r ON r.id=c.current_review_id
 LEFT JOIN public.content_revisions v ON v.id=r.revision_id
 LEFT JOIN public.problem_review_revisions pr ON pr.revision_id=v.id
 LEFT JOIN public.quiz_revisions qr ON qr.revision_id=v.id
 LEFT JOIN public.review_admissions a ON a.id=r.admission_id
 LEFT JOIN public.review_prechecks k ON k.id=r.successful_precheck_id
 LEFT JOIN public.review_prechecks terminal ON terminal.id=r.terminal_precheck_id
 LEFT JOIN public.review_decisions d ON d.review_id=r.id
 LEFT JOIN public.review_reservations held ON held.review_id=r.id
), violations AS MATERIALIZED (
 SELECT 1 FROM authority x CROSS JOIN observed o WHERE
 x.kind IS NULL OR x.author_id IS NULL OR x.kind NOT IN ('problem','quiz') OR x.track IS NULL OR x.track NOT IN ('dsa','beyond-leetcode') OR
 (x.kind='problem' AND (x.actual_problem IS NULL OR x.quiz_id IS NOT NULL OR x.problem_author IS DISTINCT FROM x.author_id::text OR x.problem_track IS DISTINCT FROM x.track)) OR
 (x.kind='quiz' AND (x.actual_quiz IS NULL OR x.problem_id IS NOT NULL OR x.quiz_author IS DISTINCT FROM x.author_id OR x.quiz_track IS DISTINCT FROM x.track)) OR
 (x.current_review_id IS NOT NULL AND (x.review_id IS NULL OR x.review_content IS DISTINCT FROM x.id OR
  x.review_author IS DISTINCT FROM x.author_id OR x.review_kind IS DISTINCT FROM x.kind OR x.actual_revision IS NULL OR
  x.revision_content IS DISTINCT FROM x.id OR x.revision_kind IS DISTINCT FROM x.kind OR x.submitted_at>o.sampled OR
  x.state IS NULL OR x.state NOT IN ('precheck','precheck_failed','pending','claimed','decided','superseded') OR
  x.admission_id IS NULL OR x.admission_review IS DISTINCT FROM x.review_id OR x.admission_content IS DISTINCT FROM x.id OR
  x.admission_revision IS DISTINCT FROM x.revision_id OR x.admission_author IS DISTINCT FROM x.author_id OR
  x.admission_observed IS NULL OR x.admission_until IS NULL OR x.submitted_at<x.admission_observed OR x.submitted_at>=x.admission_until OR
  (x.kind='problem' AND (x.problem_payload IS NULL OR x.dataset_id IS NULL OR x.reference_solution_revision_id IS NULL OR
   x.payload_dataset IS DISTINCT FROM x.dataset_id OR x.payload_solution IS DISTINCT FROM x.reference_solution_revision_id)) OR
  (x.kind='quiz' AND (x.quiz_payload IS NULL OR x.validator_revision IS DISTINCT FROM 'quiz-v1' OR x.payload_validator IS DISTINCT FROM x.validator_revision)))) OR
 (x.state IN ('precheck','pending','claimed') AND (x.reservation_author IS DISTINCT FROM x.author_id OR x.problem_deleted IS NOT NULL OR x.quiz_deleted IS NOT NULL)) OR
 (x.state NOT IN ('precheck','pending','claimed') AND x.reservation_author IS NOT NULL) OR
 (x.state IN ('pending','claimed','decided') AND (x.pending_at IS NULL OR x.pending_at>o.sampled OR x.precheck_id IS NULL OR
  x.outcome IS DISTINCT FROM 'passed' OR x.precheck_review IS DISTINCT FROM x.review_id OR x.precheck_content IS DISTINCT FROM x.id OR
  x.precheck_revision IS DISTINCT FROM x.revision_id OR x.checked_dataset IS DISTINCT FROM x.dataset_id OR
  x.checked_solution IS DISTINCT FROM x.reference_solution_revision_id OR x.checked_validator IS DISTINCT FROM x.validator_revision)) OR
 (x.state='precheck_failed' AND (x.terminal_id IS NULL OR x.terminal_outcome IS DISTINCT FROM 'failed')) OR
 (x.state='claimed' AND (x.claimed_by IS NULL OR x.claimed_at IS NULL)) OR
 (x.state='pending' AND (x.claimed_by IS NOT NULL OR x.claimed_at IS NOT NULL)) OR
 ((x.state='decided') IS DISTINCT FROM (x.decision_id IS NOT NULL) AND x.review_id IS NOT NULL) OR
 (x.decision_id IS NOT NULL AND (x.decision_content IS DISTINCT FROM x.id OR x.decision_revision IS DISTINCT FROM x.revision_id))
 UNION ALL SELECT 1 FROM public.problems p LEFT JOIN public.review_contents c ON c.kind='problem' AND c.problem_id=p.id WHERE c.id IS NULL
 UNION ALL SELECT 1 FROM public.quizzes q LEFT JOIN public.review_contents c ON c.kind='quiz' AND c.quiz_id=q.id WHERE c.id IS NULL
 UNION ALL SELECT 1 FROM public.content_reviews r LEFT JOIN public.review_contents c ON c.id=r.content_id AND c.current_review_id=r.id WHERE r.state IN ('precheck','pending','claimed') AND c.id IS NULL
 UNION ALL SELECT 1 FROM public.review_reservations GROUP BY author_id HAVING count(*)>3
), audit AS MATERIALIZED (SELECT count(*) AS violations FROM violations), counts AS MATERIALIZED (
 SELECT count(*) FILTER(WHERE kind='problem') AS problems,count(*) FILTER(WHERE kind='quiz') AS quizzes
 FROM authority WHERE state IN ('pending','claimed') AND problem_deleted IS NULL AND quiz_deleted IS NULL
)
SELECT audit.violations,CASE WHEN audit.violations=0 THEN counts.problems END,CASE WHEN audit.violations=0 THEN counts.quizzes END,
 floor(extract(epoch FROM started))::bigint,((extract(epoch FROM started)-floor(extract(epoch FROM started)))*1000000000)::integer,
 floor(extract(epoch FROM sampled))::bigint,((extract(epoch FROM sampled)-floor(extract(epoch FROM sampled)))*1000000000)::integer,mvcc
 FROM audit CROSS JOIN counts CROSS JOIN observed`

func observeReviewLifecycleQueue(ctx context.Context, tx *sql.Tx, _ digest.Binding) (reviewDigestObservation, error) {
	if tx == nil {
		return reviewDigestObservation{}, digest.ErrUnavailable
	}
	var result reviewDigestObservation
	var violations int64
	var problems, quizzes sql.NullInt64
	err := tx.QueryRowContext(ctx, reviewLifecycleQueueSQL).Scan(&violations, &problems, &quizzes, &result.StatementStarted.Seconds, &result.StatementStarted.Nanos, &result.ObservedAt.Seconds, &result.ObservedAt.Nanos, &result.MVCCSnapshot)
	if err != nil {
		return reviewDigestObservation{}, reviewDigestStorageError(ctx, err)
	}
	if violations != 0 || !problems.Valid || !quizzes.Valid || problems.Int64 < 0 || quizzes.Int64 < 0 || result.MVCCSnapshot == "" {
		return reviewDigestObservation{}, digest.ErrUnavailable
	}
	if err = ctx.Err(); err != nil {
		return reviewDigestObservation{}, err
	}
	result.ProblemCount = problems.Int64
	result.QuizCount = quizzes.Int64
	return result, nil
}

// VerifyReviewDigestRuntimeSchema rejects incomplete source visibility and
// request grants that could rewrite a binding or delete its durable outcome.
func VerifyReviewDigestRuntimeSchema(ctx context.Context, db *sql.DB) error {
	if err := VerifyCommunityRuntimeSchema(ctx, db); err != nil {
		return err
	}
	var ok bool
	if err := db.QueryRowContext(ctx, reviewDigestRuntimeSQL).Scan(&ok); err != nil || !ok {
		return digest.ErrUnavailable
	}
	return nil
}

const reviewDigestRuntimeSQL = `WITH sources(tab) AS (VALUES
 ('problems'),('quizzes'),('review_contents'),('content_reviews'),('content_revisions'),
 ('problem_review_revisions'),('quiz_revisions'),('review_admissions'),('review_prechecks'),
 ('review_decisions'),('review_reservations'),('review_digest_requests')
), grants(col,bind) AS (VALUES
 ('request_id',true),('caller',true),('purpose',true),('due_seconds',true),('due_nanos',true),
 ('expires_seconds',true),('expires_nanos',true),('state',false),('snapshot_id',false),
 ('statement_seconds',false),('statement_nanos',false),('observed_seconds',false),
 ('observed_nanos',false),('problem_count',false),('quiz_count',false),('mvcc_snapshot',false)
)
SELECT NOT EXISTS (SELECT FROM sources WHERE row_security_active('public.'||tab)
  OR NOT has_table_privilege(current_user,'public.'||tab,'SELECT'))
 AND NOT has_table_privilege(current_user,'public.review_digest_requests','INSERT,UPDATE,DELETE')
 AND NOT EXISTS (SELECT FROM grants WHERE
  has_column_privilege(current_user,'public.review_digest_requests',col,'INSERT') IS DISTINCT FROM bind
  OR has_column_privilege(current_user,'public.review_digest_requests',col,'UPDATE') IS DISTINCT FROM (NOT bind))
 AND (SELECT count(*)=2 FROM pg_trigger WHERE tgrelid='public.review_digest_requests'::regclass
  AND tgname IN ('review_digest_request_immutable','review_digest_request_no_truncate')
  AND tgenabled IN ('O','A'))`
