# progress.md — add-notification-realtime

## Verified state
- PR101 feature/add-notification-realtime, original head 97b1ae91fcd39361f3145c9bdcd82b596bbb3e57 reconciled with develop 182d4a4a47d09362b68ce717d34e76686c90843e. Historical commands, evidence references, hashes and review links remain in that first parent.
- C01–C04 retain their original child receipts. Prior C04 TestRealtimeReplicaAcceptance passed on 6daf6070 with two listeners and separate hubs and pools. Four C05 SQL groups passed on 80713d06 against schema 2. Neither result proves the current runtime or capacity.

## Last session
- Preserved develop's Gin handlers, outbound stream port, hub, shared supervisor, workflows and current tests. Restored the owning replica, revision and measurement fixtures and recorded Realtime Gate 1 and Apply receipts only.
- The initial build exposed obsolete concrete subscription and capacity references. Adopted the retained performance fixture from 76269f81 and applied the same outbound.StreamSubscription and outbound.ErrStreamCapacity changes to revision acceptance. No assertion, limit or production behavior changed.
- Go 1.25.8 make test-notification-unit SLICE=realtime, go test -race for the Realtime handler and PostgreSQL adapter, and tagged notification_fixture race compilation passed. Lifecycle consistency passed for eight children and 52 tasks.
- Go 1.25.8 and Node 22.24.0 make test passed with IPv4-first networking, including 921 frontend tests, production build and strict OpenSpec 40/40.

- At 8b97c46e516f7aa7c19a560ac310f25fe36085d6, make test-notification-db SLICE=realtime-revision passed TestRevisionLiveSnapshotIsolation, TestRevisionLiveCommittedPolling, TestRevisionLiveVisibilityAndAuthorization and TestRevisionLiveCanceledSnapshotReleasesConnection (19.865746s supervisor). SLICE=realtime passed TestRealtimeReplicaAcceptance including member_feature_assertions (66.250775s supervisor). Both used the registered local PostgreSQL 15.6 fixture, zero skips, verified cleanup. Receipt ordering keeps the independent PR99 ledger delta mergeable.

## Verification scope
- Published F-READY and the schema 4 replica and snapshot results above satisfy C05 together with the current Realtime unit suite and 129 passing race cases including subtests. [TestRealtimePerformanceAcceptance](https://github.com/nvawntien/astracode/pull/228#issuecomment-7669598124) and independent C06 review passed at ad865dc8 with green CI. Two local replicas received 60/60 samples with p95 1.999152267 s, sampled heap peak 3,409,344 bytes and zero connections held after drain. Process, listener and container cleanup verified within 50.43 s. The one-use grant is consumed. Browser latency, managed capacity and staging remain unverified.

## Next action
- Verify genuine committed events, reconnect and logout through staging.

## Notes for the reviewer
- PR212 owns current HTTP composition. PR99 separately preserves the Inbox evidence. This delta changes only Realtime tests and lifecycle records.
