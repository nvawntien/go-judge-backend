-- Review draft only, outside the Goose chain. Run with Learning writers stopped.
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
CREATE FUNCTION public.learning_retire_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.retired OR NOT NEW.retired OR NEW.internal_node_uuid <> OLD.internal_node_uuid
       OR NEW.roadmap_id <> OLD.roadmap_id OR NEW.node_id <> OLD.node_id THEN
        RAISE EXCEPTION 'invalid learning identity change';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER learning_retire_only BEFORE UPDATE ON public.learning_node_identities
FOR EACH ROW EXECUTE FUNCTION public.learning_retire_only();
