-- Contest candidate schema for review and disposable PostgreSQL tests.
-- This file is outside Goose migration discovery.
CREATE TABLE contests (
    id uuid PRIMARY KEY,
    current_revision bigint CHECK (current_revision > 0),
    body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object')
);

CREATE TABLE contest_schedules (
    contest_id uuid NOT NULL REFERENCES contests (id),
    revision bigint NOT NULL CHECK (revision > 0),
    body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object'),
    PRIMARY KEY (contest_id, revision)
);

ALTER TABLE contests ADD FOREIGN KEY (id, current_revision)
    REFERENCES contest_schedules (contest_id, revision)
    DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE contest_registrations (
    contest_id uuid NOT NULL REFERENCES contests (id),
    user_id uuid NOT NULL,
    registration_id uuid NOT NULL UNIQUE,
    body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object'),
    PRIMARY KEY (contest_id, user_id)
);

CREATE TABLE contest_reminders (
    contest_id uuid NOT NULL,
    revision bigint NOT NULL,
    user_id uuid NOT NULL,
    reminder_id uuid NOT NULL UNIQUE,
    fact_id uuid NOT NULL UNIQUE,
    kind text NOT NULL DEFAULT 'starting_soon_30m' CHECK (kind = 'starting_soon_30m'),
    body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object'),
    PRIMARY KEY (contest_id, revision, user_id),
    FOREIGN KEY (contest_id, revision) REFERENCES contest_schedules (contest_id, revision),
    FOREIGN KEY (contest_id, user_id) REFERENCES contest_registrations (contest_id, user_id)
);

CREATE TABLE contest_reminder_slots (
    reminder_id uuid NOT NULL REFERENCES contest_reminders (reminder_id),
    channel text NOT NULL CHECK (channel IN ('email', 'in_app')),
    body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object'),
    PRIMARY KEY (reminder_id, channel)
);

-- A seal or denial can persist before a matching reminder or channel slot exists.
CREATE TABLE contest_reminder_attempts (
    attempt_id uuid PRIMARY KEY,
    contest_id uuid NOT NULL REFERENCES contests (id),
    reminder_id uuid NOT NULL,
    channel text NOT NULL CHECK (channel IN ('email', 'in_app')),
    binding jsonb NOT NULL CHECK (jsonb_typeof(binding) = 'object')
);

CREATE TABLE contest_reminder_decisions (
    attempt_id uuid NOT NULL REFERENCES contest_reminder_attempts (attempt_id),
    revision bigint NOT NULL CHECK (revision > 0),
    body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object'),
    PRIMARY KEY (attempt_id, revision)
);

CREATE TABLE contest_reminder_outcomes (
    attempt_id uuid PRIMARY KEY REFERENCES contest_reminder_attempts (attempt_id),
    revision bigint NOT NULL CHECK (revision = 1),
    body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object')
);

CREATE INDEX contest_reminder_attempts_channel
    ON contest_reminder_attempts (contest_id, reminder_id, channel);

CREATE UNIQUE INDEX one_grant_for_contest_attempt
    ON contest_reminder_decisions (attempt_id) WHERE body ->> 'Class' = 'granted';

-- The same Contest anchor serializes writers before looking for committed history.
-- In READ COMMITTED the statements after this lock see the winner's commit.
CREATE FUNCTION guard_contest_decision_append() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    binding_row contest_reminder_attempts%ROWTYPE;
    previous_revision bigint;
    previous_class text;
    new_class text := NEW.body ->> 'Class';
