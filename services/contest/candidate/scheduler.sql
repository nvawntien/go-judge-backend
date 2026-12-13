-- Additive UNPROMOTED source candidate for Task2.1. Apply only to an explicitly
-- authorized disposable fixture after schema.sql. Not a Goose migration.
-- The five outbox tables/constraints/indexes must separately use the exact
-- reviewed pkg/outbox/postgres/testdata/schema.sql in the same owning schema.
CREATE TABLE contest_reminder_publications (
    reminder_id uuid PRIMARY KEY REFERENCES contest_reminders(reminder_id),
    publication_id uuid NOT NULL UNIQUE,
    body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object')
);

CREATE TRIGGER immutable_reminder_publication
    BEFORE UPDATE OR DELETE ON contest_reminder_publications
    FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
