-- NON-BREAKING candidate only; NOT an active Goose migration.
-- Migration owner must promote and grant through normal schema versioning.
-- These complementary partial indexes support bounded FIFO seeks without
-- scanning the other lane or retry-exhausted rows. Include unknown old topics
-- in Normal. The existing status-only index does not provide this access path.
-- IMPORTANT: predicates MUST match the configured Contest topic. If its name
-- changes from the agreed default, install equivalent predicates before enabling
-- producer/selector. Index activation and EXPLAIN evidence belong to the parent.
CREATE INDEX idx_outbox_priority_contest_fifo ON outbox_messages (created_at,id)
 WHERE status='PENDING' AND retry_count<5 AND topic='judge.submission.jobs.contest';
CREATE INDEX idx_outbox_priority_normal_fifo ON outbox_messages (created_at,id)
 WHERE status='PENDING' AND retry_count<5 AND topic<>'judge.submission.jobs.contest';
-- Covers unactivated (empty Contest topic) FIFO selection as well.
CREATE INDEX idx_outbox_priority_pending_fifo ON outbox_messages (created_at,id)
 WHERE status='PENDING' AND retry_count<5;
