-- +goose Up
ALTER TABLE public.review_contents ADD CONSTRAINT quiz_evaluation_content_binding
 UNIQUE (id, quiz_id, track);

CREATE TABLE public.quiz_evaluation_attempt_keys (
 attempt_id uuid PRIMARY KEY CHECK (attempt_id <> '00000000-0000-0000-0000-000000000000')
);

CREATE TABLE public.quiz_evaluation_attempts (
 attempt_id uuid PRIMARY KEY REFERENCES public.quiz_evaluation_attempt_keys(attempt_id),
 user_id uuid NOT NULL CHECK (user_id <> '00000000-0000-0000-0000-000000000000'),
 quiz_id uuid NOT NULL,
 content_id uuid NOT NULL,
 revision_id uuid NOT NULL,
 selected_option integer NOT NULL CHECK (selected_option BETWEEN 1 AND 4),
 correct boolean NOT NULL,
 track text NOT NULL CHECK (track='dsa'),
 event_id text NOT NULL UNIQUE CHECK (event_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' AND event_id <> '00000000-0000-0000-0000-000000000000'),
 publication_id text NOT NULL UNIQUE CHECK (publication_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' AND publication_id <> '00000000-0000-0000-0000-000000000000'),
 occurred_at text NOT NULL CHECK (length(occurred_at)>0),
 payload bytea NOT NULL CHECK (octet_length(payload) BETWEEN 1 AND 65536),
 FOREIGN KEY(content_id,quiz_id,track) REFERENCES public.review_contents(id,quiz_id,track),
 FOREIGN KEY(content_id,revision_id) REFERENCES public.content_revisions(content_id,id),
 FOREIGN KEY(revision_id) REFERENCES public.quiz_revisions(revision_id),
 FOREIGN KEY(event_id) REFERENCES public.outbox_facts(id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(publication_id,event_id) REFERENCES public.outbox_publications(id,fact_id) DEFERRABLE INITIALLY DEFERRED
);

-- Retain replay evidence and its binding. Runtime must be a nonowner with no
-- trigger/DDL/TRUNCATE bypass. Existing immutable revisions remain untouched.
CREATE TRIGGER quiz_evaluation_attempt_immutable BEFORE UPDATE OR DELETE ON public.quiz_evaluation_attempts
 FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER quiz_evaluation_attempt_no_truncate BEFORE TRUNCATE ON public.quiz_evaluation_attempts
 FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER quiz_evaluation_key_immutable BEFORE UPDATE OR DELETE ON public.quiz_evaluation_attempt_keys
 FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER quiz_evaluation_key_no_truncate BEFORE TRUNCATE ON public.quiz_evaluation_attempt_keys
 FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();

CREATE TABLE public.quiz_practice_cursor (
 singleton boolean PRIMARY KEY CHECK(singleton),
 last_position bigint NOT NULL CHECK(last_position>=0)
);
INSERT INTO public.quiz_practice_cursor VALUES(true,0);
CREATE TABLE public.quiz_practice_facts (
 position bigint PRIMARY KEY CHECK(position>0),
 attempt_id uuid NOT NULL UNIQUE REFERENCES public.quiz_evaluation_attempts(attempt_id),
 event_id text NOT NULL UNIQUE REFERENCES public.outbox_facts(id),
 publication_id text NOT NULL UNIQUE,
 digest bytea NOT NULL CHECK(octet_length(digest)=32),
 FOREIGN KEY(publication_id,event_id) REFERENCES public.outbox_publications(id,fact_id)
);
CREATE TRIGGER quiz_practice_fact_immutable BEFORE UPDATE OR DELETE ON public.quiz_practice_facts
 FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER quiz_practice_fact_no_truncate BEFORE TRUNCATE ON public.quiz_practice_facts
 FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();
-- Runtime SELECT/INSERT references, SELECT/UPDATE counter. No UPDATE/DELETE/
-- TRUNCATE evidence grants. Retain original attempts and Outbox bytes indefinitely.
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Retained practice history requires forward recovery'; END $$;
-- +goose StatementEnd
