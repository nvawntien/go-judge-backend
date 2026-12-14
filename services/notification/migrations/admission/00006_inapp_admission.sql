-- +goose Up
-- ADR-0014. Own the admission proof separately from mutable report status.
-- The deployment reconciler selects the writer independently of this schema.
CREATE TABLE public.notification_inapp_admissions (
 attempt_id uuid PRIMARY KEY,
 delivery_id uuid NOT NULL UNIQUE REFERENCES public.channel_deliveries(id),
 owner_id uuid NOT NULL,
 worker_fence bigint NOT NULL CHECK (worker_fence = 1),
 decision_revision bigint NOT NULL,
 authorization_id uuid NOT NULL UNIQUE,
 authorized_at timestamptz NOT NULL,
 not_after timestamptz NOT NULL,
 recipient_id uuid NOT NULL,
 contest_id uuid NOT NULL,
 schedule_revision bigint NOT NULL,
 reminder_id uuid NOT NULL,
 starts_at timestamptz NOT NULL,
 starts_at_submicro_ns smallint NOT NULL CHECK (starts_at_submicro_ns BETWEEN 0 AND 999),
 event_id uuid NOT NULL,
 known_digest bytea NOT NULL CHECK (octet_length(known_digest) = 32),
 occurred_at timestamptz NOT NULL,
 lease_until timestamptz NOT NULL,
 caller_cutoff timestamptz NOT NULL,
 clock_checked_at timestamptz NOT NULL,
 clock_valid_until timestamptz NOT NULL,
 skew_us bigint NOT NULL CHECK (skew_us > 0 AND skew_us < 30000000),
 admitted_at timestamptz NOT NULL,
 cutoff timestamptz NOT NULL,
 inbox_id uuid NOT NULL UNIQUE,
 evidence_id uuid NOT NULL UNIQUE REFERENCES public.attempt_evidence(id),
 channel text NOT NULL DEFAULT 'in_app' CHECK (channel = 'in_app'),
 FOREIGN KEY (attempt_id,channel,decision_revision,authorization_id)
  REFERENCES public.delivery_attempts(id,channel,decision_revision,authorization_id),
 FOREIGN KEY (inbox_id,attempt_id,channel,authorization_id)
  REFERENCES public.inbox_items(id,attempt_id,delivery_channel,authorization_id),
 CHECK (cutoff = least(not_after, starts_at, lease_until, caller_cutoff)),
 CHECK (admitted_at >= authorized_at AND admitted_at >= clock_checked_at
  AND admitted_at < clock_checked_at + interval '30 seconds'
  AND admitted_at + skew_us * interval '1 microsecond' < least(cutoff, clock_valid_until))
);
REVOKE ALL ON public.notification_inapp_admissions FROM PUBLIC;

-- The shared runtime still needs direct writes for non-Reminder items, claims,
-- rollback evidence, mark-read and reporting. Check the effective SQL role,
-- never a caller-set session flag. Only the owner routine changes winners.
-- +goose StatementBegin
CREATE FUNCTION public.notification_inapp_guard() RETURNS trigger
LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
 IF TG_TABLE_NAME = 'notification_inapp_admissions' AND TG_OP <> 'INSERT' THEN
  RAISE EXCEPTION 'immutable Notification admission' USING ERRCODE = '23514';
 END IF;
 IF TG_OP = 'UPDATE' THEN
  IF TG_TABLE_NAME = 'channel_deliveries' THEN
   IF OLD.state IN ('effect_committed','effect_not_committed') THEN
    RAISE EXCEPTION 'immutable Notification winner' USING ERRCODE = '23514';
   END IF;
   IF OLD.channel = 'in_app' AND OLD.fence > 0 AND
     (NEW.id,NEW.channel,NEW.recipient_id,NEW.contest_id,NEW.schedule_revision,NEW.reminder_id,
      NEW.owner_id,NEW.fence,NEW.lease_until)
     IS DISTINCT FROM
     (OLD.id,OLD.channel,OLD.recipient_id,OLD.contest_id,OLD.schedule_revision,OLD.reminder_id,
      OLD.owner_id,OLD.fence,OLD.lease_until) THEN
    RAISE EXCEPTION 'immutable Notification claim' USING ERRCODE = '23514';
   END IF;
   IF NEW.state <> 'effect_committed' THEN RETURN NEW; END IF;
  ELSIF TG_TABLE_NAME = 'delivery_attempts' THEN
   IF (OLD.channel = 'in_app' OR NEW.channel = 'in_app') AND
     (OLD.decision = 'granted' OR
      (NEW.id,NEW.delivery_id,NEW.recipient_id,NEW.channel,NEW.ordinal,NEW.worker_fence,
       NEW.owner_id,NEW.predecessor_id,NEW.starts_at,NEW.launch_intent_at)
      IS DISTINCT FROM
      (OLD.id,OLD.delivery_id,OLD.recipient_id,OLD.channel,OLD.ordinal,OLD.worker_fence,
       OLD.owner_id,OLD.predecessor_id,OLD.starts_at,OLD.launch_intent_at)) THEN
    RAISE EXCEPTION 'immutable Notification attempt' USING ERRCODE = '23514';
   END IF;
   RETURN NEW;
  ELSIF TG_TABLE_NAME = 'inbox_items' THEN
   -- read_at is independently guarded by immutable_first_read.
   IF (to_jsonb(NEW) - 'read_at') = (to_jsonb(OLD) - 'read_at') THEN RETURN NEW; END IF;
  ELSIF TG_TABLE_NAME = 'attempt_evidence' THEN
   IF (NEW.id,NEW.attempt_id,NEW.channel,NEW.decision_revision,NEW.authorization_id,
       NEW.outcome,NEW.recorded_at,NEW.inbox_id)
      IS NOT DISTINCT FROM
      (OLD.id,OLD.attempt_id,OLD.channel,OLD.decision_revision,OLD.authorization_id,
       OLD.outcome,OLD.recorded_at,OLD.inbox_id) THEN RETURN NEW; END IF;
  END IF;
 END IF;
 IF current_user IS DISTINCT FROM pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid = TG_RELID)) THEN
  RAISE EXCEPTION 'restricted Notification admission' USING ERRCODE = '42501';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.notification_inapp_guard() FROM PUBLIC;
