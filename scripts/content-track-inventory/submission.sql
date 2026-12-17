-- Owning Submission connection only. No user identity, source or title export.
BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout = '60s';
SELECT json_build_object(
 'schema_version', (SELECT max(version_id) FROM goose_db_version WHERE is_applied),
 'submission_count', (SELECT count(*) FROM public.submissions),
 'associations', (SELECT coalesce(json_agg(json_build_object('problem_id', problem_id::text, 'title_sha256', title_sha256, 'count', n) ORDER BY problem_id, title_sha256), '[]'::json) FROM (SELECT problem_id, encode(sha256(convert_to(problem_name, 'UTF8')), 'hex') AS title_sha256, count(*) AS n FROM public.submissions GROUP BY problem_id, encode(sha256(convert_to(problem_name, 'UTF8')), 'hex')) a));
COMMIT;