BEGIN
    IF current_setting('transaction_isolation') NOT IN ('read committed', 'read uncommitted') THEN
        RAISE EXCEPTION USING ERRCODE = '55000', MESSAGE = 'unsupported contest transaction isolation';
    END IF;

    SELECT * INTO binding_row FROM contest_reminder_attempts WHERE attempt_id = NEW.attempt_id;
    IF NOT FOUND OR new_class IS NULL OR new_class NOT IN (
        'granted', 'denied_ineligible', 'deferred_no_grant', 'closed_no_grant'
    ) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid contest decision evidence';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended(binding_row.contest_id::text, 0));

    SELECT revision, body ->> 'Class' INTO previous_revision, previous_class
    FROM contest_reminder_decisions
    WHERE attempt_id = NEW.attempt_id ORDER BY revision DESC LIMIT 1;
    IF NEW.revision::numeric - 1 <> COALESCE(previous_revision, 0)
        OR previous_class IN ('granted', 'denied_ineligible', 'closed_no_grant') THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid contest decision revision';
    END IF;

    IF new_class = 'granted' THEN
        IF NOT EXISTS (
            SELECT 1 FROM contest_reminders
            WHERE reminder_id = binding_row.reminder_id AND contest_id = binding_row.contest_id
        ) THEN
            RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid contest grant binding';
        END IF;

        IF EXISTS (
            SELECT 1 FROM contest_reminder_attempts a
            JOIN contest_reminder_decisions d USING (attempt_id)
            WHERE a.contest_id = binding_row.contest_id AND a.reminder_id = binding_row.reminder_id
              AND a.channel = binding_row.channel AND d.body ->> 'Class' = 'granted'
              AND NOT EXISTS (
                  SELECT 1 FROM contest_reminder_outcomes o WHERE o.attempt_id = a.attempt_id
              )
        ) THEN
            RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'contest grant already outstanding';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER serialize_decision_append
    BEFORE INSERT ON contest_reminder_decisions
    FOR EACH ROW EXECUTE FUNCTION guard_contest_decision_append();

CREATE FUNCTION guard_contest_outcome_append() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    owning_attempt contest_reminder_attempts%ROWTYPE;
    kind text := NEW.body #>> '{Report,Kind}';
BEGIN
    SELECT * INTO owning_attempt FROM contest_reminder_attempts WHERE attempt_id = NEW.attempt_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid contest outcome evidence';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended(owning_attempt.contest_id::text, 0));
    IF NOT EXISTS (
        SELECT 1 FROM contest_reminder_decisions
        WHERE attempt_id = NEW.attempt_id AND body ->> 'Class' = 'granted'
    ) OR kind IS NULL OR NOT (
        kind = 'not_started'
        OR (owning_attempt.channel = 'email' AND kind IN (
            'transient_not_accepted', 'permanent_not_accepted', 'relay_accepted', 'indeterminate'
        ))
        OR (owning_attempt.channel = 'in_app' AND kind IN ('effect_committed', 'effect_not_committed'))
    ) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid contest outcome evidence';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER serialize_outcome_append
    BEFORE INSERT ON contest_reminder_outcomes
    FOR EACH ROW EXECUTE FUNCTION guard_contest_outcome_append();

-- The application serializes appends by Contest and validates protocol transitions.
-- This storage guard prevents mutation of already committed evidence.
CREATE FUNCTION reject_contest_evidence_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION USING ERRCODE = '55000', MESSAGE = 'contest evidence is immutable';
END;
$$;

CREATE TRIGGER immutable_schedule
    BEFORE UPDATE OR DELETE ON contest_schedules
    FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
CREATE TRIGGER immutable_registration_identity
    BEFORE UPDATE OR DELETE ON contest_registrations
    FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
CREATE TRIGGER immutable_reminder_identity
    BEFORE UPDATE OR DELETE ON contest_reminders
    FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
CREATE TRIGGER immutable_attempt_binding
    BEFORE UPDATE OR DELETE ON contest_reminder_attempts
    FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
CREATE TRIGGER immutable_decision_evidence
    BEFORE UPDATE OR DELETE ON contest_reminder_decisions
    FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
CREATE TRIGGER immutable_outcome_evidence
    BEFORE UPDATE OR DELETE ON contest_reminder_outcomes
    FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
