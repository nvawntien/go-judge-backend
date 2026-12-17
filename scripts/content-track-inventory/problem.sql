-- Owning Problem connection only. Include soft-deleted records intentionally.
BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout = '60s';
SELECT json_build_object(
 'schema_version', (SELECT max(version_id) FROM goose_db_version WHERE is_applied),
 'checks_valid', (SELECT count(*) = 2 FROM pg_constraint WHERE conrelid = 'public.problems'::regclass AND convalidated AND conname IN ('problems_track_supported','problems_track_dsa_only')),
 'problems', (SELECT coalesce(json_agg(json_build_object('id', id::text, 'track', track, 'soft_deleted', deleted_at IS NOT NULL) ORDER BY id), '[]'::json) FROM public.problems));
COMMIT;
