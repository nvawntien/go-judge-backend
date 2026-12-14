-- +goose Up
-- Existing learning_solved_items and shared Outbox retain their owning contracts.
CREATE TABLE public.learning_node_identities (
    roadmap_id text NOT NULL REFERENCES public.learning_roadmaps(id),
    node_id text NOT NULL CHECK (node_id ~ '^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$'),
    internal_node_uuid uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    retired boolean NOT NULL DEFAULT false,
    UNIQUE (roadmap_id, node_id)
);

INSERT INTO public.learning_node_identities (roadmap_id, node_id)
SELECT id, node->>'ID' FROM public.learning_roadmaps
CROSS JOIN LATERAL jsonb_array_elements(nodes) AS node;

CREATE TABLE public.learning_node_completions (
    user_id uuid NOT NULL,
    internal_node_uuid uuid NOT NULL REFERENCES public.learning_node_identities,
    event_id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    completed_at timestamptz NOT NULL DEFAULT transaction_timestamp(),
    PRIMARY KEY (user_id, internal_node_uuid)
);

CREATE TABLE public.learning_practice_event_receipts (
    source text NOT NULL CHECK (source IN ('astracode/submission-service','astracode/problem-service')),
    event_id uuid NOT NULL,
    payload_sha256 bytea NOT NULL CHECK (octet_length(payload_sha256) = 32),
    user_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('problem','quiz')),
    item_id text NOT NULL CHECK (btrim(item_id) <> ''),
    attempt_id uuid NOT NULL,
    qualified boolean NOT NULL,
    PRIMARY KEY (source, event_id),
    CHECK ((kind = 'problem') = (source = 'astracode/submission-service'))
);

-- Preserve removed keys still witnessed by retained marks. Live identities win.
INSERT INTO public.learning_node_identities (roadmap_id, node_id, retired)
SELECT DISTINCT p.roadmap_id, mark, true
FROM public.learning_progress p JOIN public.learning_roadmaps r ON r.id=p.roadmap_id
CROSS JOIN LATERAL jsonb_object_keys(p.reading_done) AS mark
ON CONFLICT (roadmap_id,node_id) DO NOTHING;

-- Grant SELECT on all three tables. Grant INSERT on receipts, completions,
-- and only (roadmap_id,node_id) on identities. Grant UPDATE(retired) only on identities. No DELETE.
-- The trigger restricts retirement to false -> true.
-- +goose StatementBegin
CREATE FUNCTION public.learning_retire_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.retired OR NOT NEW.retired OR NEW.internal_node_uuid <> OLD.internal_node_uuid
       OR NEW.roadmap_id <> OLD.roadmap_id OR NEW.node_id <> OLD.node_id THEN
        RAISE EXCEPTION 'invalid learning identity change';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER learning_retire_only BEFORE UPDATE ON public.learning_node_identities
FOR EACH ROW EXECUTE FUNCTION public.learning_retire_only();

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
DO $$ BEGIN RAISE EXCEPTION 'Retained practice history requires forward recovery'; END $$;
-- +goose StatementEnd
