-- +goose Up
-- Owning Notification schema only. External service identifiers deliberately have no FK.
CREATE TABLE event_receipts (
 source text NOT NULL, event_id uuid NOT NULL, event_type text NOT NULL,
 subject text NOT NULL, known_digest bytea NOT NULL CHECK(octet_length(known_digest)=32),
 occurred_at timestamptz NOT NULL, received_at timestamptz NOT NULL,
 PRIMARY KEY(source,event_id)
);
CREATE TABLE recipient_state (
 recipient_id uuid PRIMARY KEY, version bigint NOT NULL DEFAULT 0 CHECK(version>=0)
);
CREATE TABLE effect_receipts (
 source text NOT NULL, event_id uuid NOT NULL, recipient_id uuid NOT NULL,
 effect_kind text NOT NULL CHECK(effect_kind IN ('in_app','email')), target_id uuid NOT NULL,
 PRIMARY KEY(source,event_id,recipient_id,effect_kind),
 FOREIGN KEY(source,event_id) REFERENCES event_receipts(source,event_id)
);
CREATE TABLE digest_batches (
 batch_date date PRIMARY KEY, digest_kind text NOT NULL DEFAULT 'moderator_daily' CHECK(digest_kind='moderator_daily'),
 due_at timestamptz NOT NULL, cutoff_at timestamptz NOT NULL CHECK(cutoff_at=due_at+interval '15 minutes'),
 problem_snapshot uuid, directory_snapshot uuid, problem_count bigint CHECK(problem_count BETWEEN 0 AND 9007199254740991),
 quiz_count bigint CHECK(quiz_count BETWEEN 0 AND 9007199254740991),
 status text NOT NULL CHECK(status IN ('pending','snapshots_complete','zero','complete','expired','recovering')),
 scan_position text NOT NULL DEFAULT '',
 CHECK((problem_snapshot IS NULL AND problem_count IS NULL AND quiz_count IS NULL) OR
       (problem_snapshot IS NOT NULL AND problem_count IS NOT NULL AND quiz_count IS NOT NULL)),
 CHECK(status NOT IN ('snapshots_complete','complete') OR (problem_snapshot IS NOT NULL AND directory_snapshot IS NOT NULL)),
 CHECK(status<>'zero' OR (problem_count=0 AND quiz_count=0)),
 CHECK((due_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date=batch_date),
 CHECK((due_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::time=time '09:00')
);
CREATE TABLE digest_recipients (
 batch_date date NOT NULL REFERENCES digest_batches(batch_date), recipient_id uuid NOT NULL,
 inbox_id uuid NOT NULL UNIQUE, status text NOT NULL CHECK(status IN ('pending','committed','expired')),
 PRIMARY KEY(batch_date,recipient_id)
);
CREATE TABLE channel_deliveries (
 id uuid PRIMARY KEY, recipient_id uuid NOT NULL, channel text NOT NULL CHECK(channel IN ('email','in_app')),
 contest_id uuid NOT NULL, schedule_revision bigint NOT NULL CHECK(schedule_revision>0), reminder_id uuid NOT NULL,
 reminder_kind text NOT NULL CHECK(reminder_kind='starting_soon_30m'),
 starts_at timestamptz NOT NULL, remind_at timestamptz NOT NULL, expires_at timestamptz NOT NULL,
 state text NOT NULL CHECK(state IN ('pending','claimed','recovering','transient_not_accepted','permanent_not_accepted','relay_accepted','indeterminate','effect_committed','effect_not_committed','expired','ineligible')),
 next_eligible_at timestamptz NOT NULL, retry_budget integer NOT NULL CHECK(retry_budget>=0),
 fence bigint NOT NULL DEFAULT 0 CHECK(fence>=0), owner_id uuid, lease_until timestamptz,
 UNIQUE(contest_id,schedule_revision,recipient_id,reminder_kind,channel),
 UNIQUE(id,recipient_id,channel), CHECK(expires_at=starts_at AND remind_at=starts_at-interval '30 minutes'),
 CHECK((owner_id IS NULL)=(lease_until IS NULL)),
 CHECK(channel='email' OR state NOT IN ('transient_not_accepted','permanent_not_accepted','relay_accepted','indeterminate')),
 CHECK(channel='in_app' OR state NOT IN ('effect_committed','effect_not_committed'))
);
CREATE INDEX deliveries_eligible ON channel_deliveries(next_eligible_at,id) WHERE state IN ('pending','transient_not_accepted');
CREATE TABLE reminder_fact_aliases (
 source text NOT NULL, event_id uuid NOT NULL, channel text NOT NULL,
 delivery_id uuid NOT NULL, recipient_id uuid NOT NULL,
 PRIMARY KEY(source,event_id,channel),
 FOREIGN KEY(source,event_id) REFERENCES event_receipts(source,event_id),
 FOREIGN KEY(delivery_id,recipient_id,channel) REFERENCES channel_deliveries(id,recipient_id,channel)
);
CREATE TABLE delivery_attempts (
 id uuid PRIMARY KEY, delivery_id uuid NOT NULL, recipient_id uuid NOT NULL, channel text NOT NULL,
 ordinal integer NOT NULL CHECK(ordinal>0), worker_fence bigint NOT NULL CHECK(worker_fence>0), owner_id uuid NOT NULL,
 predecessor_id uuid REFERENCES delivery_attempts(id), decision text CHECK(decision IN ('deferred_no_grant','denied_ineligible','closed_no_grant','granted')),
 decision_revision bigint CHECK(decision_revision>0), authorization_id uuid UNIQUE, authorized_at timestamptz,
 starts_at timestamptz NOT NULL, not_after timestamptz, launch_intent_at timestamptz,
 UNIQUE(delivery_id,ordinal), UNIQUE(id,channel), UNIQUE(id,channel,authorization_id),
 FOREIGN KEY(delivery_id,recipient_id,channel) REFERENCES channel_deliveries(id,recipient_id,channel),
 CHECK((decision IS NULL)=(decision_revision IS NULL)),
 CHECK((decision='granted' AND authorization_id IS NOT NULL AND authorized_at IS NOT NULL AND not_after IS NOT NULL AND not_after<=starts_at AND not_after<=authorized_at+interval '30 seconds' AND authorized_at<not_after)
 OR (decision IS DISTINCT FROM 'granted' AND authorization_id IS NULL AND authorized_at IS NULL AND not_after IS NULL)),
 CHECK(launch_intent_at IS NULL OR (decision='granted' AND launch_intent_at>=authorized_at AND launch_intent_at<not_after))
);
CREATE TABLE attempt_evidence (
 id uuid PRIMARY KEY, attempt_id uuid NOT NULL, channel text NOT NULL,
 decision_revision bigint NOT NULL CHECK(decision_revision>0), authorization_id uuid,
 outcome text NOT NULL, recorded_at timestamptz NOT NULL, contest_committed_at timestamptz,
 outcome_revision bigint CHECK(outcome_revision>0), report_pending boolean NOT NULL DEFAULT true, report_next_at timestamptz,
 UNIQUE(attempt_id), FOREIGN KEY(attempt_id,channel) REFERENCES delivery_attempts(id,channel),
 FOREIGN KEY(attempt_id,channel,authorization_id) REFERENCES delivery_attempts(id,channel,authorization_id),
 CHECK((channel='email' AND outcome IN ('not_started','transient_not_accepted','permanent_not_accepted','relay_accepted','indeterminate')) OR
       (channel='in_app' AND outcome IN ('not_started','effect_committed','effect_not_committed'))),
 CHECK((contest_committed_at IS NULL)=(outcome_revision IS NULL))
);
CREATE INDEX evidence_report_due ON attempt_evidence(report_next_at,id) WHERE report_pending;
CREATE TABLE inbox_items (
 id uuid PRIMARY KEY, recipient_id uuid NOT NULL REFERENCES recipient_state(recipient_id),
 kind text NOT NULL CHECK(kind IN ('precheck_failed','moderation_approved','moderation_changes_requested','moderation_rejected','moderator_digest','contest_starting_soon')),
 effect_key text NOT NULL UNIQUE, occurred_at timestamptz NOT NULL, created_at timestamptz NOT NULL, read_at timestamptz,
 source text, event_id uuid, fact_recipient uuid, effect_kind text,
 batch_date date, digest_recipient uuid, delivery_id uuid UNIQUE, delivery_channel text,
 content_kind text CHECK(content_kind IN ('problem','quiz')), content_id text, review_id uuid, decision_id uuid,
 reason_category text CHECK(reason_category IN ('broken','quality','duplicate','policy','other')),
 contest_id uuid, schedule_revision bigint CHECK(schedule_revision>0), starts_at timestamptz,
 problem_count bigint CHECK(problem_count BETWEEN 0 AND 9007199254740991), quiz_count bigint CHECK(quiz_count BETWEEN 0 AND 9007199254740991),
 FOREIGN KEY(source,event_id,fact_recipient,effect_kind) REFERENCES effect_receipts(source,event_id,recipient_id,effect_kind) MATCH FULL,
 FOREIGN KEY(batch_date,digest_recipient) REFERENCES digest_recipients(batch_date,recipient_id) MATCH FULL,
 FOREIGN KEY(delivery_id,recipient_id,delivery_channel) REFERENCES channel_deliveries(id,recipient_id,channel),
 CHECK((delivery_id IS NULL AND delivery_channel IS NULL) OR (delivery_id IS NOT NULL AND delivery_channel IS NOT NULL AND delivery_channel='in_app')),
 CHECK(num_nonnulls(event_id,batch_date,delivery_id)=1),
 CHECK(event_id IS NULL OR (source IS NOT NULL AND fact_recipient=recipient_id AND effect_kind='in_app')),
 CHECK(batch_date IS NULL OR digest_recipient=recipient_id),
 CHECK((kind IN ('precheck_failed','moderation_approved','moderation_changes_requested','moderation_rejected') AND content_kind IS NOT NULL AND content_id IS NOT NULL AND review_id IS NOT NULL AND event_id IS NOT NULL AND contest_id IS NULL AND problem_count IS NULL AND quiz_count IS NULL)
 OR (kind='moderator_digest' AND batch_date IS NOT NULL AND problem_count IS NOT NULL AND quiz_count IS NOT NULL AND content_id IS NULL AND contest_id IS NULL)
 OR (kind='contest_starting_soon' AND delivery_id IS NOT NULL AND contest_id IS NOT NULL AND schedule_revision IS NOT NULL AND starts_at IS NOT NULL AND content_id IS NULL AND problem_count IS NULL AND quiz_count IS NULL)),
 CHECK(kind<>'moderation_rejected' OR reason_category IS NOT NULL),
 CHECK(kind NOT IN ('moderation_approved','moderation_changes_requested','moderation_rejected') OR decision_id IS NOT NULL)
);
CREATE INDEX inbox_ordered ON inbox_items(recipient_id,created_at DESC,id DESC);
CREATE INDEX inbox_unread ON inbox_items(recipient_id,kind) WHERE read_at IS NULL;
CREATE TABLE transport_dispositions (
 topic text NOT NULL, partition integer NOT NULL CHECK(partition>=0), offset_value bigint NOT NULL CHECK(offset_value>=0),
 value_digest bytea NOT NULL CHECK(octet_length(value_digest)=32),
 category text NOT NULL CHECK(category IN ('completed','unsupported','unselected','malformed','routing_mismatch')),
 safe_source text, safe_type text, seen_at timestamptz NOT NULL,
 PRIMARY KEY(topic,partition,offset_value)
);
-- +goose StatementBegin
CREATE FUNCTION notification_first_read_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.read_at IS NOT NULL AND NEW.read_at IS DISTINCT FROM OLD.read_at THEN
  RAISE EXCEPTION 'first read evidence is immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_first_read BEFORE UPDATE ON inbox_items FOR EACH ROW EXECUTE FUNCTION notification_first_read_immutable();
-- +goose StatementBegin
CREATE FUNCTION notification_effect_target_present() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM inbox_items WHERE id=NEW.target_id AND recipient_id=NEW.recipient_id)
 AND NOT EXISTS(SELECT 1 FROM channel_deliveries WHERE id=NEW.target_id AND recipient_id=NEW.recipient_id AND channel=NEW.effect_kind) THEN
  RAISE EXCEPTION 'effect receipt requires durable owning target' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER effect_target_present AFTER INSERT ON effect_receipts
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION notification_effect_target_present();
-- +goose Down
DROP FUNCTION notification_first_read_immutable() CASCADE;
DROP FUNCTION notification_effect_target_present() CASCADE;
DROP TABLE transport_dispositions, inbox_items, attempt_evidence, delivery_attempts, reminder_fact_aliases,
 channel_deliveries, digest_recipients, digest_batches, effect_receipts, recipient_state, event_receipts;
