-- NON-BREAKING Submission-owned candidate; not an active Goose migration.
-- Depends on the owning Submission schema and submission-operations.sql.
-- Codex1 owns version allocation, promotion and least-privilege runtime grants.
CREATE TABLE contest_submission_finalizations (
 request_id uuid PRIMARY KEY CHECK (request_id <> '00000000-0000-0000-0000-000000000000'),
 contest_id uuid NOT NULL UNIQUE CHECK (contest_id <> '00000000-0000-0000-0000-000000000000'),
 manifest_digest varchar(64) NOT NULL CHECK (manifest_digest ~ '^[0-9a-f]{64}$'),
 -- NULL is a bound, pending command, never usable finalization evidence.
 -- Full JSON preserves admission/attempt timestamp precision for exact replay.
 result jsonb,
 CHECK (result IS NULL OR COALESCE((
  jsonb_typeof(result) = 'object'
  AND result ?& ARRAY['request_id','contest_id','snapshot_id','cutoff','complete','operations']
  AND result->>'request_id' = request_id::text
  AND result->>'contest_id' = contest_id::text
  AND result->'complete' = 'true'::jsonb
  AND jsonb_typeof(result->'operations') = 'array'
  AND (result->>'snapshot_id') ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
  AND (result->>'snapshot_id')::uuid <> '00000000-0000-0000-0000-000000000000'::uuid
  AND jsonb_typeof(result->'cutoff') = 'string'
  AND (result->>'cutoff') ~ 'Z$'
  AND isfinite((result->>'cutoff')::timestamptz)
 ), false))
);

-- No expiry/delete is safe: even a pending anchor permanently binds the command.
-- Once completed, the entire original result is immutable through later rejudges.
CREATE FUNCTION guard_contest_submission_finalization() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP = 'DELETE' OR TG_OP = 'TRUNCATE' THEN
  RAISE EXCEPTION 'contest finalization evidence is immutable';
 END IF;
 IF NEW.request_id IS DISTINCT FROM OLD.request_id
    OR NEW.contest_id IS DISTINCT FROM OLD.contest_id
    OR NEW.manifest_digest IS DISTINCT FROM OLD.manifest_digest THEN
  RAISE EXCEPTION 'contest finalization binding is immutable';
 END IF;
 IF OLD.result IS NOT NULL THEN
  RAISE EXCEPTION 'contest finalization result is immutable';
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER contest_submission_finalization_guard
 BEFORE UPDATE OR DELETE ON contest_submission_finalizations
 FOR EACH ROW EXECUTE FUNCTION guard_contest_submission_finalization();
CREATE TRIGGER contest_submission_finalization_truncate_guard
 BEFORE TRUNCATE ON contest_submission_finalizations
 FOR EACH STATEMENT EXECUTE FUNCTION guard_contest_submission_finalization();
