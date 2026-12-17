# A/B/C contributor onboarding

Read [shared REST authority/revision policy](../contracts/notification/contract-management.md), [program/F-READY](program.md), [ledger](ledger.json), [shared Actor policy](authorization.md),
[supported design](design.md), [persistence/ports](persistence.md), [contracts](../contracts/notification/README.md)
and canonical Notification/Realtime plus Accepted ADR-0005/0007/0009/0011/0014. The permanent index resolves the sole Integration-owned REST draft and eventual canonical publication; Foundation archive does not remove it.
Assignments are recorded in GitHub Issues [96](https://github.com/nvawntien/astracode/issues/96), [97](https://github.com/nvawntien/astracode/issues/97), and [98](https://github.com/nvawntien/astracode/issues/98). Technical guidance/task criteria/blockers belong to each existing child design.md/tasks.md/progress.md. This guide records the actual standing member scope linked below; it supplies no invented child review or runtime acceptance.

## Select a real Foundation baseline

F-READY is published at `c3790d870170f7f60c027bb4a6162cdac66bed09`.
Use current develop and the [developer workflow](../../process/workflow.md). Continue existing
feature branches. The read-only `scripts/notification/member-baseline.py` can diagnose a
publication or interface mismatch. It is not a per-session prerequisite. Retain reviewed
contract pins and coordinate breaking changes directly with affected owners.

## A — Inbox / UI

- Child `add-notification-inbox`; branch `feature/add-notification-inbox`; leaf IDs A01–A06, parent cards T04/T11.
- Own inbox use cases, `inbound/http/handler/inbox`, `postgres/inbox*.go`/`recipient_state*.go`, new
  `website/src/features/notifications` inbox/UI files, notification page and own tests.
- Do not edit shared Actor/ports/migration, generated code, Header/AppShell/AuthProvider, router or gateway.
  Session scope is injected through the existing AuthProvider boundary and shared policy contract.
- Start: `make test-notification-unit SLICE=inbox` from F-READY must compile/run its contract probes. After
  implementation, run targeted inbox handler/use-case/repository tests and website typecheck/Vitest.
- Verify coherent list items/page/total/unread_count/version; first read_at with current retry version/count;
  insert/read races; no staff ownership override; lower-version/previous-session responses discarded.
- Owning DB: under the independent-machine standing envelope (shared host still separately gated), `NOTIFICATION_FIXTURE_ALLOW=1 NOTIFICATION_RESOURCE_AUTH_REF=https://github.com/nvawntien/astracode/pull/95#issuecomment-7519537848 make test-notification-db SLICE=inbox`.
  Foundation's actual harness/marker/cleanup instructions govern, never a production DSN. Controlled integration
  with realtime/detail adapters follows central wiring; lack of Problem details yields a safe unavailable view.

## B — Moderation / Digest

- Child `add-moderation-notifications`; branch `feature/add-moderation-notifications`; B01–B07, T05/T06.
- Own moderation/digest use cases, feature Kafka adapter, moderation/digest repositories and reviewed
  background count/directory adapters. Shared offset frontier, native DTOs and migrations are Foundation-owned.
- Start: `make test-notification-unit SLICE=moderation`; implement accepted-event moderation mapping and atomic
  effects first. No Problem/Contest server is needed for those tests. Kafka source/topic/key/schema remain M1-06.
- B04 uses the now owner-approved digest r2 clients/Accepted ADR0015. Adopt the scoped central client handoff before implementing those wire
  adapters; no unapproved generation. Do not invent a directory protocol, copy a public lookup or treat a partial directory as complete.
  Deterministic internal ports/doubles support scheduler logic meanwhile; no digest activation is implied.
- Verify advisory-lock lifetime/loss, nonzero/zero/unavailable counts, frozen snapshots, complete pages, daily
  uniqueness, Pending+claimed-undecided definition, [09:00,09:15) cutoff and authoritative commit recovery.
- Owning DB: approved `NOTIFICATION_FIXTURE_ALLOW=1 NOTIFICATION_RESOURCE_AUTH_REF=https://github.com/nvawntien/astracode/pull/95#issuecomment-7519537848 make test-notification-db SLICE=moderation`; source server/
  private security tests remain separate activation evidence. No free-text moderation detail in this service.

B06 exact registrations are separate: `make test-notification-db SLICE=moderation` runs
TestModerationSQLAtomicity, TestModerationSQLReplayAndConflict and TestModerationSQLPrivacy against
schema2; `make test-notification-kafka SLICE=moderation-kafka` runs
TestModerationKafkaRebalanceReplayAndHold against the disposable broker. Both require the actual member
source, explicit opt-in/authority, Linux/WSL, committed input hashes and available independent-machine
capacity. The same supervisor/lock/300s deadline/one-container1CPU512MiB/tmpfs/independent cleanup apply;
no automatic retry, image pull or build inside the window. Preload the repository-pinned broker image
before the run under the machine's applicable resource policy. The broker plan creates exactly one
loopback broker/unique cluster and one initially empty partition of astracode.problem.events. It never
starts PostgreSQL simultaneously and cannot prove SQL+broker end-to-end atomicity. Missing source or a
skipped selector fails acceptance. New runner source needs normal review and its own actual run evidence;
registration or fake-runner tests alone are not B06 PASS. The shared-host reservation remains binding.

Approved B04 directory/counts-r2 contracts and generated clients are already available via immutable
a6f50dc24622d594d88d6e888241de7d50aa265f; old pending-owner comments in those frozen proto bytes are
historical, superseded by their actual ledger approvals. Auth/Problem server conformance, method security,
capacity and live integration remain separate gates; no new native design approval is requested.

## C — Realtime

- Child `add-notification-realtime`; branch `feature/add-notification-realtime`; C01–C06, T07.
- Own ticket/stream use cases, realtime HTTP handlers, revision adapter and bounded stream fanout tests.
  Do not change Submission SSE, shared Actor/session authority, gateway routes, website shell or signing policy.
- Start: `make test-notification-unit SLICE=realtime`; it compiles shared ticket/snapshot/session probes with no
  external servers. Verify inherited session_iat/session_exp, role transitions/cutoff, wrong purpose/owner,
  unavailable revocation, expired output after pause and identical snapshot visibility/count semantics.
- Owning DB: approved `NOTIFICATION_FIXTURE_ALLOW=1 NOTIFICATION_RESOURCE_AUTH_REF=https://github.com/nvawntien/astracode/pull/95#issuecomment-7519537848 make test-notification-db SLICE=realtime`. Separate authorized
  two-replica fixtures measure reconnect/current-state repair, coalescing, p95 visibility and cleanup. These do
  not enable managed replicas or supersede ADR-0007's deployment restriction.

## Commands, PR evidence and escalation

Use the appropriate `make test-notification-unit SLICE=...` probe and targeted feature tests.
Link CI, authorization and failure-path results in the PR. Reuse trusted equivalent checks.
Record task completion in OpenSpec. A mock does not establish remote readiness.
Coordinate contract gaps with the service owner and continue work outside the affected adapter.
Resource-sensitive execution still requires the applicable authorization below.

## Approved limited DEV-READY fallback

The [provisional approval](dev-ready-approval.json) is retained for history. F-READY supersedes
that branching process. No proposal-binding commit or parallel task record is required.

## Current standing authority — all four members

Use [standing member development and isolated testing](program.md#standing-member-development-and-isolated-testing)
for resource limits and escalation. Keep existing PRs and verified evidence.

On your **independent** Linux/WSL machine, after adopting the reviewed central selector and actual member tests:

```sh
# Commit feature/test/harness source and check local capacity first. Never use a remote Docker context.
export NOTIFICATION_FIXTURE_ALLOW=1
export NOTIFICATION_RESOURCE_AUTH_REF=https://github.com/nvawntien/astracode/pull/95#issuecomment-7519537848
make test-notification-db SLICE=inbox       # Member2: exact two committed feature SQL groups
# Member1: SLICE=realtime, actual C04 helper + central enrollment test; not proof of missing C02/C05 cases
# Member3: prepare actual SQL/Kafka source, then central registers the real groups; no Foundation fallback
```

The supervisor still requires clean pinned source, local engine/image, exclusive local lock, caps/deadlines,
restricted roles and verified cleanup. It writes receipt.json in its printed temporary evidence directory.
Preserve receipts/logs in your child evidence; failed/skipped/uncertain cleanup never counts as PASS. Windows
unit evidence is valid, but these owning fixtures/repository Linux guards use Linux/WSL; do not weaken them.
New manually diagnosed source-fix runs within the standing bounds require no new Orchestrator request.
Shared-host exclusivity is **not** released by these commands or by this policy.

C06 uses the separately enrolled `SLICE=realtime-performance` and Central fixture-tagged wrapper, calling
Member1's actual committed helper. It is not covered by the ordinary standing SQL permission. After reviewed
adoption, genuine F-READY/C01–C05 acceptance and a separate immutable measurement grant, the one-shot command
is `make test-notification-db SLICE=realtime-performance`, with `NOTIFICATION_FIXTURE_ALLOW=1`,
`NOTIFICATION_C06_MEASUREMENT_ALLOW=1`, and both `NOTIFICATION_RESOURCE_AUTH_REF` and
`NOTIFICATION_C06_MEASUREMENT_AUTH_REF` set to that actual grant's URL. Do not set these from this preparation
document. The [accepted Foundation enrollment design](https://github.com/nvawntien/astracode/blob/c2b0e0744078b91bd71f6f5fa1301cdae13f7222/openspec/changes/add-notifications-core/design.md#f07-follow-up--isolated-c06-performance-enrollment)
defines the300s budget, exact workload, accepted32MiB local heap sentinel, separate process RSS and backend-only
measurement boundary. Member1 owns adoption, compile verification and C06 evidence; Central does not edit
the member branch or reuse C04/C05 resource receipts. Preserve actual C05 results without rerunning them.

For current approved Auth/client adoption, use the immutable commits and existing Issue96/97/98/PR records.
Do not copy whole central task ledgers over member evidence. Shared file conflicts go to the central owner;
ordinary feature/test progress stays with the accountable child owner. No member implementation is done centrally.