CREATE TRIGGER notification_admission_immutable BEFORE INSERT OR UPDATE OR DELETE ON public.notification_inapp_admissions
 FOR EACH ROW EXECUTE FUNCTION public.notification_inapp_guard();
CREATE TRIGGER notification_inapp_claim BEFORE UPDATE ON public.delivery_attempts
 FOR EACH ROW EXECUTE FUNCTION public.notification_inapp_guard();
CREATE TRIGGER notification_inapp_delivery_insert BEFORE INSERT ON public.channel_deliveries
 FOR EACH ROW WHEN (NEW.state = 'effect_committed') EXECUTE FUNCTION public.notification_inapp_guard();
CREATE TRIGGER notification_inapp_delivery_update BEFORE UPDATE ON public.channel_deliveries
 FOR EACH ROW WHEN (OLD.channel = 'in_app' OR NEW.channel = 'in_app') EXECUTE FUNCTION public.notification_inapp_guard();
CREATE TRIGGER notification_inapp_item_insert BEFORE INSERT ON public.inbox_items
 FOR EACH ROW WHEN (NEW.delivery_id IS NOT NULL) EXECUTE FUNCTION public.notification_inapp_guard();
CREATE TRIGGER notification_inapp_item_update BEFORE UPDATE ON public.inbox_items
 FOR EACH ROW WHEN (OLD.delivery_id IS NOT NULL OR NEW.delivery_id IS NOT NULL) EXECUTE FUNCTION public.notification_inapp_guard();
CREATE TRIGGER notification_inapp_evidence_insert BEFORE INSERT ON public.attempt_evidence
 FOR EACH ROW WHEN (NEW.outcome = 'effect_committed') EXECUTE FUNCTION public.notification_inapp_guard();
CREATE TRIGGER notification_inapp_evidence_update BEFORE UPDATE ON public.attempt_evidence
 FOR EACH ROW WHEN (OLD.outcome = 'effect_committed' OR NEW.outcome = 'effect_committed')
 EXECUTE FUNCTION public.notification_inapp_guard();

