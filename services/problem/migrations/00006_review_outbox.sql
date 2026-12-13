-- Owning Problem migration from retained lifecycle source: 00006_review_outbox.sql.
-- +goose Up
CREATE TABLE public.outbox_registry_versions(version text PRIMARY KEY, fingerprint text NOT NULL);
CREATE TABLE public.outbox_streams (
 producer text NOT NULL, kind text NOT NULL, aggregate_key text NOT NULL,
 mapping_version text NOT NULL, mapping_fingerprint text NOT NULL, next_sequence bigint NOT NULL DEFAULT 0,
 PRIMARY KEY(producer,kind,aggregate_key)
);
CREATE TABLE public.outbox_facts (
 id text PRIMARY KEY, event_id text UNIQUE, producer text NOT NULL, kind text NOT NULL,
 aggregate_key text NOT NULL, source text NOT NULL, fact_time text NOT NULL,
 sequence bigint NOT NULL CHECK(sequence>0), mapping_version text NOT NULL, mapping_fingerprint text NOT NULL,
 UNIQUE(producer,kind,aggregate_key,sequence)
);
CREATE TABLE public.outbox_publications (
 id text PRIMARY KEY, fact_id text NOT NULL REFERENCES public.outbox_facts(id),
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
CREATE INDEX outbox_eligibility ON public.outbox_publications(state,next_attempt_at);
CREATE TABLE public.outbox_recovery_actions (
 action_id text PRIMARY KEY, publication_id text NOT NULL REFERENCES public.outbox_publications(id),
 expected_generation bigint NOT NULL, acted_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

ALTER TABLE public.outbox_publications ADD CONSTRAINT review_outbox_publication_binding UNIQUE(id,fact_id);

-- Primary recovery journal: a committed row implies its original publication
-- and fact also committed. Never synthesize replacement IDs on committed replay.
CREATE TABLE public.review_publication_facts (
 review_id uuid NOT NULL,
 full_type text NOT NULL CHECK(full_type IN (
  'astracode.problem.content-submitted.v1','astracode.problem.pre-check-completed.v1',
  'astracode.problem.review-pending.v1','astracode.problem.moderation-decided.v1')),
 occurrence_id uuid NOT NULL CHECK(occurrence_id <> '00000000-0000-0000-0000-000000000000'),
 content_id uuid NOT NULL,
 event_id text NOT NULL UNIQUE CHECK(event_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' AND event_id <> '00000000-0000-0000-0000-000000000000'),
 publication_id text NOT NULL UNIQUE CHECK(publication_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' AND publication_id <> '00000000-0000-0000-0000-000000000000'),
 origin text NOT NULL CHECK(origin IN ('request','scheduled','unknown')),
 originating_request_id text CHECK(originating_request_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
  AND originating_request_id <> '00000000-0000-0000-0000-000000000000'),
 payload bytea NOT NULL CHECK(octet_length(payload) BETWEEN 1 AND 65536),
 PRIMARY KEY(review_id,full_type,occurrence_id),
 FOREIGN KEY(content_id,review_id) REFERENCES public.content_reviews(content_id,id),
 FOREIGN KEY(event_id) REFERENCES public.outbox_facts(id) DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(publication_id,event_id) REFERENCES public.outbox_publications(id,fact_id) DEFERRABLE INITIALLY DEFERRED,
 CHECK(origin='request' OR originating_request_id IS NULL)
);
CREATE UNIQUE INDEX review_publication_single_transition
 ON public.review_publication_facts(review_id,full_type)
 WHERE full_type <> 'astracode.problem.pre-check-completed.v1';
-- Same protection as the immutable lifecycle payloads; privileged maintenance
-- is a separate approval, never an application escape hatch.
CREATE TRIGGER review_fact_immutable BEFORE UPDATE OR DELETE ON public.review_publication_facts
 FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER review_fact_no_truncate BEFORE TRUNCATE ON public.review_publication_facts
 FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();

-- Registry fingerprints are append-only. Runtime can take the shared row lock
-- needed by the existing store without acquiring a mutable fingerprint.
CREATE TRIGGER review_outbox_registry_immutable BEFORE UPDATE OR DELETE ON public.outbox_registry_versions
 FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation();
CREATE TRIGGER review_outbox_registry_no_truncate BEFORE TRUNCATE ON public.outbox_registry_versions
 FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation();
