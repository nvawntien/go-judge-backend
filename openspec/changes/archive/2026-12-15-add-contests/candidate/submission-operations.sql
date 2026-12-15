-- NON-BREAKING candidate only: Submission-owned durable contest operation bridge.
-- Not an active Goose migration. No version number or runtime DDL is authorized.
-- Apply after the owning Submission schema in a disposable fixture, or promote
-- through the migration owner after review. No cross-database foreign keys.
CREATE TABLE contest_submission_operations (
 operation_id uuid PRIMARY KEY CHECK (operation_id <> '00000000-0000-0000-0000-000000000000'),
 contest_id uuid NOT NULL CHECK (contest_id <> '00000000-0000-0000-0000-000000000000'),
 user_id uuid NOT NULL CHECK (user_id <> '00000000-0000-0000-0000-000000000000'),
 problem_id bigint NOT NULL CHECK (problem_id > 0),
 -- Reserved from submissions' existing sequence; intentionally no FK until
 -- commit because PREPARED owns an identity before a submissions row exists.
 submission_id bigint NOT NULL UNIQUE CHECK (submission_id > 0),
 request_hash varchar(64) NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
 attempt_id uuid NOT NULL UNIQUE CHECK (attempt_id <> '00000000-0000-0000-0000-000000000000'),
 problem_title varchar(500) NOT NULL DEFAULT '',
 problem_slug text NOT NULL DEFAULT '',
 username varchar(255) NOT NULL,
 prepared_at timestamptz NOT NULL,
 state text NOT NULL CHECK (state IN ('PREPARED','COMMITTED','ABORTED')),
 -- Full immutable evidence JSON preserves RFC3339 nanosecond precision.
 admission jsonb,
 CHECK ((state = 'COMMITTED') = (admission IS NOT NULL)),
 CHECK (state <> 'COMMITTED' OR (length(problem_title) > 0 AND length(problem_slug) > 0)),
 CHECK (admission IS NULL OR (
  jsonb_typeof(admission) = 'object'
  AND admission ?& ARRAY['operation_id','contest_id','user_id','problem_id','submission_id','registration_id','schedule_revision','admitted_at']
  AND admission->>'operation_id' = operation_id::text
  AND admission->>'contest_id' = contest_id::text
  AND admission->>'user_id' = user_id::text
  AND (admission->>'problem_id')::bigint = problem_id
  AND (admission->>'submission_id')::bigint = submission_id
  AND (admission->>'registration_id')::uuid <> '00000000-0000-0000-0000-000000000000'::uuid
  AND (admission->>'schedule_revision')::bigint > 0
  AND length(admission->>'admitted_at') > 0
 ))
);
-- Do not expire or delete operations while a delayed Commit or reconciliation
-- can exist. A missing record is UNKNOWN, never terminal no-commit evidence.

-- The unique request row is inserted, locked, populated and committed in one
-- transaction. A missing/incomplete result never constitutes usable evidence.
CREATE TABLE contest_submission_reconciliations (
 request_id uuid PRIMARY KEY CHECK (request_id <> '00000000-0000-0000-0000-000000000000'),
 binding_digest varchar(64) NOT NULL CHECK (binding_digest ~ '^[0-9a-f]{64}$'),
 result jsonb
);
