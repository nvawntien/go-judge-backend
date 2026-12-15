## Decisions
Opt in at Contest schema 3. Bind the policy to new contests at creation using the immutable rating release identifier. Old contests retain the prior explicit unsupported policy. Fail closed on missing coverage, invalid scope or unavailable storage. Disciplinary policy remains separate.

Use the Contest transaction lock and primary clock. Only a registered account can report itself during the active half-open window. Store the first three distinct UUIDs per account and contest. Retry a lost response with the same ID. Count transitions to hidden, never focus blur. A second device or a blocked browser request can defeat the deterrent. Switching applications or minimizing may produce false positives.

Read the same history under the Contest lock after finalization. Rating filters only frozen candidates while review includes registered participants even without a submission. Collect no destination, URL, device or browsing history.

## Contracts
NON-BREAKING optional Contest gateway routes. POST /api/v1/contests/{contest_id}/tab-switches accepts event_id and returns count and flagged for the caller. GET /api/v1/moderation/contests/{contest_id}/tab-switches returns flagged user IDs to moderators or administrators after finalization. Add tab_switch_rule to the contest detail and standings for covered rounds. Roll out readers before enabling covered creation. Permanent records require forward recovery.

The page queues up to three hidden transitions per account and contest in memory. Foreground credentials retire on blur. Send only on return with a current credential and reuse each event UUID on retry. Closing the page or returning after the deadline can leave transitions unreported. The server never accepts a backdated client timestamp.

Managed selection uses the v8 release described in add-follow. Contest 3 requires the existing schema 2 prefix and adds only SELECT and INSERT for the runtime on switch evidence. No prior participation is reclassified.
