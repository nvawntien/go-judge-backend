-- +goose Up
CREATE TABLE discussion_posts (
 id uuid PRIMARY KEY,
 author_id uuid NOT NULL,
 prior_id uuid UNIQUE REFERENCES discussion_posts(id),
 title text NOT NULL CHECK(octet_length(title) BETWEEN 1 AND 160),
 teaser text NOT NULL CHECK(octet_length(teaser) BETWEEN 1 AND 320),
 body text NOT NULL CHECK(octet_length(body) BETWEEN 1 AND 65536),
 tags text[] NOT NULL CHECK(cardinality(tags) BETWEEN 1 AND 5),
 premium boolean NOT NULL,
 submitted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK(prior_id IS DISTINCT FROM id)
);
CREATE INDEX discussion_by_author ON discussion_posts(author_id,submitted_at DESC,id);
CREATE INDEX discussion_by_tag ON discussion_posts USING gin(tags);

CREATE TABLE discussion_reviews (
 post_id uuid PRIMARY KEY REFERENCES discussion_posts(id),
 reviewer_id uuid,
 decision_id uuid UNIQUE,
 decision text CHECK(decision IN ('approved','changes_requested','rejected')),
 category text,
 feedback text,
 decided_at timestamptz,
 hidden_at timestamptz,
 hidden_by uuid,
 CHECK((decision IS NULL)=(decided_at IS NULL) AND (decision IS NULL)=(decision_id IS NULL)),
 CHECK(decision IS NULL OR reviewer_id IS NOT NULL),
 CHECK((decision IS NULL AND category IS NULL AND feedback IS NULL)
    OR (decision='approved' AND category IS NULL AND feedback IS NULL)
    OR (decision='changes_requested' AND category IS NULL AND feedback IS NOT NULL)
    OR (decision='rejected' AND category IS NOT NULL AND feedback IS NOT NULL)),
 CHECK((hidden_at IS NULL)=(hidden_by IS NULL)),
 CHECK(hidden_at IS NULL OR decision IS NOT DISTINCT FROM 'approved')
);
CREATE INDEX discussion_visible ON discussion_reviews(decided_at DESC,post_id)
 WHERE decision='approved' AND hidden_at IS NULL;

CREATE TABLE discussion_likes (
 post_id uuid NOT NULL REFERENCES discussion_posts(id),
 actor_id uuid NOT NULL,
 PRIMARY KEY(post_id,actor_id)
);
CREATE TABLE discussion_comments (
 id uuid PRIMARY KEY,
 post_id uuid NOT NULL REFERENCES discussion_posts(id),
 author_id uuid NOT NULL,
 parent_id uuid,
 body text NOT NULL CHECK(octet_length(body) BETWEEN 1 AND 4096),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 removed_by uuid,
 removed_at timestamptz,
 UNIQUE(post_id,id),
 FOREIGN KEY(post_id,parent_id) REFERENCES discussion_comments(post_id,id),
 CHECK(parent_id IS DISTINCT FROM id),
 CHECK((removed_at IS NULL)=(removed_by IS NULL))
);
CREATE INDEX discussion_thread ON discussion_comments(post_id,created_at,id);
CREATE TABLE discussion_reports (
 comment_id uuid NOT NULL REFERENCES discussion_comments(id),
 reporter_id uuid NOT NULL,
 reported_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(comment_id,reporter_id)
);
CREATE TABLE discussion_receipts (
 actor_id uuid NOT NULL,
 command_id uuid NOT NULL,
 request_hash bytea NOT NULL CHECK(octet_length(request_hash)=32),
 target_id uuid NOT NULL,
 post_id uuid NOT NULL REFERENCES discussion_posts(id),
 PRIMARY KEY(actor_id,command_id)
);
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
DO $$ BEGIN RAISE EXCEPTION 'Discussion history requires forward recovery'; END $$;
-- +goose StatementEnd