-- Run as the sole operation of a dedicated READ COMMITTED transaction.
-- No authority to issue a grant, acquire a lease or start a successor.
-- +goose StatementBegin
CREATE FUNCTION public.notification_admit_inapp(
 p_delivery uuid, p_attempt uuid, p_owner uuid, p_fence bigint, p_revision bigint,
 p_grant uuid, p_authorized_at timestamptz, p_not_after timestamptz,
 p_recipient uuid, p_contest uuid, p_schedule_revision bigint, p_reminder uuid,
 p_starts_at timestamptz, p_starts_submicro smallint, p_event uuid, p_digest bytea,
 p_occurred_at timestamptz, p_caller_cutoff timestamptz,
 p_clock_checked_at timestamptz, p_clock_valid_until timestamptz, p_skew_us bigint
) RETURNS TABLE (inbox_id uuid, admitted_at timestamptz, cutoff timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp SET timezone = 'UTC' AS $$
DECLARE
 entered_at timestamptz := clock_timestamp();
 staged_at timestamptz;
 lease timestamptz;
 evidence uuid := gen_random_uuid();
BEGIN
 IF current_database() <> 'notification_db' OR pg_is_in_recovery()
  OR current_setting('transaction_read_only') <> 'off'
  OR current_setting('transaction_isolation') <> 'read committed'
  OR num_nulls(p_delivery,p_attempt,p_owner,p_fence,p_revision,p_grant,p_authorized_at,p_not_after,
               p_recipient,p_contest,p_schedule_revision,p_reminder,p_starts_at,p_starts_submicro,
               p_event,p_digest,p_occurred_at,p_caller_cutoff,p_clock_checked_at,p_clock_valid_until,p_skew_us) > 0
  OR p_fence <> 1 OR p_skew_us NOT BETWEEN 1 AND 29999999
  OR NOT (isfinite(p_authorized_at) AND isfinite(p_not_after) AND isfinite(p_starts_at)
          AND isfinite(p_occurred_at) AND isfinite(p_caller_cutoff)
          AND isfinite(p_clock_checked_at) AND isfinite(p_clock_valid_until))
  OR p_clock_checked_at > entered_at OR entered_at < statement_timestamp()
  OR p_clock_valid_until <= p_clock_checked_at
  OR p_clock_valid_until > p_clock_checked_at + interval '30 seconds'
  OR p_not_after <> least(p_authorized_at + interval '30 seconds',p_starts_at) THEN
  RAISE EXCEPTION 'invalid Notification admission' USING ERRCODE = '23514';
 END IF;

 PERFORM FROM public.recipient_state WHERE recipient_id = p_recipient FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'missing recipient' USING ERRCODE = '23514'; END IF;
 SELECT d.lease_until INTO lease FROM public.channel_deliveries d
 WHERE d.id = p_delivery AND d.channel = 'in_app' AND d.state = 'claimed'
  AND d.owner_id = p_owner AND d.fence = p_fence AND d.recipient_id = p_recipient
  AND d.contest_id = p_contest AND d.schedule_revision = p_schedule_revision
  AND d.reminder_id = p_reminder AND d.reminder_kind = 'starting_soon_30m'
  AND d.starts_at = p_starts_at AND d.starts_at_submicro_ns = p_starts_submicro
  AND d.lease_until IS NOT NULL AND isfinite(d.lease_until) AND d.lease_until <= p_starts_at
 FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'stale Notification claim' USING ERRCODE = '23514'; END IF;
 PERFORM FROM public.delivery_attempts a
 WHERE a.delivery_id = p_delivery AND a.id = p_attempt AND a.owner_id = p_owner
  AND a.worker_fence = p_fence AND a.recipient_id = p_recipient AND a.channel = 'in_app'
  AND a.ordinal = 1 AND a.predecessor_id IS NULL AND a.launch_intent_at IS NULL
  AND a.starts_at = p_starts_at AND a.decision = 'granted' AND a.decision_revision = p_revision
  AND a.authorization_id = p_grant AND a.authorized_at = p_authorized_at AND a.not_after = p_not_after
 FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'stale Notification grant' USING ERRCODE = '23514'; END IF;

 -- Fresh statement after both lock waits. An alias must resolve to this exact
 -- target, recipient and occurrence, even if other facts describe the delivery.
 PERFORM FROM public.reminder_fact_aliases a
 JOIN public.event_receipts r USING(source,event_id)
 JOIN public.effect_receipts x ON x.source = a.source AND x.event_id = a.event_id
  AND x.target_id = a.delivery_id AND x.recipient_id = a.recipient_id AND x.effect_kind = a.channel
 WHERE a.delivery_id = p_delivery AND a.recipient_id = p_recipient AND a.channel = 'in_app'
  AND a.source = 'astracode/contest-service' AND a.event_id = p_event AND r.known_digest = p_digest
  AND r.event_type = 'astracode.contest.starting-soon.v1' AND r.subject = p_contest::text
  AND r.occurred_at = p_occurred_at
 FOR SHARE OF a,r,x;
 IF NOT FOUND OR EXISTS (SELECT FROM public.inbox_items WHERE delivery_id = p_delivery)
  OR EXISTS (SELECT FROM public.attempt_evidence WHERE attempt_id = p_attempt) THEN
  RAISE EXCEPTION 'unavailable Notification effect' USING ERRCODE = '23514';
 END IF;

 inbox_id := gen_random_uuid();
 cutoff := least(p_not_after,p_starts_at,lease,p_caller_cutoff);
 staged_at := clock_timestamp();
 IF staged_at < entered_at OR staged_at < p_authorized_at OR staged_at >= cutoff THEN
  RAISE EXCEPTION 'invalid Notification staging clock' USING ERRCODE = '23514';
 END IF;
 INSERT INTO public.inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,
  delivery_id,delivery_channel,contest_id,schedule_revision,starts_at,attempt_id,authorization_id)
 VALUES (inbox_id,p_recipient,'contest_starting_soon','contest_starting_soon/'||p_delivery::text,
  p_occurred_at,staged_at,p_delivery,'in_app',p_contest,p_schedule_revision,p_starts_at,p_attempt,p_grant);
 UPDATE public.recipient_state SET version = version + 1 WHERE recipient_id = p_recipient;
 UPDATE public.channel_deliveries SET state = 'effect_committed' WHERE id = p_delivery;
 INSERT INTO public.attempt_evidence(id,attempt_id,channel,decision_revision,authorization_id,
  outcome,recorded_at,inbox_id)
 VALUES (evidence,p_attempt,'in_app',p_revision,p_grant,'effect_committed',staged_at,inbox_id);

 -- Resolve v3 invoker checks as owner, before the clock decision, so that
 -- the dedicated caller needs no direct table access at outer COMMIT.
 SET CONSTRAINTS public.notification_inbox_effect_recheck,
  public.notification_delivery_effect_recheck, public.notification_outcome_winner IMMEDIATE;

 LOCK TABLE public.notification_inapp_admissions IN ROW EXCLUSIVE MODE;
 admitted_at := clock_timestamp();
 IF admitted_at < staged_at OR admitted_at >= p_clock_checked_at + interval '30 seconds'
  OR admitted_at + p_skew_us * interval '1 microsecond' >= least(cutoff,p_clock_valid_until) THEN
  RAISE EXCEPTION 'expired Notification admission' USING ERRCODE = '23514';
 END IF;
 INSERT INTO public.notification_inapp_admissions(
  attempt_id,delivery_id,owner_id,worker_fence,decision_revision,authorization_id,
  authorized_at,not_after,recipient_id,contest_id,schedule_revision,reminder_id,
  starts_at,starts_at_submicro_ns,event_id,known_digest,occurred_at,lease_until,
  caller_cutoff,clock_checked_at,clock_valid_until,skew_us,admitted_at,cutoff,inbox_id,evidence_id)
 VALUES (p_attempt,p_delivery,p_owner,p_fence,p_revision,p_grant,p_authorized_at,p_not_after,
  p_recipient,p_contest,p_schedule_revision,p_reminder,p_starts_at,p_starts_submicro,p_event,
  p_digest,p_occurred_at,lease,p_caller_cutoff,p_clock_checked_at,p_clock_valid_until,p_skew_us,
  admitted_at,cutoff,inbox_id,evidence);
 RETURN NEXT;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.notification_admit_inapp(
 uuid,uuid,uuid,bigint,bigint,uuid,timestamptz,timestamptz,uuid,uuid,bigint,uuid,
 timestamptz,smallint,uuid,bytea,timestamptz,timestamptz,timestamptz,timestamptz,bigint) FROM PUBLIC;

