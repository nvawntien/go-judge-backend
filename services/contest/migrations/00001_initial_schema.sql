-- +goose Up
-- +goose StatementBegin
-- Contest00001 allocated by Codex1, issue129 comment7624055717.
-- Reuses Contest candidate authority/schema and shared pkg/outbox table contract.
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

CREATE TABLE contest_reminder_publications (
    reminder_id uuid PRIMARY KEY REFERENCES contest_reminders(reminder_id),
    publication_id uuid NOT NULL UNIQUE,
    body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object')
);

CREATE TRIGGER immutable_reminder_publication
    BEFORE UPDATE OR DELETE ON contest_reminder_publications
    FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();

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


ALTER TABLE contest_admissions ADD UNIQUE(contest_id,submission_id);
CREATE TABLE contest_metadata (
 contest_id uuid PRIMARY KEY REFERENCES contests(id), body jsonb NOT NULL CHECK(jsonb_typeof(body)='object')
);
CREATE TABLE contest_submission_projections (
 contest_id uuid NOT NULL, submission_id bigint NOT NULL, body jsonb NOT NULL CHECK(jsonb_typeof(body)='object'),
 PRIMARY KEY(contest_id,submission_id), FOREIGN KEY(contest_id,submission_id) REFERENCES contest_admissions(contest_id,submission_id)
);
CREATE TABLE contest_judged_receipts (
 event_id uuid PRIMARY KEY, contest_id uuid NOT NULL REFERENCES contests(id), body jsonb NOT NULL CHECK(jsonb_typeof(body)='object')
);
CREATE TABLE contest_result_corrections (
 event_id uuid PRIMARY KEY, contest_id uuid NOT NULL REFERENCES contests(id), body jsonb NOT NULL CHECK(jsonb_typeof(body)='object')
);
CREATE TABLE contest_admission_reconciliations (
 contest_id uuid NOT NULL, operation_id uuid NOT NULL, snapshot_id uuid NOT NULL,
 body jsonb NOT NULL CHECK(jsonb_typeof(body)='object'), PRIMARY KEY(contest_id,operation_id),
 FOREIGN KEY(contest_id,operation_id) REFERENCES contest_admissions(contest_id,operation_id)
);
CREATE TABLE contest_result_states (
 contest_id uuid PRIMARY KEY REFERENCES contests(id), finalized boolean NOT NULL,
 body jsonb NOT NULL CHECK(jsonb_typeof(body)='object'), CHECK((body->>'Finalized')::boolean=finalized)
);
CREATE FUNCTION guard_final_contest_result() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='contest_result_states' THEN
  IF OLD.finalized THEN RAISE EXCEPTION USING ERRCODE='55000',MESSAGE='contest result is immutable'; END IF;
 ELSE
  IF EXISTS(SELECT 1 FROM contest_result_states WHERE contest_id=NEW.contest_id AND finalized) THEN
   RAISE EXCEPTION USING ERRCODE='55000',MESSAGE='contest result is immutable';
  END IF;
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER immutable_final_result BEFORE UPDATE OR DELETE ON contest_result_states
 FOR EACH ROW EXECUTE FUNCTION guard_final_contest_result();
CREATE TRIGGER frozen_submission_projection BEFORE INSERT OR UPDATE ON contest_submission_projections
 FOR EACH ROW EXECUTE FUNCTION guard_final_contest_result();
CREATE TRIGGER frozen_admission_set BEFORE INSERT ON contest_admissions
 FOR EACH ROW EXECUTE FUNCTION guard_final_contest_result();
CREATE TRIGGER frozen_registration_set BEFORE INSERT ON contest_registrations
 FOR EACH ROW EXECUTE FUNCTION guard_final_contest_result();
CREATE TRIGGER immutable_judged_receipt BEFORE UPDATE OR DELETE ON contest_judged_receipts
 FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
CREATE TRIGGER immutable_reconciliation BEFORE UPDATE OR DELETE ON contest_admission_reconciliations
 FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
CREATE TRIGGER immutable_result_correction BEFORE UPDATE OR DELETE ON contest_result_corrections
 FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();


CREATE TABLE contest_rejected_events (
 topic text NOT NULL, partition integer NOT NULL CHECK(partition>=0), broker_offset bigint NOT NULL CHECK(broker_offset>=0),
 digest text NOT NULL CHECK(length(digest)=64), category text NOT NULL,
 observed_at timestamptz NOT NULL DEFAULT clock_timestamp(), PRIMARY KEY(topic,partition,broker_offset)
);
CREATE TRIGGER immutable_rejected_event BEFORE UPDATE OR DELETE ON contest_rejected_events
 FOR EACH ROW EXECUTE FUNCTION reject_contest_evidence_mutation();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION USING ERRCODE='55000', MESSAGE='Contest evidence migration is forward-only'; END $$;
-- +goose StatementEnd
