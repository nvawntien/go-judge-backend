-- +goose Up
-- Correct v1 without rewriting its historical bytes. CHECK must produce TRUE, never UNKNOWN.
ALTER TABLE delivery_attempts ADD CONSTRAINT notification_grant_binding CHECK ((
 CASE WHEN decision IS NOT DISTINCT FROM 'granted' THEN
   authorization_id IS NOT NULL AND authorized_at IS NOT NULL AND not_after IS NOT NULL
   AND authorized_at < not_after AND not_after <= starts_at
   AND not_after <= authorized_at + interval '30 seconds'
 ELSE authorization_id IS NULL AND authorized_at IS NULL AND not_after IS NULL END
) IS TRUE);
ALTER TABLE delivery_attempts ADD CONSTRAINT notification_launch_binding CHECK ((
 CASE WHEN launch_intent_at IS NULL THEN true ELSE
   decision IS NOT DISTINCT FROM 'granted'
   AND authorization_id IS NOT NULL AND authorized_at IS NOT NULL AND not_after IS NOT NULL
   AND launch_intent_at >= authorized_at AND launch_intent_at < not_after
 END
) IS TRUE);
ALTER TABLE channel_deliveries ADD CONSTRAINT notification_delivery_start UNIQUE(id,recipient_id,channel,starts_at);
ALTER TABLE delivery_attempts ADD CONSTRAINT notification_attempt_start FOREIGN KEY(delivery_id,recipient_id,channel,starts_at)
 REFERENCES channel_deliveries(id,recipient_id,channel,starts_at);
ALTER TABLE delivery_attempts ADD CONSTRAINT notification_attempt_grant UNIQUE(id,channel,decision_revision,authorization_id);
ALTER TABLE attempt_evidence ALTER COLUMN authorization_id SET NOT NULL;
ALTER TABLE attempt_evidence ADD CONSTRAINT notification_outcome_grant FOREIGN KEY(attempt_id,channel,decision_revision,authorization_id)
 REFERENCES delivery_attempts(id,channel,decision_revision,authorization_id) MATCH FULL;
-- NOT_STARTED is cancellation of an existing GRANTED attempt, not a no-grant certificate (ADR-0014).
-- Deferred/denied/sealed decisions remain representable in delivery_attempts without outcome rows.
ALTER TABLE delivery_attempts ADD CONSTRAINT notification_attempt_execution UNIQUE(id,delivery_id,recipient_id,channel,authorization_id);
ALTER TABLE inbox_items ADD COLUMN attempt_id uuid, ADD COLUMN authorization_id uuid;
ALTER TABLE inbox_items ADD CONSTRAINT notification_inbox_execution CHECK ((
 CASE WHEN delivery_id IS NULL THEN attempt_id IS NULL AND authorization_id IS NULL
 ELSE attempt_id IS NOT NULL AND authorization_id IS NOT NULL AND delivery_channel='in_app' END
) IS TRUE);
ALTER TABLE inbox_items ADD CONSTRAINT notification_inbox_attempt FOREIGN KEY(attempt_id,delivery_id,recipient_id,delivery_channel,authorization_id)
 REFERENCES delivery_attempts(id,delivery_id,recipient_id,channel,authorization_id);
ALTER TABLE inbox_items ADD CONSTRAINT notification_inbox_winner UNIQUE(id,attempt_id,delivery_channel,authorization_id);
ALTER TABLE attempt_evidence ADD COLUMN inbox_id uuid;
ALTER TABLE attempt_evidence ADD CONSTRAINT notification_outcome_inbox CHECK ((
 CASE WHEN outcome='effect_committed' THEN inbox_id IS NOT NULL ELSE inbox_id IS NULL END
) IS TRUE);
ALTER TABLE attempt_evidence ADD CONSTRAINT notification_outcome_winner FOREIGN KEY(inbox_id,attempt_id,channel,authorization_id)
 REFERENCES inbox_items(id,attempt_id,delivery_channel,authorization_id) DEFERRABLE INITIALLY DEFERRED;
CREATE INDEX notification_effect_target_lookup ON effect_receipts(target_id);
-- Bind every inbox origin to its actual immutable target, not merely any receipt for that owner.
ALTER TABLE effect_receipts ADD CONSTRAINT notification_effect_target UNIQUE(source,event_id,recipient_id,effect_kind,target_id);
ALTER TABLE inbox_items ADD CONSTRAINT notification_inbox_fact_target FOREIGN KEY(source,event_id,fact_recipient,effect_kind,id)
 REFERENCES effect_receipts(source,event_id,recipient_id,effect_kind,target_id);
ALTER TABLE digest_recipients ADD CONSTRAINT notification_digest_target UNIQUE(batch_date,recipient_id,inbox_id);
ALTER TABLE inbox_items ADD CONSTRAINT notification_inbox_digest_target FOREIGN KEY(batch_date,digest_recipient,id)
 REFERENCES digest_recipients(batch_date,recipient_id,inbox_id);
ALTER TABLE channel_deliveries ADD CONSTRAINT notification_delivery_reference UNIQUE(id,recipient_id,channel,contest_id,schedule_revision,starts_at);
ALTER TABLE inbox_items ADD CONSTRAINT notification_inbox_delivery_reference FOREIGN KEY(delivery_id,recipient_id,delivery_channel,contest_id,schedule_revision,starts_at)
 REFERENCES channel_deliveries(id,recipient_id,channel,contest_id,schedule_revision,starts_at);
