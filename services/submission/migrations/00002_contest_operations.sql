-- +goose Up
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
-- +goose StatementBegin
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
-- +goose StatementEnd
CREATE TRIGGER contest_submission_finalization_guard
 BEFORE UPDATE OR DELETE ON contest_submission_finalizations
 FOR EACH ROW EXECUTE FUNCTION guard_contest_submission_finalization();
CREATE TRIGGER contest_submission_finalization_truncate_guard
 BEFORE TRUNCATE ON contest_submission_finalizations
 FOR EACH STATEMENT EXECUTE FUNCTION guard_contest_submission_finalization();
CREATE INDEX idx_outbox_priority_contest_fifo ON outbox_messages (created_at,id)
 WHERE status='PENDING' AND retry_count<5 AND topic='judge.submission.jobs.contest';
CREATE INDEX idx_outbox_priority_normal_fifo ON outbox_messages (created_at,id)
 WHERE status='PENDING' AND retry_count<5 AND topic<>'judge.submission.jobs.contest';
-- Covers unactivated (empty Contest topic) FIFO selection as well.
CREATE INDEX idx_outbox_priority_pending_fifo ON outbox_messages (created_at,id)
 WHERE status='PENDING' AND retry_count<5;
CREATE TABLE outbox_registry_versions(version text PRIMARY KEY, fingerprint text NOT NULL);
CREATE TABLE outbox_streams (
 producer text NOT NULL, kind text NOT NULL, aggregate_key text NOT NULL,
 mapping_version text NOT NULL, mapping_fingerprint text NOT NULL, next_sequence bigint NOT NULL DEFAULT 0,
 PRIMARY KEY(producer,kind,aggregate_key)
);
CREATE TABLE outbox_facts (
 id text PRIMARY KEY, event_id text UNIQUE, producer text NOT NULL, kind text NOT NULL,
 aggregate_key text NOT NULL, source text NOT NULL, fact_time text NOT NULL,
 sequence bigint NOT NULL CHECK(sequence>0), mapping_version text NOT NULL, mapping_fingerprint text NOT NULL,
 UNIQUE(producer,kind,aggregate_key,sequence)
);
CREATE TABLE outbox_publications (
 id text PRIMARY KEY, fact_id text NOT NULL REFERENCES outbox_facts(id),
 full_type text NOT NULL, destination text NOT NULL, message_key text NOT NULL,
 lane text NOT NULL, payload bytea NOT NULL, state text NOT NULL DEFAULT 'PENDING'
 CHECK(state IN ('PENDING','CLAIMED','RETRY_WAIT','FAILED','PUBLISHED')),
 generation bigint NOT NULL DEFAULT 0, token text NOT NULL DEFAULT '', owner text NOT NULL DEFAULT '',
 expires_at timestamptz, next_attempt_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 dispatch_generation bigint NOT NULL DEFAULT -1, outcome_generation bigint NOT NULL DEFAULT -1, dispatch_count bigint NOT NULL DEFAULT 0,
 retry_steps bigint NOT NULL DEFAULT 0,
 failed_send_count bigint NOT NULL DEFAULT 0, uncertain_count bigint NOT NULL DEFAULT 0,
 legacy_retry_baseline bigint NOT NULL DEFAULT 0,
 disposition text NOT NULL DEFAULT '', reason text NOT NULL DEFAULT '',
 partition integer, broker_offset bigint, published_at timestamptz,
 CHECK(dispatch_generation<=generation AND outcome_generation<=generation),
 CHECK(state<>'PUBLISHED' OR (dispatch_generation=generation AND outcome_generation=generation AND partition IS NOT NULL AND broker_offset IS NOT NULL AND partition>=0 AND broker_offset>=0)),
 UNIQUE(fact_id,destination,full_type), UNIQUE(fact_id,destination,lane)
);
CREATE INDEX outbox_eligibility ON outbox_publications(state,next_attempt_at);
CREATE TABLE outbox_recovery_actions (
 action_id text PRIMARY KEY, publication_id text NOT NULL REFERENCES outbox_publications(id),
 expected_generation bigint NOT NULL, acted_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Contest operation evidence is forward-only'; END $$;
-- +goose StatementEnd
