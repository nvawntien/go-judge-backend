-- UNPROMOTED CANDIDATE ONLY. Not an active migration; reserves no version.
-- Owning database: problem_db. No queue/Quiz completeness is implied.
-- +goose Up
CREATE TABLE public.review_digest_requests (
    request_id uuid PRIMARY KEY,
    caller text NOT NULL CHECK (length(caller) BETWEEN 1 AND 512),
    purpose text NOT NULL CHECK (purpose = 'review-digest-counts-r2'),
    due_seconds bigint NOT NULL CHECK (due_seconds BETWEEN -62135596800 AND 253402300799),
    due_nanos integer NOT NULL CHECK (due_nanos = 0),
    state text NOT NULL DEFAULT 'prepared' CHECK (state IN ('prepared', 'ready', 'evicted')),
    snapshot_id uuid UNIQUE,
    statement_seconds bigint,
    statement_nanos integer,
    observed_seconds bigint,
    observed_nanos integer,
    expires_seconds bigint NOT NULL,
    expires_nanos integer NOT NULL CHECK (expires_nanos = 0),
    problem_count bigint,
    quiz_count bigint,
    mvcc_snapshot text,
    CHECK (request_id <> '00000000-0000-0000-0000-000000000000'),
    CHECK (expires_seconds = due_seconds + 900),
    CHECK ((due_seconds + 25200) % 86400 = 32400),
    CHECK (snapshot_id IS NULL OR snapshot_id <> '00000000-0000-0000-0000-000000000000'),
    CHECK (statement_nanos IS NULL OR statement_nanos BETWEEN 0 AND 999999999),
    CHECK (observed_nanos IS NULL OR observed_nanos BETWEEN 0 AND 999999999),
    CHECK (statement_seconds IS NULL OR statement_seconds BETWEEN due_seconds AND expires_seconds - 1),
    CHECK (observed_seconds IS NULL OR observed_seconds BETWEEN due_seconds AND expires_seconds - 1),
    CHECK (statement_seconds IS NULL OR (statement_seconds, statement_nanos) <= (observed_seconds, observed_nanos)),
    CHECK (problem_count IS NULL OR problem_count BETWEEN 0 AND 9007199254740991),
    CHECK (quiz_count IS NULL OR quiz_count BETWEEN 0 AND 9007199254740991),
    CHECK (
      (state = 'prepared' AND snapshot_id IS NULL AND statement_seconds IS NULL AND statement_nanos IS NULL
       AND observed_seconds IS NULL AND observed_nanos IS NULL AND problem_count IS NULL AND quiz_count IS NULL AND mvcc_snapshot IS NULL)
      OR (state = 'ready' AND snapshot_id IS NOT NULL AND statement_seconds IS NOT NULL AND statement_nanos IS NOT NULL
       AND observed_seconds IS NOT NULL AND observed_nanos IS NOT NULL AND problem_count IS NOT NULL AND quiz_count IS NOT NULL
       AND mvcc_snapshot IS NOT NULL AND length(mvcc_snapshot) BETWEEN 1 AND 4096)
      OR (state = 'evicted' AND problem_count IS NULL AND quiz_count IS NULL AND (
        (snapshot_id IS NULL AND statement_seconds IS NULL AND statement_nanos IS NULL
         AND observed_seconds IS NULL AND observed_nanos IS NULL AND mvcc_snapshot IS NULL)
        OR (snapshot_id IS NOT NULL AND statement_seconds IS NOT NULL AND statement_nanos IS NOT NULL
         AND observed_seconds IS NOT NULL AND observed_nanos IS NOT NULL AND mvcc_snapshot IS NOT NULL
         AND length(mvcc_snapshot) BETWEEN 1 AND 4096)
      ))
    )
);

-- +goose StatementBegin
CREATE FUNCTION public.guard_review_digest_request() RETURNS trigger LANGUAGE plpgsql
SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP IN ('DELETE', 'TRUNCATE') THEN
        RAISE EXCEPTION 'review digest identity is retained';
    END IF;
    IF TG_OP = 'INSERT' THEN
        IF NEW.state <> 'prepared' THEN
            RAISE EXCEPTION 'review digest must begin prepared';
        END IF;
        RETURN NEW;
    END IF;
    IF (NEW.request_id, NEW.caller, NEW.purpose, NEW.due_seconds, NEW.due_nanos, NEW.expires_seconds, NEW.expires_nanos)
       IS DISTINCT FROM
       (OLD.request_id, OLD.caller, OLD.purpose, OLD.due_seconds, OLD.due_nanos, OLD.expires_seconds, OLD.expires_nanos) THEN
        RAISE EXCEPTION 'review digest binding is immutable';
    END IF;
    IF OLD.state = 'evicted' OR NEW.state = 'prepared' THEN
        RAISE EXCEPTION 'review digest cannot be recreated';
    END IF;
    IF NEW.state = 'evicted' THEN
        -- Retention authority is the actual database wall clock. Neither the
        -- caller's timestamps, a custom GUC nor the repository's test clock can
        -- shorten the immutable recovery window. Integer native evidence stays
        -- exact; no timestamptz/double-precision round trip is involved.
        IF EXTRACT(EPOCH FROM pg_catalog.clock_timestamp()) <
           OLD.expires_seconds::numeric + OLD.expires_nanos::numeric / 1000000000 THEN
            RAISE EXCEPTION 'review digest evidence is retained until expiry';
        END IF;
        IF (NEW.snapshot_id, NEW.statement_seconds, NEW.statement_nanos,
            NEW.observed_seconds, NEW.observed_nanos, NEW.mvcc_snapshot)
           IS DISTINCT FROM
           (OLD.snapshot_id, OLD.statement_seconds, OLD.statement_nanos,
            OLD.observed_seconds, OLD.observed_nanos, OLD.mvcc_snapshot) THEN
            RAISE EXCEPTION 'review digest eviction cannot fabricate evidence';
        END IF;
    END IF;
    IF OLD.state = 'ready' THEN
        IF NEW.state <> 'evicted' THEN
            RAISE EXCEPTION 'review digest evidence is immutable';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER review_digest_request_immutable BEFORE INSERT OR UPDATE OR DELETE ON public.review_digest_requests
    FOR EACH ROW EXECUTE FUNCTION public.guard_review_digest_request();
CREATE TRIGGER review_digest_request_no_truncate BEFORE TRUNCATE ON public.review_digest_requests
    FOR EACH STATEMENT EXECUTE FUNCTION public.guard_review_digest_request();

-- Promotion/grant requirements: the runtime role must not own this database,
-- table, function or schema and must receive only the required SELECT/INSERT/UPDATE
-- privileges. DELETE and TRUNCATE must be denied directly and through inherited
-- memberships. It must have no owner/superuser/role escalation, trigger-disable,
-- schema/function replacement, or session_replication_role SET privilege.
-- These triggers defend the permitted DML paths; they cannot constrain a DDL
-- owner or superuser. Exact role/grant validation remains a promotion gate.
-- No runtime DDL, cleanup job, coverage assertion, grants, active version pin or Down path.
