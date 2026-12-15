-- psql as the Problem owner. Supply quiz_id, revision_id and difficulty via -v.
\set ON_ERROR_STOP on
BEGIN;
WITH approved AS (
    SELECT q.id, c.public_revision_id
    FROM public.quizzes q JOIN public.review_contents c ON c.quiz_id=q.id AND c.kind='quiz'
    JOIN public.content_reviews r ON (r.content_id,r.revision_id)=(c.id,c.public_revision_id)
    JOIN public.review_decisions d ON d.review_id=r.id
    WHERE q.id=:'quiz_id'::uuid AND c.public_revision_id=:'revision_id'::uuid
      AND c.author_id=q.author_id AND c.track=q.track AND NOT q.is_hidden AND q.deleted_at IS NULL
      AND r.state='decided' AND d.decision_type='approved'
    FOR UPDATE OF c,q
)
INSERT INTO public.quiz_difficulties(quiz_id,revision_id,difficulty)
VALUES ((SELECT id FROM approved), :'revision_id'::uuid, :'difficulty')
-- Exact retries do nothing. Any conflicting update hits the immutability trigger.
ON CONFLICT (quiz_id) DO UPDATE SET difficulty=excluded.difficulty
WHERE (quiz_difficulties.revision_id,quiz_difficulties.difficulty)
   IS DISTINCT FROM (excluded.revision_id,excluded.difficulty);
COMMIT;
