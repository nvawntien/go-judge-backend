-- NON-BREAKING Problem-owned candidate only; NOT an active Goose migration.
-- Apply only to an authorized disposable problem_db fixture. Runtime never runs DDL.
-- Promote through a NEW Problem Goose version + expected schema with Codex1.
CREATE TABLE problem_contest_reservation_operation_keys (
    operation_id uuid PRIMARY KEY CHECK (operation_id <> '00000000-0000-0000-0000-000000000000')
);
CREATE TABLE problem_contest_reservations (
    contest_id uuid PRIMARY KEY CHECK (contest_id <> '00000000-0000-0000-0000-000000000000'),
    revision bigint NOT NULL DEFAULT 0 CHECK (revision >= 0),
    current_operation_id uuid,
    CHECK ((revision = 0 AND current_operation_id IS NULL) OR
           (revision > 0 AND current_operation_id IS NOT NULL))
);
CREATE TABLE problem_contest_reservation_operations (
    operation_id uuid PRIMARY KEY REFERENCES problem_contest_reservation_operation_keys(operation_id),
    contest_id uuid NOT NULL REFERENCES problem_contest_reservations(contest_id),
    revision bigint NOT NULL CHECK (revision > 0),
    -- JSON retains RFC3339 nanoseconds exactly for immutable binding/recovery.
    binding jsonb NOT NULL CHECK (jsonb_typeof(binding) = 'object'),
    evidence jsonb NOT NULL CHECK (jsonb_typeof(evidence) = 'object'),
    UNIQUE (contest_id, revision),
    UNIQUE (contest_id, revision, operation_id)
);
ALTER TABLE problem_contest_reservations ADD CONSTRAINT problem_contest_reservation_current_fk
    FOREIGN KEY (contest_id, revision, current_operation_id)
    REFERENCES problem_contest_reservation_operations(contest_id, revision, operation_id);
CREATE TABLE problem_contest_reservation_claims (
    problem_id bigint PRIMARY KEY REFERENCES problems(id) CHECK (problem_id > 0),
    contest_id uuid NOT NULL REFERENCES problem_contest_reservations(contest_id)
);
CREATE INDEX problem_contest_reservation_claims_owner ON problem_contest_reservation_claims(contest_id);
-- Operations are append-only in the adapter. Runtime role grants should allow
-- SELECT/INSERT only on the ledger; no release/reuse/cancellation policy is added.
