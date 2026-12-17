-- Exercised only by the official Delivery fixture selector. Managed owner.sql
-- remains owned by the Notification composition owner.
REVOKE ALL ON public.notification_email_candidate_state FROM notification_app;
GRANT SELECT ON public.notification_email_candidate_state TO notification_app;
GRANT INSERT (attempt_id), UPDATE (decision,outcome)
 ON public.notification_email_candidate_state TO notification_app;
GRANT UPDATE (outcome_revision,contest_committed_at,report_pending,report_next_at)
 ON public.attempt_evidence TO notification_app;
