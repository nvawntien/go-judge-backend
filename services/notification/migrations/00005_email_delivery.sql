-- +goose Up
-- Preserve the existing adapter's exact decision and outcome representation.
CREATE TABLE public.notification_email_candidate_state (
 attempt_id uuid PRIMARY KEY REFERENCES public.delivery_attempts(id),
 decision jsonb,
 outcome jsonb,
 CHECK (decision IS NULL OR jsonb_typeof(decision) = 'object'),
 CHECK (outcome IS NULL OR (decision IS NOT NULL AND jsonb_typeof(outcome) = 'object'))
);

-- The owning intake stores the microsecond-truncated start and the remaining
-- nanoseconds together. NULL identifies a row without a captured native time.
ALTER TABLE public.channel_deliveries ADD COLUMN starts_at_submicro_ns smallint
 CHECK (starts_at_submicro_ns BETWEEN 0 AND 999);

-- +goose StatementBegin
CREATE FUNCTION public.notification_email_evidence_guard() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
 IF TG_OP = 'INSERT' THEN
  IF NEW.decision IS NULL AND NEW.outcome IS NULL AND EXISTS (
   SELECT 1 FROM public.delivery_attempts a WHERE a.id = NEW.attempt_id AND a.channel = 'email'
  ) THEN RETURN NEW; END IF;
 ELSIF TG_OP = 'UPDATE' THEN
  IF NEW.attempt_id = OLD.attempt_id THEN
   IF NEW.decision IS NOT DISTINCT FROM OLD.decision
    AND NEW.outcome IS NOT DISTINCT FROM OLD.outcome THEN RETURN NEW; END IF;
   IF OLD.outcome IS NULL AND NEW.outcome IS NOT NULL AND OLD.decision IS NOT NULL
    AND NEW.decision = OLD.decision AND EXISTS (
     SELECT 1 FROM public.attempt_evidence e
     WHERE e.attempt_id = NEW.attempt_id AND e.channel = 'email'
       AND e.id::text = NEW.outcome->>'ID' AND e.outcome = NEW.outcome->>'Outcome'
       AND e.authorization_id::text = NEW.outcome->>'GrantID'
    ) THEN RETURN NEW; END IF;
   IF OLD.outcome IS NULL AND NEW.outcome IS NULL AND NEW.decision IS NOT NULL
    AND EXISTS (
     SELECT 1 FROM public.delivery_attempts a
     WHERE a.id = NEW.attempt_id AND a.launch_intent_at IS NULL
       AND a.decision = NEW.decision->>'Decision'
       AND a.decision_revision::text = NEW.decision->>'Revision'
    )
    AND (OLD.decision IS NULL OR (
     OLD.decision->>'Decision' = 'deferred_no_grant'
     AND OLD.decision->'Binding' = NEW.decision->'Binding'
     AND (NEW.decision->>'Revision')::bigint > (OLD.decision->>'Revision')::bigint
    )) THEN RETURN NEW; END IF;
  END IF;
 END IF;
 RAISE EXCEPTION 'invalid Notification Email evidence transition' USING ERRCODE = '23514';
END $$;
-- +goose StatementEnd
CREATE TRIGGER notification_email_evidence_guard
 BEFORE INSERT OR UPDATE OR DELETE ON public.notification_email_candidate_state
 FOR EACH ROW EXECUTE FUNCTION public.notification_email_evidence_guard();

-- +goose StatementBegin
CREATE FUNCTION public.notification_email_start_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.starts_at_submicro_ns IS DISTINCT FROM OLD.starts_at_submicro_ns
  OR (OLD.starts_at_submicro_ns IS NOT NULL AND NEW.starts_at IS DISTINCT FROM OLD.starts_at) THEN
  RAISE EXCEPTION 'immutable Notification reminder start' USING ERRCODE = '23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER notification_email_start_guard BEFORE UPDATE ON public.channel_deliveries
 FOR EACH ROW EXECUTE FUNCTION public.notification_email_start_guard();

REVOKE ALL ON public.notification_email_candidate_state FROM PUBLIC;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS (SELECT 1 FROM public.notification_email_candidate_state)
  OR EXISTS (SELECT 1 FROM public.channel_deliveries WHERE starts_at_submicro_ns IS NOT NULL) THEN
  RAISE EXCEPTION 'Notification Email evidence requires forward recovery' USING ERRCODE = '23514';
 END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER notification_email_start_guard ON public.channel_deliveries;
DROP FUNCTION public.notification_email_start_guard();
ALTER TABLE public.channel_deliveries DROP COLUMN starts_at_submicro_ns;
DROP TABLE public.notification_email_candidate_state;
DROP FUNCTION public.notification_email_evidence_guard();
