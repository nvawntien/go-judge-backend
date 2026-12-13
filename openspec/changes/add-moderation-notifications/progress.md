# progress.md — add-moderation-notifications

## Verified state
- PR100 feature/add-moderation-notifications, first parent 63143596ef40d3f7b275f32f7a51b22f8bcbfe89 contains original receipts, source references and the NC-03/NC-04 evidence matrix. Reconciled against develop 182d4a4a47d09362b68ce717d34e76686c90843e.
- B01 retains the original 436c733 mapping evidence and 44fd2d2 task receipt. B02 completed on b3ce9615489b914992a50048c8307c8e6375fdc0. B03–B07 remain unchecked pending current acceptance and dependencies.

## Last session
- PR104, PR126 and PR177 adopted the PostgreSQL coordination, Digest bridge and moderation consumer. Kept current gRPC directory and counts adapters, serial wake loop, broker binding, privacy coverage, runtime group test and central fixture selectors. No second adapter or scheduler.
- Recovered only this child's independent Gate 1, Apply and B01 receipts into the current ledger. The source and contracts remain identical to develop.
- Go 1.25.8 make test-notification-unit SLICE=moderation and uncached race tests passed for Digest use cases, gRPC adapters, Kafka intake, PostgreSQL adapters and container. The lifecycle audit passed for eight children and 52 tasks. Ordinary race tests exclude real enrolled resources.

- Local fixture correction only. At 8847a592 the guard owner check failed because managed setup ran before the test transferred ownership. At 36f24117 the separate ordinary login still had position-lock EXECUTE. Both failures were cleaned independently. Moved both existing setup steps before allow_runtime and after the ordinary tests. No production grants, owner checks or migrations changed.
- B02 follows the [approved conflict policy](https://github.com/nvawntien/astracode/pull/104#issuecomment-7512524123). Focused TestPartitionFrontier and TestModerationClaim race tests passed, including stale generation, numeric gaps and replay. All 46 fixture safety tests passed. Go 1.25.8 / Node 22.24.0 make test passed, including strict 40/40.
- At b3ce9615, registered coordination SQL passed six groups in 15.119242s including TestDigestNumberedPrefixFanoutSQL, TestCoordinationRuntimePrivilegesSQL, TestModerationSQLAtomicity, TestModerationSQLReplayAndConflict, TestModerationSQLPrivacy and TestManagedRuntimeRoleSQL. Receipt SHA256 bc0ccb3cb0fc3a9c745d811ca2559b2afcaa1674fdb9d9df6c1846da1cf24ea1.
- At the same source, registered TestModerationKafkaRebalanceReplayAndHold including production_runtime_binding passed in a 28.573188s supervisor window. Receipt SHA256 e509acf24e86368302d5b02d950fb7344c0ad7015235a9d19b71b99f4b4eeaef. No skips, cleanup verified for both. Separate PostgreSQL and Kafka fixtures do not establish a paired staging flow.

## Broken or unverified
- PR162 still owns the combined executable and paired delivery review. No new business activation or populated browser acceptance.
- The retained Problem census integration d6f800cb depends on the owning executable. Community 6.5 requires both-kind writer and backfill evidence. Preserve unavailable counts until authoritative. Real Auth Directory, snapshot-fenced fanout, restart and cutoff acceptance remain open.
- No full child acceptance, canonical publication or archive.

## Next action
- Reconcile the retained census with the reviewed executable and prove private authority behavior before enabling Digest.

## Notes for the reviewer
- The historical member checkpoint at c56bba1f covered the earlier SQL prefix. Treat its evidence separately from current runtime and deployment.
