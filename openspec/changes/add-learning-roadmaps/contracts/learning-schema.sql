-- Candidate only: NOT an applied or numbered migration. Issue #135 records
-- proposed learning00001 for Codex1 coordination. The owner assigns/integrates
-- the numbered migration and expected schema version; runtime never runs DDL.
-- +goose Up
CREATE TABLE public.learning_roadmaps (
    id text PRIMARY KEY CHECK (btrim(id) <> ''),
    title text NOT NULL CHECK (btrim(title) <> ''),
    owner_id text NOT NULL CHECK (btrim(owner_id) <> ''),
    track text NOT NULL CHECK (track IN ('dsa', 'beyond-leetcode')),
    published boolean NOT NULL,
    nodes jsonb NOT NULL CHECK (jsonb_typeof(nodes) = 'array' AND jsonb_array_length(nodes) > 0)
);

-- Deliberately no roadmap FK: unfollow may address an absent roadmap and reading
-- marks survive removed node IDs. No cross-service user/item FK is permitted.
CREATE TABLE public.learning_progress (
    user_id text NOT NULL,
    roadmap_id text NOT NULL,
    followed boolean NOT NULL,
    reading_done jsonb NOT NULL CHECK (jsonb_typeof(reading_done) = 'object'),
    PRIMARY KEY (user_id, roadmap_id)
);
CREATE INDEX learning_progress_followed ON public.learning_progress (user_id, roadmap_id) WHERE followed;

-- Facts may precede roadmaps, and one fact is reused across every referencing node.
CREATE TABLE public.learning_solved_items (
    user_id text NOT NULL CHECK (btrim(user_id) <> ''),
    kind text NOT NULL CHECK (kind IN ('problem', 'quiz')),
    item_id text NOT NULL CHECK (btrim(item_id) <> ''),
    PRIMARY KEY (user_id, kind, item_id)
);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.learning_roadmaps)
       OR EXISTS (SELECT 1 FROM public.learning_progress)
       OR EXISTS (SELECT 1 FROM public.learning_solved_items) THEN
        RAISE EXCEPTION 'learning data exists; use a forward fix';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE public.learning_solved_items;
DROP TABLE public.learning_progress;
DROP TABLE public.learning_roadmaps;