-- Only the immutable admission row's inserting transaction identifies the
-- local commit. Tracking may be disabled or the history may have aged out.
-- A delayed Contest acknowledgement never substitutes for this observation.
CREATE VIEW public.notification_inapp_monitor WITH (security_invoker = true) AS
 WITH observations AS MATERIALIZED (
  SELECT a.cutoff,a.starts_at,e.contest_committed_at,
   CASE WHEN current_setting('track_commit_timestamp') = 'on'
             AND a.xmin NOT IN ('0'::xid,'1'::xid,'2'::xid)
        THEN pg_xact_commit_timestamp(a.xmin) END AS local_commit_at
  FROM public.notification_inapp_admissions a
  JOIN public.attempt_evidence e ON e.id = a.evidence_id
 )
 SELECT count(*) AS admissions,
  count(*) FILTER (WHERE local_commit_at >= cutoff) AS late_local_commits,
  count(*) FILTER (WHERE local_commit_at >= starts_at) AS local_commits_after_start,
  count(*) FILTER (WHERE local_commit_at IS NULL) AS unknown_local_commits,
  count(*) FILTER (WHERE contest_committed_at >= cutoff) AS late_contest_acks,
  count(*) FILTER (WHERE contest_committed_at IS NULL) AS pending_contest_acks
 FROM observations;
REVOKE ALL ON public.notification_inapp_monitor FROM PUBLIC;

-- +goose Down
-- No downgrade may reopen direct write privileges or discard winner evidence.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Notification admission requires reviewed forward recovery'; END $$;
-- +goose StatementEnd
