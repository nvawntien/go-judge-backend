-- Candidate only. Not a Goose migration and not enrolled in any active catalog.
-- Requires the reviewed schema2. No runtime DDL or existing migration-byte change.
-- Proposal promotion must allocate the owning version/catalog and least-privilege
-- roles, including denying direct mutation of append-only decision/outcome evidence.
-- No mailbox, subject, body, raw error or credential is represented here.
CREATE TABLE notification_email_candidate_state (
 attempt_id uuid PRIMARY KEY REFERENCES delivery_attempts(id),
 -- Full typed evidence retains categories and RFC3339Nano values which schema2's
 -- scalar PostgreSQL timestamps cannot round-trip at native nanosecond precision.
 decision jsonb,
 outcome jsonb,
 CHECK (decision IS NULL OR jsonb_typeof(decision)='object'),
 CHECK (outcome IS NULL OR (decision IS NOT NULL AND jsonb_typeof(outcome)='object'))
);
-- This candidate is accessible only through the owning adapter in source tests.
-- Direct runtime grants/role verification and SQL acceptance are not yet supplied.
-- No deletion/retention policy is introduced: terminal evidence remains durable.
