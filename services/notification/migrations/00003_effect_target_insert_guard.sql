-- UNPROMOTED candidate. No Goose version is allocated; active schema2 is unchanged.
-- Apply only through a separately approved owning migration/fixture, never runtime DDL.
-- Existing receipt ambiguity is rejected, not repaired or silently grandfathered.
-- +goose Up
LOCK TABLE public.effect_receipts, public.inbox_items, public.channel_deliveries,
 public.reminder_fact_aliases IN SHARE ROW EXCLUSIVE MODE;

-- This is a serialization key, NOT a cross-table target uniqueness constraint.
-- Retain keys after target deletion so old snapshots cannot bypass the write fence.
CREATE TABLE public.notification_effect_target_guards (
 target_id uuid PRIMARY KEY,
 changed boolean NOT NULL DEFAULT false
);
REVOKE ALL ON TABLE public.notification_effect_target_guards FROM PUBLIC;
-- Promotion/fixture grants must also exclude this table from runtime role grants.
ALTER FUNCTION public.notification_assert_effect_binding(text,uuid,uuid,text)
 SET search_path = pg_catalog, public, pg_temp;
ALTER FUNCTION public.notification_effect_target_present()
 SET search_path = pg_catalog, public, pg_temp;

-- +goose StatementBegin
CREATE FUNCTION public.notification_serialize_effect_targets() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE old_target uuid; new_target uuid; target uuid;
BEGIN
 IF TG_TABLE_NAME='effect_receipts' THEN
   IF TG_OP<>'INSERT' THEN old_target:=OLD.target_id; END IF;
   IF TG_OP<>'DELETE' THEN new_target:=NEW.target_id; END IF;
 ELSIF TG_TABLE_NAME='reminder_fact_aliases' THEN
   IF TG_OP<>'INSERT' THEN old_target:=OLD.delivery_id; END IF;
   IF TG_OP<>'DELETE' THEN new_target:=NEW.delivery_id; END IF;
 ELSE
   IF TG_OP<>'INSERT' THEN old_target:=OLD.id; END IF;
   IF TG_OP<>'DELETE' THEN new_target:=NEW.id; END IF;
 END IF;
 FOR target IN SELECT DISTINCT x FROM unnest(ARRAY[old_target,new_target]) AS ids(x)
   WHERE x IS NOT NULL ORDER BY x LOOP
   -- A real MVCC write is essential: stale RR/Serializable snapshots must abort,
   -- not acquire an advisory lock and then validate invisible concurrent rows.
   INSERT INTO public.notification_effect_target_guards AS g(target_id) VALUES(target)
     ON CONFLICT(target_id) DO UPDATE SET changed=NOT g.changed;
 END LOOP;
 IF TG_OP='DELETE' THEN RETURN OLD; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.notification_serialize_effect_targets() FROM PUBLIC;

CREATE TRIGGER notification_receipt_target_serialize BEFORE INSERT OR UPDATE OR DELETE ON public.effect_receipts
 FOR EACH ROW EXECUTE FUNCTION public.notification_serialize_effect_targets();
CREATE TRIGGER notification_inbox_target_serialize BEFORE INSERT OR UPDATE OR DELETE ON public.inbox_items
 FOR EACH ROW EXECUTE FUNCTION public.notification_serialize_effect_targets();
CREATE TRIGGER notification_delivery_target_serialize BEFORE INSERT OR UPDATE OR DELETE ON public.channel_deliveries
 FOR EACH ROW EXECUTE FUNCTION public.notification_serialize_effect_targets();
CREATE TRIGGER notification_alias_target_serialize BEFORE INSERT OR UPDATE OR DELETE ON public.reminder_fact_aliases
 FOR EACH ROW EXECUTE FUNCTION public.notification_serialize_effect_targets();

-- Preserve final-state/deferred semantics, including receipt-before-target writes.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.notification_recheck_effect_target() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE old_id uuid; new_id uuid; effect record;
BEGIN
 IF TG_TABLE_NAME='reminder_fact_aliases' THEN
   IF TG_OP<>'INSERT' THEN old_id:=OLD.delivery_id; END IF;
   IF TG_OP<>'DELETE' THEN new_id:=NEW.delivery_id; END IF;
 ELSE
   IF TG_OP<>'INSERT' THEN old_id:=OLD.id; END IF;
   IF TG_OP<>'DELETE' THEN new_id:=NEW.id; END IF;
 END IF;
 FOR effect IN SELECT source,event_id,recipient_id,effect_kind FROM public.effect_receipts
   WHERE target_id=old_id OR target_id=new_id LOOP
   PERFORM public.notification_assert_effect_binding(effect.source,effect.event_id,effect.recipient_id,effect.effect_kind);
 END LOOP;
 RETURN NULL;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.notification_recheck_effect_target() FROM PUBLIC;
DROP TRIGGER notification_inbox_effect_recheck ON public.inbox_items;
DROP TRIGGER notification_delivery_effect_recheck ON public.channel_deliveries;
DROP TRIGGER notification_alias_effect_recheck ON public.reminder_fact_aliases;
CREATE CONSTRAINT TRIGGER notification_inbox_effect_recheck AFTER INSERT OR UPDATE OR DELETE ON public.inbox_items
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.notification_recheck_effect_target();
CREATE CONSTRAINT TRIGGER notification_delivery_effect_recheck AFTER INSERT OR UPDATE OR DELETE ON public.channel_deliveries
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.notification_recheck_effect_target();
CREATE CONSTRAINT TRIGGER notification_alias_effect_recheck AFTER INSERT OR UPDATE OR DELETE ON public.reminder_fact_aliases
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.notification_recheck_effect_target();

-- +goose StatementBegin
DO $$ DECLARE effect record; BEGIN
 FOR effect IN SELECT source,event_id,recipient_id,effect_kind FROM public.effect_receipts LOOP
   PERFORM public.notification_assert_effect_binding(effect.source,effect.event_id,effect.recipient_id,effect.effect_kind);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- A final allocated forward migration must preserve the fence after new writes.
-- No automatic downgrade/guard-key deletion is supplied by this candidate.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'effect target guard requires reviewed forward recovery'; END $$;
-- +goose StatementEnd
