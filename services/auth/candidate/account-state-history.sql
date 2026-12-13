-- CANDIDATE ONLY. Codex1 allocates the actual version AFTER reserved Auth00003,
-- owner/private grants and enrollment. Not discovered by runtime migrations.
-- +goose Up
LOCK TABLE public.users IN SHARE ROW EXCLUSIVE MODE;
-- Unknown legacy booleans are not authoritative historical states. Fail enrollment
-- atomically for owner reconciliation; never manufacture suspended/active facts.
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM public.users WHERE is_active IS NULL OR is_suspended IS NULL) THEN
        RAISE EXCEPTION 'account history enrollment requires explicit account state';
    END IF;
END $$;
-- +goose StatementEnd

CREATE TABLE public.auth_account_state_coverage (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    started_at timestamptz NOT NULL CHECK (isfinite(started_at))
);
CREATE TABLE public.auth_account_state_heads (
    user_id uuid PRIMARY KEY,
    revision bigint NOT NULL CHECK (revision > 0),
    effective_at timestamptz NOT NULL CHECK (isfinite(effective_at))
);
CREATE TABLE public.auth_account_state_facts (
    user_id uuid NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    effective_at timestamptz NOT NULL CHECK (isfinite(effective_at)),
    present boolean NOT NULL,
    active boolean NOT NULL,
    suspended boolean NOT NULL,
    PRIMARY KEY (user_id, revision),
    CHECK (present OR NOT active)
);
CREATE INDEX auth_account_state_cutoff ON public.auth_account_state_facts
    (user_id, effective_at DESC, revision DESC);

CREATE TABLE public.auth_rating_account_snapshots (
    rating_input_id uuid PRIMARY KEY,
    evidence_id uuid NOT NULL UNIQUE,
    request_json jsonb NOT NULL CHECK (jsonb_typeof(request_json) = 'object'),
    evidence_json jsonb NOT NULL CHECK (jsonb_typeof(evidence_json) = 'object')
);

-- One actual observed boundary for ALL retained accounts. Never users.created_at.
INSERT INTO public.auth_account_state_coverage (singleton, started_at)
VALUES (true, clock_timestamp());
INSERT INTO public.auth_account_state_heads (user_id, revision, effective_at)
SELECT u.id, 1, c.started_at FROM public.users u
CROSS JOIN public.auth_account_state_coverage c;
INSERT INTO public.auth_account_state_facts
    (user_id, revision, effective_at, present, active, suspended)
SELECT u.id, h.revision, h.effective_at, true,
    u.is_active IS TRUE, u.is_suspended IS DISTINCT FROM FALSE
FROM public.users u JOIN public.auth_account_state_heads h ON h.user_id = u.id;

-- +goose StatementBegin
CREATE FUNCTION public.capture_auth_account_state() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
    account_id uuid;
    is_present boolean;
    active_state boolean;
    suspended_state boolean;
    boundary timestamptz;
    observed_at timestamptz;
    next_revision bigint;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.id IS DISTINCT FROM OLD.id THEN
            RAISE EXCEPTION 'account identity is immutable';
        END IF;
        IF NEW.is_active IS NOT DISTINCT FROM OLD.is_active AND
           NEW.is_suspended IS NOT DISTINCT FROM OLD.is_suspended THEN
            RETURN NEW;
        END IF;
    END IF;
    IF TG_OP = 'DELETE' THEN
        IF OLD.is_active IS NULL OR OLD.is_suspended IS NULL THEN
            RAISE EXCEPTION 'account history requires explicit account state';
        END IF;
        account_id := OLD.id;
        is_present := false;
        active_state := false;
        suspended_state := OLD.is_suspended IS DISTINCT FROM FALSE;
    ELSE
        IF NEW.is_active IS NULL OR NEW.is_suspended IS NULL THEN
            RAISE EXCEPTION 'account history requires explicit account state';
        END IF;
        account_id := NEW.id;
        is_present := true;
        active_state := NEW.is_active IS TRUE;
        suspended_state := NEW.is_suspended IS DISTINCT FROM FALSE;
    END IF;
    -- Transaction-local shared barrier: concurrent state writers remain concurrent.
    -- A rare snapshot takes the matching exclusive barrier or reports unavailable.
    PERFORM pg_advisory_xact_lock_shared(4707198747791278932::bigint);
    SELECT started_at INTO STRICT boundary
      FROM public.auth_account_state_coverage WHERE singleton;
    observed_at := greatest(clock_timestamp(), boundary);
    INSERT INTO public.auth_account_state_heads AS head (user_id, revision, effective_at)
    VALUES (account_id, 1, observed_at)
    ON CONFLICT (user_id) DO UPDATE SET
        revision = head.revision + 1,
        effective_at = greatest(head.effective_at, EXCLUDED.effective_at)
    RETURNING revision, effective_at INTO next_revision, observed_at;
    INSERT INTO public.auth_account_state_facts
        (user_id, revision, effective_at, present, active, suspended)
    VALUES (account_id, next_revision, observed_at, is_present, active_state, suspended_state);
    IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER capture_auth_account_state
AFTER INSERT OR UPDATE OR DELETE ON public.users
FOR EACH ROW EXECUTE FUNCTION public.capture_auth_account_state();

-- +goose StatementBegin
CREATE FUNCTION public.reject_auth_account_history_mutation() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    RAISE EXCEPTION 'account state history is immutable';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER immutable_auth_account_state_facts
BEFORE UPDATE OR DELETE OR TRUNCATE ON public.auth_account_state_facts
FOR EACH STATEMENT EXECUTE FUNCTION public.reject_auth_account_history_mutation();
CREATE TRIGGER immutable_auth_account_state_coverage
BEFORE UPDATE OR DELETE OR TRUNCATE ON public.auth_account_state_coverage
FOR EACH STATEMENT EXECUTE FUNCTION public.reject_auth_account_history_mutation();
CREATE TRIGGER immutable_auth_rating_account_snapshots
BEFORE UPDATE OR DELETE OR TRUNCATE ON public.auth_rating_account_snapshots
FOR EACH STATEMENT EXECUTE FUNCTION public.reject_auth_account_history_mutation();
CREATE TRIGGER no_truncate_auth_account_history
BEFORE TRUNCATE ON public.users
FOR EACH STATEMENT EXECUTE FUNCTION public.reject_auth_account_history_mutation();

REVOKE ALL ON public.auth_account_state_coverage, public.auth_account_state_heads,
    public.auth_account_state_facts, public.auth_rating_account_snapshots FROM PUBLIC;
REVOKE ALL ON FUNCTION public.capture_auth_account_state(),
    public.reject_auth_account_history_mutation() FROM PUBLIC;
-- Promotion MUST supply accepted named grants: public Auth only owns users DML;
-- private snapshot role SELECTs coverage/facts/snapshots and INSERTs snapshots.
-- Neither runtime role may directly write heads/facts/coverage, disable triggers,
-- TRUNCATE users, or own these objects. Definer must be the owning migrator.

-- +goose Down
-- No automatic removal of captured history or immutable evidence.
-- +goose StatementBegin
DO $$ BEGIN
    RAISE EXCEPTION 'account history is retained; use an approved forward fix';
END $$;
-- +goose StatementEnd