-- +goose StatementBegin
CREATE FUNCTION notification_assert_effect_binding(s text, e uuid, r uuid, k text) RETURNS void LANGUAGE plpgsql AS $$
DECLARE effect effect_receipts%ROWTYPE; inbox_match boolean; delivery_match boolean;
BEGIN
 SELECT * INTO effect FROM effect_receipts WHERE source=s AND event_id=e AND recipient_id=r AND effect_kind=k;
 IF NOT FOUND THEN RETURN; END IF;
 SELECT EXISTS(SELECT 1 FROM inbox_items i WHERE i.id=effect.target_id AND i.recipient_id=r
   AND k='in_app' AND i.source=s AND i.event_id=e AND i.fact_recipient=r AND i.effect_kind=k
   AND i.batch_date IS NULL AND i.delivery_id IS NULL) INTO inbox_match;
 SELECT EXISTS(SELECT 1 FROM channel_deliveries d JOIN reminder_fact_aliases a ON a.delivery_id=d.id
   AND a.recipient_id=d.recipient_id AND a.channel=d.channel
   WHERE d.id=effect.target_id AND d.recipient_id=r AND d.channel=k
   AND a.source=s AND a.event_id=e AND a.recipient_id=r AND a.channel=k) INTO delivery_match;
 IF inbox_match::int + delivery_match::int <> 1 THEN
   RAISE EXCEPTION 'effect requires exactly one matching fact/channel/recipient/origin target' USING ERRCODE='23514';
 END IF;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION notification_effect_target_present() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM notification_assert_effect_binding(NEW.source,NEW.event_id,NEW.recipient_id,NEW.effect_kind);
 RETURN NEW;
END $$;
-- +goose StatementEnd
DROP TRIGGER effect_target_present ON effect_receipts;
CREATE CONSTRAINT TRIGGER effect_target_present AFTER INSERT OR UPDATE ON effect_receipts
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION notification_effect_target_present();
-- Recheck final persisted relationships if a target/alias is removed or rebound in the same transaction.
-- Runtime roles retain their restricted grants; these triggers also defend owning SQL operations.
-- +goose StatementBegin
CREATE FUNCTION notification_recheck_effect_target() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE old_id uuid; new_id uuid; effect record;
BEGIN
 IF TG_TABLE_NAME='reminder_fact_aliases' THEN
   old_id:=OLD.delivery_id; IF TG_OP='UPDATE' THEN new_id:=NEW.delivery_id; END IF;
 ELSE
   old_id:=OLD.id; IF TG_OP='UPDATE' THEN new_id:=NEW.id; END IF;
 END IF;
 FOR effect IN SELECT source,event_id,recipient_id,effect_kind FROM effect_receipts WHERE target_id=old_id OR target_id=new_id LOOP
   PERFORM notification_assert_effect_binding(effect.source,effect.event_id,effect.recipient_id,effect.effect_kind);
 END LOOP;
 RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER notification_inbox_effect_recheck AFTER DELETE OR UPDATE ON inbox_items
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION notification_recheck_effect_target();
CREATE CONSTRAINT TRIGGER notification_delivery_effect_recheck AFTER DELETE OR UPDATE ON channel_deliveries
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION notification_recheck_effect_target();
CREATE CONSTRAINT TRIGGER notification_alias_effect_recheck AFTER DELETE OR UPDATE ON reminder_fact_aliases
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION notification_recheck_effect_target();

-- +goose Down
DROP INDEX notification_effect_target_lookup;
-- Managed rollback must not run this automatically: the old binary refuses the newer owning version.
DROP TRIGGER notification_inbox_effect_recheck ON inbox_items;
DROP TRIGGER notification_delivery_effect_recheck ON channel_deliveries;
DROP TRIGGER notification_alias_effect_recheck ON reminder_fact_aliases;
DROP FUNCTION notification_recheck_effect_target();
DROP TRIGGER effect_target_present ON effect_receipts;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION notification_effect_target_present() RETURNS trigger LANGUAGE plpgsql AS $$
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
DROP FUNCTION notification_assert_effect_binding(text,uuid,uuid,text);
ALTER TABLE inbox_items DROP CONSTRAINT notification_inbox_delivery_reference;
ALTER TABLE channel_deliveries DROP CONSTRAINT notification_delivery_reference;
ALTER TABLE inbox_items DROP CONSTRAINT notification_inbox_digest_target;
ALTER TABLE digest_recipients DROP CONSTRAINT notification_digest_target;
ALTER TABLE inbox_items DROP CONSTRAINT notification_inbox_fact_target;
ALTER TABLE effect_receipts DROP CONSTRAINT notification_effect_target;
ALTER TABLE attempt_evidence DROP CONSTRAINT notification_outcome_winner, DROP CONSTRAINT notification_outcome_inbox, DROP COLUMN inbox_id;
ALTER TABLE inbox_items DROP CONSTRAINT notification_inbox_winner, DROP CONSTRAINT notification_inbox_attempt, DROP CONSTRAINT notification_inbox_execution, DROP COLUMN attempt_id, DROP COLUMN authorization_id;
ALTER TABLE delivery_attempts DROP CONSTRAINT notification_attempt_execution;
ALTER TABLE attempt_evidence DROP CONSTRAINT notification_outcome_grant, ALTER COLUMN authorization_id DROP NOT NULL;
ALTER TABLE delivery_attempts DROP CONSTRAINT notification_attempt_grant, DROP CONSTRAINT notification_attempt_start;
ALTER TABLE channel_deliveries DROP CONSTRAINT notification_delivery_start;
ALTER TABLE delivery_attempts DROP CONSTRAINT notification_launch_binding, DROP CONSTRAINT notification_grant_binding;
