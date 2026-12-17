-- NON-BREAKING candidate for official Submission Goose promotion after shared Outbox.
-- NULL is unclassified legacy or Contest work. Never backfill from current verdicts.
ALTER TABLE submissions ADD COLUMN practice_track text CHECK (practice_track = 'dsa');

-- The singleton is updated last in the verdict transaction. Its row lock orders
-- positions by commit. Rollback releases the position without leaving a hole.
CREATE TABLE submission_practice_cursor (
 singleton boolean PRIMARY KEY CHECK (singleton),
 last_position bigint NOT NULL CHECK (last_position >= 0)
);
INSERT INTO submission_practice_cursor VALUES (true,0);

-- Retain the original publication, including after delivery or a later rejudge.
-- Runtime grants: SELECT/INSERT only here, SELECT/UPDATE(last_position) on cursor.
CREATE TABLE submission_practice_facts (
 position bigint PRIMARY KEY CHECK(position > 0),
 event_id text NOT NULL UNIQUE REFERENCES outbox_facts(event_id),
 attempt_id text NOT NULL UNIQUE REFERENCES submission_attempts(attempt_id),
 publication_id text NOT NULL UNIQUE REFERENCES outbox_publications(id),
 digest bytea NOT NULL CHECK(octet_length(digest)=32)
);
