-- NON-BREAKING owning Problem candidate only. NOT an active Goose version.
-- Requires released00001/2 and reviewed lifecycle00004/5/6/7 candidates.
-- No runtime DDL. Parent owns fixture installation and eventual promotion.

-- Independent current visibility; never clear/replace the retained approved
-- publication pointer to hide a Quiz. A NULL pointer remains unpublished.
ALTER TABLE public.quizzes ADD COLUMN is_hidden boolean NOT NULL DEFAULT false;

-- Composite identity proves public Quiz -> distinct internal anchor exactly.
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
