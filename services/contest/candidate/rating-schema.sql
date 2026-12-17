-- NON-BREAKING candidate for Codex1 migration numbering/activation.
-- Not in migrations/: do not edit published Contest00001 or execute at runtime.
-- Install after Contest00001; all rows belong to contest_db.
CREATE TABLE contest_user_ratings (
 user_id uuid PRIMARY KEY,
 rating integer NOT NULL,
 revision bigint NOT NULL CHECK(revision >= 0),
 updated_at timestamptz NOT NULL
);
CREATE TABLE contest_rating_applications (
 contest_id uuid PRIMARY KEY REFERENCES contests(id),
 application_id uuid NOT NULL UNIQUE,
 rating_input_id uuid NOT NULL UNIQUE,
 standings_revision bigint NOT NULL CHECK(standings_revision > 0),
 body jsonb NOT NULL CHECK(jsonb_typeof(body)='object')
);
CREATE TABLE contest_rating_history (
 contest_id uuid NOT NULL REFERENCES contest_rating_applications(contest_id),
 user_id uuid NOT NULL REFERENCES contest_user_ratings(user_id),
 user_revision bigint NOT NULL CHECK(user_revision > 0),
 body jsonb NOT NULL CHECK(jsonb_typeof(body)='object'),
 PRIMARY KEY(contest_id,user_id),
 UNIQUE(user_id,user_revision)
);
CREATE TRIGGER immutable_rating_application BEFORE UPDATE OR DELETE ON contest_rating_applications
 FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
CREATE TRIGGER immutable_rating_history BEFORE UPDATE OR DELETE ON contest_rating_history
 FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
