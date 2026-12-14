# Submission practice facts (task 2.2, NON-BREAKING)

Issue #135. Existing permanent event astracode.submission.judged.v1, source
astracode/submission-service, destination astracode.submission.events, decimal
Submission key, submission-verdict.v1 lane. Preserve Contest admission fields on
Contest events. Practice emits only on a current-attempt terminal Accepted
transition with no Contest operation and a verified DSA track captured at
submission creation. Both contest_id and admitted_at are absent. Missing track
does not qualify. Subsequent rejudges cannot revoke earlier credit.

The existing result transaction stores the exact event and an append-only
reference to its publication with SHA-256 of the original value. A singleton
counter update serializes position assignment until commit. It is the final
write and covers only qualifying facts. Rollback consumes no position.
Historical evidence starts at position 1 with the first qualifying commit
after activation. There is no claim about unrecorded results before activation.
Existing submissions with NULL practice_track stay outside coverage.

## Recovery (private application method, no new public route)

Use the returned graph.History.ReadQualifiedPracticeFacts(ctx, after, limit)
with a nonnegative exclusive int64 cursor (start 0) and limit 1–100. Each
row carries Position, Key, EventID, AttemptID, Value and Digest. Value is the
original Kafka envelope bytes. Digest is 32 raw bytes. Supply the constant
destination and original key/value to the existing Learning decoder. An empty
page means caught up at this read. Retry the same cursor on failure.

Subscribe before recovery. Deduplicate by source and event UUID, require
matching digest on overlap, and apply monotonic account/item credit. Advance
the recovery cursor only through contiguous durably applied or identical
already-processed rows. Live events alone never move this cursor. Preserve
original publication bytes and prevent update/delete/truncate of references.
Codex1 owns authenticated Learning-only registration. No cross-service SQL.

## Deployment sequence

1. Promote submission-practice.sql through official Submission Goose after the
   operations and shared Outbox tables. Preserve schema checks. Grant runtime
   read/insert on references and read/update(last_position) on the cursor.
   Restrict practice_track writes to creation and retain referenced facts.
2. Before any capture, stop old result consumers and quiesce verdict writers.
   Drain all old registry obligations through the old relay. For every existing
   submission-contest-judged.v1 stream use the v2 Store.AdvanceMapping with
   producer and kind submission, original decimal key and old version. If any
   obligation remains, finish recovery under v1 before switching. Empty installs
   may start directly with submission-judged.v2. Keep the wire event at v1.
3. Supply PracticeEvidence with authenticated Problem metadata and the existing
   cooldown to App.ConfigureContestParticipation after compatible Judge
   consumers, ACLs and schema are ready. Use the existing shared Runner with
   the returned registry/store. Bring up the practice-aware result consumer
   before admitting new marked submissions. Prevent overlap with old consumers
   or fallback to old verdict writers while tracked attempts remain outstanding.
   Missing Evidence retains existing practice and Contest-only composition.
4. Verify Accepted delivery and recovery overlap, a duplicate result, a later
   Wrong Answer rejudge and a nonqualifying Contest result. Confirm one durable
   Learning solve. No new environment key or shared configuration is introduced.
