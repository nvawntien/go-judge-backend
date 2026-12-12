# progress.md — integrate-notifications-core

## Verified state
- Current-develop baseline d0bd9de1 passed Go 1.25.8 `make test-quick`, including strict OpenSpec 40/40.
- The reconciled PR177 tree passed Go 1.25.8 `make test` including Go unit/vet/race, 915 frontend tests, production build, Compose and 40 strict OpenSpec items.
- PR177 consumer received designated PASS at 11451d31 after NOTIF-R01. Original acceptance and test receipts remain in [PR177](https://github.com/nvawntien/astracode/pull/177#issuecomment-7650936760).
- All I01–I07 tasks remain open. Notification schema3 remains active. Coordination00004 and Delivery00005 remain reserved.

## Last session
- Reconciled existing PR177 with develop d0bd9de1. The process fixture and Notification health probe exactly match develop's accepted #206 corrections. The remaining Notification service files exactly match the reviewed PR177 head 11451d31.
- NOTIF-R01 covers canceled startup before launch, bounded startup during decoder construction, and canceled readiness with worker cleanup. The runtime uses the existing decoder, atomic Inbox effects and durable-only offsets.
- Retained evidence: SQL at 39937507 passed three atomicity/replay/conflict/privacy groups in 44.49s without skips. Kafka at cd8e5196 passed replay/rebalance/hold/production binding in 24.38s without skips. See the [evidence handoff](https://github.com/nvawntien/astracode/pull/177#issuecomment-7650743939).
- PR177's earlier process fixture workaround and the genuine hosted failure are preserved in history. This successor consumes the independently accepted canonical fix instead.

## Broken or unverified
- The existing approved consumer is default-off. The staging producer still needs the owning Problem primary composition, authoritative lookup, approved schema/grants, and live relay.
- The recovered HTTP correction and website publisher are separate increments. Inbox/Realtime staging currently answers 200 for the website and denies anonymous protected routes. Authenticated browser acceptance and a genuine moderation event through mark-as-read remain pending.

## Next action
- Obtain focused current-head review and required hosted CI for PR177. Use the existing [campaign ownership matrix](https://github.com/nvawntien/astracode/issues/94#issuecomment-7654378948) for the remaining adoption and staging handoffs.

## I01/I03 local integration
- Integrated merged #212 (0d979b14) into #177. Preserve the reviewed default-off consumer and its startup/lifetime/cleanup handling alongside the Gin business router and shared process telemetry. Witness the two slices separately through their PRs.
- Exact consumer source current PostgreSQL (23.65s) and Kafka (33.10s) receipts are linked in [PR177 fixture evidence](https://github.com/nvawntien/astracode/pull/177#issuecomment-7655031764). The separate startup timeout remains in the record.
- Combined Notification module race suite, vet and strict OpenSpec passed. The merged-source full Go 1.25.8 make test passed including Go unit/vet/race, 915 frontend tests, production build, Compose and strict OpenSpec 40/40.
