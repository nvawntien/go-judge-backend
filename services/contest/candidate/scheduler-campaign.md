# Scheduler/outbox SQL candidate — NOT executed

Task2.1 source-only Apply is recorded in PR116 comment7592578170. The frozen
Task1.4 a6f7bc36 campaign48590628041 is consumed and cannot run these tests.

The additive `verify-scheduler.sh` preserves the reviewed bounded GitHub-hosted
recipe's private Unix socket, networkless pinned PostgreSQL15.6 container,
non-superuser fixture role, finite setup/test/cleanup bounds and exact clean
source check. Its only semantic changes are selecting `^Test(Authority|Scheduler)PostgreSQL`
and including exact shared pkg/outbox/module inputs in the SHA256 inventory.
It installs no runtime DDL; test helpers explicitly install candidate/schema.sql,
candidate/scheduler.sql and the exact reviewed shared outbox fixture schema.

Execution requires independent review and a NEW source-bound one-shot resource
decision naming the immutable owning commit, recipe/test/DDL hashes, the pinned
image, all eight expected non-skipped suites plus twelve authority subtests and independent process/container/
scratch/socket cleanup. No execution authority is present in this document.
A separately reviewed controller must verify those inputs before invoking:

```sh
CONTEST_SOURCE_SHA=<new-approved-immutable-source> \
CONTEST_DISPOSABLE_SQL_FIXTURE=1 services/contest/candidate/verify-scheduler.sh
```

The new owning import changes the Sarama/pgservicefile/puddle/x-library dependency
graph relative to the accepted a6f7bc36 fixture. Therefore the separately authorized
new integrated invocation must run the five original authority suites/12subtests
as well as these three new scheduler suites. This is changed-dependency regression
coverage; it does not transfer either consumed earlier grant or extend its evidence.

Required new named suites:

- TestSchedulerPostgreSQLPublicationRollbackReplayAndUncertainCommit: failed real
  Enqueue transaction rolls back the obligation and publication; a lost successful
  commit replays the identical event/publication/start binding without new IDs.
- TestSchedulerPostgreSQLConcurrentNormalCatchUpAndCallerTimeouts: page/catch-up
  overlap produces one obligation; same business transaction observes the shared
  store's2s lock/3s statement limits; expired caller fails closed.
- TestSchedulerPostgreSQLRegistrationRollbackAndCrossTypeBarrier: failed required
  registration publication rolls back registration/fact; FAILED registered head
  blocks later starting-soon in the accepted shared contest lifecycle lane.

Compile-only hosted coverage is not actual SQL acceptance. Production role grants,
schema/Goose allocation and promotion, real Kafka, worker/listener activation,
physical execution cutoff and protected lifecycle operations remain separate.

Exact reviewable execution candidate: `cf0e3b3a05a9e3923f52196cd6ad735660b0ac1e`.
Runtime/module bytes match hosted65d0f578 PASS. The complete source/input inventory
is `openspec/changes/add-contests/scheduler-source-sha256.txt` in the evidence
successor; all listed hashes are computed from cf0e3b3a, not a moving worktree.
Controller must check out cf0e3b3a clean, pin Go1.25.8, verify inventory/input hashes,
require creation-only source-bound branch + attempt1, retain all8suite/12subtest
non-skipped PASS markers, and independently verify0processes/0containers/0scratch
plus recipe socket cleanup after the bounded unchanged safety envelope. A resource
approval must name this source/recipe; neither older grant applies.
