-- +goose Up
-- Extend the existing Inbox shape. All event, target, first-read and channel
-- constraints remain in force. A follow has no content or identity reference.
ALTER TABLE public.inbox_items
 DROP CONSTRAINT inbox_items_kind_check,
 DROP CONSTRAINT inbox_items_check4,
 ADD CONSTRAINT inbox_items_kind_check CHECK(kind IN ('precheck_failed','moderation_approved','moderation_changes_requested','moderation_rejected','moderator_digest','contest_starting_soon','user_followed')),
 ADD CONSTRAINT inbox_items_check4 CHECK(
 (kind IN ('precheck_failed','moderation_approved','moderation_changes_requested','moderation_rejected') AND content_kind IS NOT NULL AND content_id IS NOT NULL AND review_id IS NOT NULL AND event_id IS NOT NULL AND contest_id IS NULL AND problem_count IS NULL AND quiz_count IS NULL)
 OR (kind='moderator_digest' AND batch_date IS NOT NULL AND problem_count IS NOT NULL AND quiz_count IS NOT NULL AND content_id IS NULL AND contest_id IS NULL)
 OR (kind='contest_starting_soon' AND delivery_id IS NOT NULL AND contest_id IS NOT NULL AND schedule_revision IS NOT NULL AND starts_at IS NOT NULL AND content_id IS NULL AND problem_count IS NULL AND quiz_count IS NULL)
 OR (kind='user_followed' AND event_id IS NOT NULL AND source='astracode/auth-service'
     AND num_nonnulls(content_kind,content_id,review_id,decision_id,reason_category,contest_id,
       schedule_revision,starts_at,problem_count,quiz_count)=0)
 );
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Follow notifications require forward recovery'; END $$;
-- +goose StatementEnd
