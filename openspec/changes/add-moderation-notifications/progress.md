# progress.md — add-moderation-notifications

## Verified state
- PR100 feature/add-moderation-notifications, first parent 63143596ef40d3f7b275f32f7a51b22f8bcbfe89 contains original receipts, source references and the NC-03/NC-04 evidence matrix. Reconciled against develop 182d4a4a47d09362b68ce717d34e76686c90843e.
- B01 and B02 retain their accepted mapping and SQL coverage. B03–B06 are verified locally. B07 covers local source readiness only. Independent review and CI apply to this PR.

## Last session
- PR104, PR126 and PR177 adopted the PostgreSQL coordination, Digest bridge and moderation consumer. Kept current gRPC directory and counts adapters, serial wake loop, broker binding, privacy coverage, runtime group test and central fixture selectors. No second adapter or scheduler.
- Recovered only this child's independent Gate 1, Apply and B01 receipts into the current ledger. The source and contracts remain identical to develop.
- Go 1.25.8 make test-notification-unit SLICE=moderation and uncached race tests passed for Digest use cases, gRPC adapters, Kafka intake, PostgreSQL adapters and container. The lifecycle audit passed for eight children and 52 tasks. Ordinary race tests exclude real enrolled resources.

- Local fixture correction only. At 8847a592 the guard owner check failed because managed setup ran before the test transferred ownership. At 36f24117 the separate ordinary login still had position-lock EXECUTE. Both failures were cleaned independently. Moved both existing setup steps before allow_runtime and after the ordinary tests. No production grants, owner checks or migrations changed.
- B02 follows the [approved conflict policy](https://github.com/nvawntien/astracode/pull/104#issuecomment-7512524123). Focused TestPartitionFrontier and TestModerationClaim race tests passed, including stale generation, numeric gaps and replay. All 46 fixture safety tests passed. Go 1.25.8 / Node 22.24.0 make test passed, including strict 40/40.
- At b3ce9615, registered coordination SQL passed six groups in 15.119242s including TestDigestNumberedPrefixFanoutSQL, TestCoordinationRuntimePrivilegesSQL, TestModerationSQLAtomicity, TestModerationSQLReplayAndConflict, TestModerationSQLPrivacy and TestManagedRuntimeRoleSQL. Receipt SHA256 bc0ccb3cb0fc3a9c745d811ca2559b2afcaa1674fdb9d9df6c1846da1cf24ea1.
- At the same source, registered TestModerationKafkaRebalanceReplayAndHold including production_runtime_binding passed in a 28.573188s supervisor window. Receipt SHA256 e509acf24e86368302d5b02d950fb7344c0ad7015235a9d19b71b99f4b4eeaef. No skips, cleanup verified for both. Separate PostgreSQL and Kafka fixtures do not establish a paired staging flow.

## Broken or unverified
- PR162 and PR226 merged with disabled defaults. The local author Inbox journey passed. Digest browser and managed acceptance remain open.
- At 44eab18e the registered coordination suite passed all six SQL groups on schema 4 with cleanup in 39.34 s. TestDigestNumberedPrefixFanoutSQL covered dedicated lock takeover, generation fencing, rollback, immutable replay and primary recovery after cutoff. TestDigestLostReservationReplySurvivesRestart and TestModerationClaimTelemetryPrivacy passed under race detection. The restricted Problem role at 9fb25c92 rejected missing UPDATE(quiz_count) and recovered after restoration.
- No full child acceptance, canonical publication or archive.

## Next action
- Recheck managed Problem and Quiz anchors, grants, private bindings and runtime isolation before activation.

## Notes for the reviewer
- The historical member checkpoint at c56bba1f covered the earlier SQL prefix. Treat its evidence separately from current runtime and deployment.

## B07 local integration

- NC-03 author outcomes and pre-check selection use TestPlanAuthorOutcome, the retained SQL and broker cases above and the accepted Quiz journey in #234. One local decision reached the author via Kafka, SSE and Inbox. Historical detail loaded for the author. Retain #225 authorization checks and #228 unavailable-detail handling separately. Asymmetric cookie coordination remains an Auth dependency for browser acceptance.
- NC-04 nonzero batch at #234 merge `106c41eb` used authorized temporary test overlays on three separate PostgreSQL 15.6 databases. TestDigestSeed used synthetic admission observations and real Quiz admission and pre-check. TestB07Auth and TestJointB07 served the restricted Auth directory and audited Problem queue over loopback mTLS. TestFanoutB07 ran twice in distinct worker processes. Both reads found exactly two distinct eligible recipients (active Moderator and Admin), each with zero Problems and one Quiz. No ordinary user, inactive Moderator or suspended Admin received a row. Cleanup verified.
- Only the digest clock readings and matching deadline translation used a shared test offset to enter the local 09:00 window. The host clock and migrations stayed unchanged. This verifies local fanout and restart deduplication, with no real-time scheduling or managed activation claim.
- NC-04 zero and unavailable results use TestDigestFanoutDistinguishesUnavailableZeroAndEmpty. Partial replay, lock loss and cutoff use TestDigestFanoutFreezesEvidenceAndResumes, TestDigestFanoutLockLossStopsNewEffects and the SQL cases above. Lost snapshots and cutoff races use TestDigestDirectoryLostReplyUsesSamePage, TestDigestLostReservationReplySurvivesRestart and TestDigestRunReconcilesLostReplyAfterCutoff. Reuse the reviewed B01–B06 results. No archive or new runtime selection.
- NC-04 shutdown recovery. TestDigestRunShutdownReconcilesPendingCommit reproduced zero primary reads when cancellation coincided with a lost COMMIT reply at cutoff. The worker now releases its lease and makes one bounded read before exit. The committed, rolled-back and unavailable-primary cases passed under race detection, including ten runs of TestDigestRun*. Digest use-case and container race checks passed. These tests simulate shutdown and preserve the separate joint result above.
