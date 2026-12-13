-- Disposable fixture only; not a managed grant or migration promotion.
-- Owning bootstrap applies schema2 plus the frozen candidate table first.
GRANT SELECT, INSERT, UPDATE ON notification_email_candidate_state TO notification_app;
REVOKE DELETE, TRUNCATE, REFERENCES, TRIGGER ON notification_email_candidate_state FROM notification_app;
-- Existing fixture role is nonowner, has no schema/database CREATE and cannot
-- mutate Goose history. Evidence immutability is enforced by the accepted
-- candidate adapter here; this does not claim hardened production evidence DML.
