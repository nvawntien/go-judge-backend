-- UNPROMOTED owning problem_db candidate; reserves no migration version.
-- Requires separately reviewed 00004 immutable foundation. No DDL execution,
-- backfill, external receipt acceptance, writer cutover or live coverage implied.
-- +goose Up
CREATE TABLE public.review_author_admission_locks (
    author_id uuid PRIMARY KEY CHECK (author_id <> '00000000-0000-0000-0000-000000000000')
);
ALTER TABLE public.review_contents ADD CONSTRAINT review_contents_author_identity UNIQUE (id, author_id);
ALTER TABLE public.review_contents ADD COLUMN draft_revision_id uuid;
ALTER TABLE public.review_contents ADD COLUMN public_revision_id uuid;
ALTER TABLE public.review_contents ADD COLUMN current_review_id uuid;
ALTER TABLE public.review_contents ADD CONSTRAINT review_draft_same_content
    FOREIGN KEY (id, draft_revision_id) REFERENCES public.content_revisions(content_id, id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE public.review_contents ADD CONSTRAINT review_public_same_content
    FOREIGN KEY (id, public_revision_id) REFERENCES public.content_revisions(content_id, id) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE public.content_reviews (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    content_id uuid NOT NULL,
    revision_id uuid NOT NULL,
    author_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('problem','quiz')),
    dataset_id uuid,
    reference_solution_revision_id uuid,
    validator_revision text,
    admission_id uuid NOT NULL,
    successful_precheck_id uuid,
    terminal_precheck_id uuid,
    state text NOT NULL CHECK (state IN ('precheck','precheck_failed','pending','claimed','decided','superseded')),
    submitted_at timestamptz NOT NULL,
    pending_at timestamptz,
    claimed_by uuid CHECK (claimed_by <> '00000000-0000-0000-0000-000000000000'),
    claimed_at timestamptz,
    FOREIGN KEY (content_id,author_id) REFERENCES public.review_contents(id,author_id),
    FOREIGN KEY (content_id,revision_id) REFERENCES public.content_revisions(content_id,id),
    FOREIGN KEY (content_id,kind) REFERENCES public.review_contents(id,kind),
    CHECK ((kind='problem' AND dataset_id IS NOT NULL AND reference_solution_revision_id IS NOT NULL AND validator_revision IS NULL)
        OR (kind='quiz' AND dataset_id IS NULL AND reference_solution_revision_id IS NULL AND validator_revision='quiz-v1')),
    CHECK ((state IN ('pending','claimed','decided') AND pending_at IS NOT NULL AND successful_precheck_id IS NOT NULL)
        OR state IN ('precheck','precheck_failed','superseded')),
    CHECK ((state='precheck_failed' AND terminal_precheck_id IS NOT NULL) OR state <> 'precheck_failed'),
    CHECK ((state IN ('precheck','precheck_failed') AND pending_at IS NULL AND successful_precheck_id IS NULL AND claimed_by IS NULL AND claimed_at IS NULL)
        OR state NOT IN ('precheck','precheck_failed')),
    CHECK (claimed_at IS NULL OR (pending_at IS NOT NULL AND claimed_at >= pending_at)),
    CHECK ((state='pending' AND claimed_by IS NULL AND claimed_at IS NULL)
        OR (state='claimed' AND claimed_by IS NOT NULL AND claimed_at IS NOT NULL)
        OR state NOT IN ('pending','claimed')),
    UNIQUE (content_id,id), UNIQUE (id,author_id), UNIQUE (id,content_id,revision_id)
);
CREATE UNIQUE INDEX review_one_live_cycle ON public.content_reviews(content_id)
    WHERE state IN ('precheck','pending','claimed');
ALTER TABLE public.review_contents ADD CONSTRAINT review_current_same_content
    FOREIGN KEY (id,current_review_id) REFERENCES public.content_reviews(content_id,id) DEFERRABLE INITIALLY DEFERRED;

