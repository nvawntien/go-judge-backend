-- Unpromoted M2-01 lifecycle candidate; not in Goose migration discovery.
-- Full-runtime allocation/promotion is coordinated with Codex1. Install after
-- schema.sql only in a separately authorized disposable integration fixture.
CREATE TABLE contest_admissions (
    contest_id uuid NOT NULL,
    operation_id uuid NOT NULL UNIQUE,
    submission_id bigint NOT NULL UNIQUE CHECK (submission_id > 0),
    user_id uuid NOT NULL,
    problem_id bigint NOT NULL CHECK (problem_id > 0),
    schedule_revision bigint NOT NULL CHECK (schedule_revision > 0),
    body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object'),
    PRIMARY KEY (contest_id, operation_id),
    FOREIGN KEY (contest_id, schedule_revision) REFERENCES contest_schedules (contest_id, revision),
    FOREIGN KEY (contest_id, user_id) REFERENCES contest_registrations (contest_id, user_id)
);

CREATE TRIGGER immutable_contest_admission
    BEFORE UPDATE OR DELETE ON contest_admissions
    FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
