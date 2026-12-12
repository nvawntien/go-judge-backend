CREATE ROLE notification_app LOGIN PASSWORD :'pw';
REVOKE ALL ON DATABASE notification_db FROM PUBLIC;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT CONNECT ON DATABASE notification_db TO notification_app;
GRANT USAGE ON SCHEMA public TO notification_app;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO notification_app;
DO $$ BEGIN
 IF to_regclass('public.notification_effect_target_guards') IS NOT NULL THEN
  REVOKE ALL ON public.notification_effect_target_guards FROM notification_app;
 END IF;
END $$;
GRANT INSERT ON event_receipts,effect_receipts,recipient_state,inbox_items,channel_deliveries,
 reminder_fact_aliases,delivery_attempts,attempt_evidence,digest_batches,digest_recipients,transport_dispositions TO notification_app;
GRANT UPDATE(version) ON recipient_state TO notification_app;
GRANT UPDATE(read_at) ON inbox_items TO notification_app;
GRANT UPDATE ON channel_deliveries,delivery_attempts,digest_batches,digest_recipients TO notification_app;
GRANT UPDATE(category) ON transport_dispositions TO notification_app;
ALTER ROLE notification_app SET statement_timeout='2s';
ALTER ROLE notification_app SET lock_timeout='500ms';
COMMENT ON DATABASE notification_db IS :'marker';
