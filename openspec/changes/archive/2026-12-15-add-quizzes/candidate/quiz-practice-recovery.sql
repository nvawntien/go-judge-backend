-- Candidate only. Codex1 allocates an official Goose version after Quiz9.
-- Enable only after all legacy answer writers stop. Coverage starts here.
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