-- These are retained receipt bytes, NOT a substitute for external-owner contract
-- verification. Accepted application authority must validate exact native caller,
-- binding, policy, freshness and decisions before writing. No caller boolean
-- establishes coverage and no native wire shape is invented by this candidate.
CREATE TABLE public.review_admissions (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    review_id uuid NOT NULL UNIQUE,
    content_id uuid NOT NULL,
    revision_id uuid NOT NULL,
    author_id uuid NOT NULL,
    auth_receipt bytea NOT NULL CHECK (octet_length(auth_receipt) > 0),
    submission_receipt bytea NOT NULL CHECK (octet_length(submission_receipt) > 0),
    track_receipt bytea NOT NULL CHECK (octet_length(track_receipt) > 0),
    observed_at timestamptz NOT NULL,
    valid_until timestamptz NOT NULL CHECK (valid_until > observed_at),
    FOREIGN KEY (review_id,content_id,revision_id) REFERENCES public.content_reviews(id,content_id,revision_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (review_id,author_id) REFERENCES public.content_reviews(id,author_id) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (id,review_id,content_id,revision_id)
);
ALTER TABLE public.content_reviews ADD CONSTRAINT review_exact_admission
    FOREIGN KEY (admission_id,id,content_id,revision_id) REFERENCES public.review_admissions(id,review_id,content_id,revision_id) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE public.review_prechecks (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    attempt_id uuid NOT NULL UNIQUE CHECK (attempt_id <> '00000000-0000-0000-0000-000000000000'),
    review_id uuid NOT NULL,
    content_id uuid NOT NULL,
    revision_id uuid NOT NULL,
    outcome text NOT NULL CHECK (outcome IN ('passed','failed','infrastructure')),
    dataset_id uuid,
    reference_solution_revision_id uuid,
    validator_revision text,
    authority_receipt bytea NOT NULL CHECK (octet_length(authority_receipt) > 0),
    completed_at timestamptz NOT NULL,
    FOREIGN KEY (review_id,content_id,revision_id) REFERENCES public.content_reviews(id,content_id,revision_id),
    UNIQUE (id,review_id,content_id,revision_id)
);
ALTER TABLE public.content_reviews ADD CONSTRAINT review_exact_successful_precheck
    FOREIGN KEY (successful_precheck_id,id,content_id,revision_id) REFERENCES public.review_prechecks(id,review_id,content_id,revision_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE public.content_reviews ADD CONSTRAINT review_exact_terminal_precheck
    FOREIGN KEY (terminal_precheck_id,id,content_id,revision_id) REFERENCES public.review_prechecks(id,review_id,content_id,revision_id) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE public.review_decisions (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    review_id uuid NOT NULL UNIQUE,
    content_id uuid NOT NULL,
    revision_id uuid NOT NULL,
    decided_by uuid NOT NULL CHECK (decided_by <> '00000000-0000-0000-0000-000000000000'),
    decision_type text NOT NULL CHECK (decision_type IN ('approved','changes_requested','rejected')),
    category text CHECK (category IN ('broken','quality','duplicate','policy','other')),
    reason text,
    comment text,
    decided_at timestamptz NOT NULL,
    FOREIGN KEY (review_id,content_id,revision_id) REFERENCES public.content_reviews(id,content_id,revision_id),
    CHECK (decision_type='rejected' OR category IS NULL),
    CHECK (decision_type <> 'changes_requested' OR (comment IS NOT NULL AND length(btrim(comment)) > 0)),
    CHECK (decision_type <> 'rejected' OR (reason IS NOT NULL AND length(btrim(reason)) > 0 AND category IS NOT NULL AND length(btrim(category)) > 0))
);
CREATE TABLE public.review_reservations (
    review_id uuid PRIMARY KEY,
    author_id uuid NOT NULL REFERENCES public.review_author_admission_locks(author_id),
    slot integer NOT NULL CHECK (slot BETWEEN 1 AND 3),
    FOREIGN KEY (review_id,author_id) REFERENCES public.content_reviews(id,author_id),
    UNIQUE (author_id,slot)
);
CREATE TABLE public.review_commands (
    command_id uuid PRIMARY KEY CHECK (command_id <> '00000000-0000-0000-0000-000000000000'),
    author_id uuid NOT NULL,
    actor_id uuid NOT NULL CHECK (actor_id <> '00000000-0000-0000-0000-000000000000'),
    content_id uuid NOT NULL,
    revision_id uuid NOT NULL,
    purpose text NOT NULL CHECK (purpose IN ('submit','complete-precheck','claim','decide','delete','supersede')),
    payload_sha256 text NOT NULL CHECK (payload_sha256 ~ '^[0-9a-f]{64}$'),
    outcome_id uuid NOT NULL CHECK (outcome_id <> '00000000-0000-0000-0000-000000000000'),
    FOREIGN KEY (content_id,author_id) REFERENCES public.review_contents(id,author_id),
    FOREIGN KEY (content_id,revision_id) REFERENCES public.content_revisions(content_id,id)
);

-- Replace only the foundation's all-column UPDATE denial for anchors. Identity
-- remains fixed; pointers may move only within their same-content FK boundaries.
DROP TRIGGER review_revision_immutable ON public.review_contents;
-- +goose StatementBegin
CREATE FUNCTION public.guard_review_content_identity() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
    IF TG_OP='DELETE' THEN RAISE EXCEPTION 'review content identity retained'; END IF;
    IF TG_OP='INSERT' THEN
        IF NEW.draft_revision_id IS NOT NULL OR NEW.public_revision_id IS NOT NULL OR NEW.current_review_id IS NOT NULL THEN
            RAISE EXCEPTION 'initial review pointers must be empty';
        END IF;
        RETURN NEW;
    END IF;
    IF (NEW.id,NEW.kind,NEW.problem_id,NEW.quiz_id,NEW.author_id,NEW.track)
       IS DISTINCT FROM (OLD.id,OLD.kind,OLD.problem_id,OLD.quiz_id,OLD.author_id,OLD.track) THEN
        RAISE EXCEPTION 'review content identity immutable';
    END IF;
    PERFORM 1 FROM public.review_author_admission_locks WHERE author_id=NEW.author_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'review content author lock missing'; END IF;
    IF NEW.draft_revision_id IS DISTINCT FROM OLD.draft_revision_id AND EXISTS (
        SELECT 1 FROM public.content_reviews WHERE content_id=NEW.id AND state IN ('precheck','pending','claimed')
    ) THEN RAISE EXCEPTION 'live submitted content cannot be edited'; END IF;
    IF NEW.public_revision_id IS DISTINCT FROM OLD.public_revision_id THEN
        IF NEW.public_revision_id IS NULL OR NOT EXISTS (
            SELECT 1 FROM public.content_reviews r JOIN public.review_decisions d ON d.review_id=r.id
            WHERE r.content_id=NEW.id AND r.revision_id=NEW.public_revision_id AND r.state='decided' AND d.decision_type='approved'
        ) THEN RAISE EXCEPTION 'published revision requires approved owning decision'; END IF;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER review_content_identity BEFORE INSERT OR UPDATE OR DELETE ON public.review_contents
    FOR EACH ROW EXECUTE FUNCTION public.guard_review_content_identity();

-- +goose StatementBegin
CREATE FUNCTION public.guard_review_cycle() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE payload public.problem_review_revisions; quiz public.quiz_revisions;
BEGIN
    IF TG_OP='DELETE' THEN RAISE EXCEPTION 'review cycle identity retained'; END IF;
    PERFORM 1 FROM public.review_author_admission_locks WHERE author_id=NEW.author_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'review cycle author lock missing'; END IF;
    IF TG_OP='INSERT' THEN
        IF NEW.state <> 'precheck' OR NEW.pending_at IS NOT NULL OR NEW.successful_precheck_id IS NOT NULL
           OR NEW.terminal_precheck_id IS NOT NULL OR NEW.claimed_by IS NOT NULL OR NEW.claimed_at IS NOT NULL THEN
            RAISE EXCEPTION 'review must begin with admitted precheck';
        END IF;
        NEW.submitted_at := pg_catalog.clock_timestamp();
    END IF;
    IF TG_OP='UPDATE' THEN
        IF NEW.state='pending' AND OLD.state='precheck' THEN
            NEW.pending_at := pg_catalog.clock_timestamp();
        ELSIF NEW.pending_at IS DISTINCT FROM OLD.pending_at OR NEW.successful_precheck_id IS DISTINCT FROM OLD.successful_precheck_id THEN
            RAISE EXCEPTION 'successful precheck evidence only at Pending transition';
        END IF;
        IF NEW.terminal_precheck_id IS DISTINCT FROM OLD.terminal_precheck_id AND NOT (OLD.state='precheck' AND NEW.state='precheck_failed') THEN
            RAISE EXCEPTION 'terminal precheck evidence only at definite failure';
        END IF;
        IF OLD.state='pending' AND NEW.state='claimed' THEN
            NEW.claimed_at := pg_catalog.clock_timestamp();
        ELSIF OLD.state='claimed' AND NEW.state='pending' THEN
            IF NEW.claimed_by IS NOT NULL OR NEW.claimed_at IS NOT NULL THEN RAISE EXCEPTION 'claim release must clear ownership'; END IF;
        ELSIF (NEW.claimed_by,NEW.claimed_at) IS DISTINCT FROM (OLD.claimed_by,OLD.claimed_at) THEN
            RAISE EXCEPTION 'claim ownership only changes at claim or release';
        END IF;
        IF OLD.state IN ('precheck_failed','decided','superseded') THEN RAISE EXCEPTION 'terminal review immutable'; END IF;
        IF OLD.state='claimed' AND NEW.state <> 'pending' AND (NEW.claimed_by,NEW.claimed_at) IS DISTINCT FROM (OLD.claimed_by,OLD.claimed_at) THEN
            RAISE EXCEPTION 'claim ownership cannot be replaced';
        END IF;
        IF (NEW.id,NEW.content_id,NEW.revision_id,NEW.author_id,NEW.kind,NEW.dataset_id,
            NEW.reference_solution_revision_id,NEW.validator_revision,NEW.admission_id,NEW.submitted_at)
           IS DISTINCT FROM (OLD.id,OLD.content_id,OLD.revision_id,OLD.author_id,OLD.kind,OLD.dataset_id,
            OLD.reference_solution_revision_id,OLD.validator_revision,OLD.admission_id,OLD.submitted_at)
           OR (OLD.successful_precheck_id IS NOT NULL AND NEW.successful_precheck_id IS DISTINCT FROM OLD.successful_precheck_id)
           OR (OLD.terminal_precheck_id IS NOT NULL AND NEW.terminal_precheck_id IS DISTINCT FROM OLD.terminal_precheck_id)
           OR (OLD.pending_at IS NOT NULL AND NEW.pending_at IS DISTINCT FROM OLD.pending_at) THEN
            RAISE EXCEPTION 'review frozen binding immutable';
        END IF;
        IF NEW.state IS DISTINCT FROM OLD.state AND NOT (
           (OLD.state='precheck' AND NEW.state IN ('pending','precheck_failed','superseded')) OR
           (OLD.state='pending' AND NEW.state IN ('claimed','superseded')) OR
           (OLD.state='claimed' AND NEW.state IN ('pending','decided','superseded'))) THEN
            RAISE EXCEPTION 'invalid review transition';
        END IF;
    END IF;
    IF NEW.kind='problem' THEN
        SELECT * INTO payload FROM public.problem_review_revisions WHERE revision_id=NEW.revision_id;
        IF NOT FOUND OR payload.content_id IS DISTINCT FROM NEW.content_id
           OR payload.dataset_id IS DISTINCT FROM NEW.dataset_id
           OR payload.reference_solution_revision_id IS DISTINCT FROM NEW.reference_solution_revision_id THEN
            RAISE EXCEPTION 'review Problem payload binding mismatch';
        END IF;
    ELSE
        SELECT * INTO quiz FROM public.quiz_revisions WHERE revision_id=NEW.revision_id;
        IF NOT FOUND OR quiz.validator_revision IS DISTINCT FROM NEW.validator_revision THEN
            RAISE EXCEPTION 'review Quiz payload binding mismatch';
        END IF;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER review_cycle_guard BEFORE INSERT OR UPDATE OR DELETE ON public.content_reviews
    FOR EACH ROW EXECUTE FUNCTION public.guard_review_cycle();
CREATE TRIGGER review_cycle_no_truncate BEFORE TRUNCATE ON public.content_reviews
    FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();

-- Direct permitted reservation INSERT serializes on the same retained author
-- row as application UoWs; uniqueness enforces the finite three-slot capacity.
-- DELETE cannot silently release unresolved/live work; terminal transition and
-- reservation release must happen together before deferred integrity is checked.
-- +goose StatementBegin
CREATE FUNCTION public.guard_review_reservation() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE review_state text; owner uuid;
BEGIN
    IF TG_OP='UPDATE' THEN RAISE EXCEPTION 'reservation binding immutable'; END IF;
    IF TG_OP='INSERT' THEN
        PERFORM 1 FROM public.review_author_admission_locks WHERE author_id=NEW.author_id FOR UPDATE;
        IF NOT FOUND THEN RAISE EXCEPTION 'reservation author lock missing'; END IF;
        SELECT r.state,r.author_id INTO review_state,owner FROM public.content_reviews r
          JOIN public.review_contents c ON c.id=r.content_id AND c.current_review_id=r.id WHERE r.id=NEW.review_id;
        IF NOT FOUND OR owner IS DISTINCT FROM NEW.author_id OR review_state NOT IN ('precheck','pending','claimed') THEN
            RAISE EXCEPTION 'reservation live review mismatch';
        END IF;
        RETURN NEW;
    END IF;
    PERFORM 1 FROM public.review_author_admission_locks WHERE author_id=OLD.author_id FOR UPDATE;
    SELECT state INTO review_state FROM public.content_reviews WHERE id=OLD.review_id;
    IF review_state IN ('precheck','pending','claimed') THEN RAISE EXCEPTION 'live reservation retained'; END IF;
    RETURN OLD;
END $$;
-- +goose StatementEnd
CREATE TRIGGER review_reservation_guard BEFORE INSERT OR UPDATE OR DELETE ON public.review_reservations
    FOR EACH ROW EXECUTE FUNCTION public.guard_review_reservation();
CREATE TRIGGER review_reservation_no_truncate BEFORE TRUNCATE ON public.review_reservations
    FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();

-- The database audits complete cycle bindings at COMMIT, after circular evidence
-- inserts/pointer/slot updates. No runtime flag can bless missing coverage.
-- +goose StatementBegin
CREATE FUNCTION public.audit_review_cycle_integrity() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE anchor uuid; r public.content_reviews; checked public.review_prechecks; admission public.review_admissions;
BEGIN
    IF TG_TABLE_NAME='review_contents' THEN anchor := NEW.id;
    ELSIF TG_TABLE_NAME IN ('review_reservations','review_decisions') THEN
        SELECT content_id INTO anchor FROM public.content_reviews WHERE id=COALESCE(NEW.review_id,OLD.review_id);
    ELSE anchor := NEW.content_id;
    END IF;
    FOR r IN SELECT * FROM public.content_reviews WHERE content_id=anchor LOOP
        SELECT * INTO admission FROM public.review_admissions WHERE id=r.admission_id;
        IF NOT FOUND OR admission.review_id IS DISTINCT FROM r.id
           OR admission.content_id IS DISTINCT FROM r.content_id OR admission.revision_id IS DISTINCT FROM r.revision_id
           OR admission.author_id IS DISTINCT FROM r.author_id OR r.submitted_at < admission.observed_at
           OR r.submitted_at >= admission.valid_until THEN
            RAISE EXCEPTION 'review admission binding or observation window mismatch';
        END IF;
        IF r.state IN ('precheck','pending','claimed') THEN
            IF NOT EXISTS (SELECT 1 FROM public.review_contents c WHERE c.id=r.content_id AND c.current_review_id=r.id)
               OR NOT EXISTS (SELECT 1 FROM public.review_reservations held WHERE held.review_id=r.id AND held.author_id=r.author_id) THEN
                RAISE EXCEPTION 'live review current cycle or reservation missing';
            END IF;
        ELSIF EXISTS (SELECT 1 FROM public.review_reservations WHERE review_id=r.id) THEN
            RAISE EXCEPTION 'terminal review reservation retained';
        END IF;
        IF r.successful_precheck_id IS NOT NULL THEN
            SELECT * INTO checked FROM public.review_prechecks WHERE id=r.successful_precheck_id;
            IF NOT FOUND OR checked.outcome <> 'passed' OR checked.dataset_id IS DISTINCT FROM r.dataset_id
               OR checked.reference_solution_revision_id IS DISTINCT FROM r.reference_solution_revision_id
               OR checked.validator_revision IS DISTINCT FROM r.validator_revision
               OR checked.completed_at < r.submitted_at OR (r.pending_at IS NOT NULL AND checked.completed_at > r.pending_at) THEN
                RAISE EXCEPTION 'successful precheck frozen binding mismatch';
            END IF;
        END IF;
        IF r.state='precheck_failed' THEN
            SELECT * INTO checked FROM public.review_prechecks WHERE id=r.terminal_precheck_id;
            IF NOT FOUND OR checked.outcome <> 'failed' OR checked.dataset_id IS DISTINCT FROM r.dataset_id
               OR checked.reference_solution_revision_id IS DISTINCT FROM r.reference_solution_revision_id
               OR checked.validator_revision IS DISTINCT FROM r.validator_revision THEN
                RAISE EXCEPTION 'definite failed precheck evidence missing';
            END IF;
        END IF;
        IF r.state='decided' AND NOT EXISTS (SELECT 1 FROM public.review_decisions d WHERE d.review_id=r.id AND d.decided_by=r.claimed_by AND d.decided_at >= r.claimed_at) THEN
            RAISE EXCEPTION 'decision claim ownership or time mismatch';
        END IF;
        IF (r.state='decided') IS DISTINCT FROM EXISTS (SELECT 1 FROM public.review_decisions d WHERE d.review_id=r.id) THEN
            RAISE EXCEPTION 'final review decision mismatch';
        END IF;
    END LOOP;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER review_cycle_integrity AFTER INSERT OR UPDATE ON public.content_reviews
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.audit_review_cycle_integrity();
CREATE CONSTRAINT TRIGGER review_anchor_integrity AFTER UPDATE ON public.review_contents
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.audit_review_cycle_integrity();
CREATE CONSTRAINT TRIGGER review_slot_integrity AFTER INSERT OR DELETE ON public.review_reservations
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.audit_review_cycle_integrity();
CREATE CONSTRAINT TRIGGER review_decision_integrity AFTER INSERT ON public.review_decisions
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.audit_review_cycle_integrity();
-- +goose StatementBegin
DO $$ DECLARE target text; BEGIN
    FOREACH target IN ARRAY ARRAY['review_author_admission_locks','review_admissions','review_prechecks','review_decisions','review_commands'] LOOP
        EXECUTE format('CREATE TRIGGER review_evidence_immutable BEFORE UPDATE OR DELETE ON public.%I FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation()',target);
        EXECUTE format('CREATE TRIGGER review_evidence_no_truncate BEFORE TRUNCATE ON public.%I FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation()',target);
    END LOOP;
END $$;
-- +goose StatementEnd
-- No Down: retained evidence needs a reviewed recovery plan before promotion.
