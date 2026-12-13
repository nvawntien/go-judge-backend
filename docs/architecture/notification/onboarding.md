# A/B/C contributor onboarding

Read [shared REST authority/revision policy](../contracts/notification/contract-management.md), [program/F-READY](program.md), [ledger](ledger.json), [shared Actor policy](authorization.md),
[supported design](design.md), [persistence/ports](persistence.md), [contracts](../contracts/notification/README.md)
and canonical Notification/Realtime plus Accepted ADR-0005/0007/0009/0011/0014. The permanent index resolves the sole Integration-owned REST draft and eventual canonical publication; Foundation archive does not remove it.
Assignments are recorded in GitHub Issues [96](https://github.com/nvawntien/astracode/issues/96), [97](https://github.com/nvawntien/astracode/issues/97), and [98](https://github.com/nvawntien/astracode/issues/98). Technical guidance/task criteria/blockers belong to each existing child design.md/tasks.md/progress.md. This guide records the actual standing member scope linked below; it supplies no invented child review or runtime acceptance.

## Select a real Foundation baseline

F-READY is currently **unpublished**. The central owner must complete Foundation, normal lifecycle and the
publication checklist. The reviewed proposal head is not a substitute. The verified `ready_commit` is an ancestor implementation checkpoint. Member branches MUST start from a
verified develop commit containing its committed publication record, not from that earlier checkpoint itself.
The helper also verifies the selected base's actual hosted technical checks through read-only GitHub access; it
does not demand a self-referential CI receipt inside that base. Ordinary unit/contract validation stays offline.
This future command refuses null/unpublished/mismatched receipts or incomplete base CI:

```sh
# Future onboarding, run from the repository only after your own assignment/Apply authorization.
set -eu
git fetch origin
TASK_NOTIFICATION_BRANCH_BASE=$(python3 scripts/notification/member-baseline.py --ref origin/develop)
# The helper requires a committed publication record, ready_commit ancestry, lifecycle receipts and pinned contracts.
# Inspect git worktree list / branch list; stop if your destination/branch already exists.
git worktree add -b feature/add-notification-inbox ../astracode-notification-inbox "$TASK_NOTIFICATION_BRANCH_BASE"
```

For B/C substitute exactly the child/branch/worktree names below. Do not reuse another member's worktree.
The branch base contains the implementation/archive ancestors AND publication record. Record both that base
SHA and the ledger ready_commit, your accountable owner role and pinned contract manifest in your own child
proposal-binding commit; never guess a self-referential publication SHA. Open your own
draft PR targeting develop and obtain your child's formal Gate 1 approval before Apply. This is not approval
to edit the program ledger or another child. If your proposal is archived/missing, ask the program owner for
the approved lifecycle/branch checkpoint; do not recreate it ad hoc.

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

The `make test-notification-*` commands now exist in the Foundation implementation candidate. Their execution
does not publish F-READY: genuine review, lifecycle and publication receipts remain required. Ordinary member unit work needs Go1.25.8, repository
Node22 frontend tools where applicable and the reviewed testkit, not Azure, full Compose or real remote servers.
CI must already register Notification before any member starts; do not wait until final integration.

Run targeted tests plus `GOTOOLCHAIN=go1.25.8 make test-quick` and full `make test` for your reviewed checkpoint,
strict child/all OpenSpec, frozen generation/contract checks and whitespace. Registered isolated own-machine SQL/replica fixtures use the standing envelope below; source/limits/markers and proven cleanup remain mandatory. Unregistered Kafka/MailHog/large campaigns and shared-host work remain selective gates.

PR evidence: own child/leaf IDs, exact F-READY SHA/manifest, scenario/test names, command/results/skips, allowed
file diff, concurrency/privacy negatives, external pending gates and feature-disabled state. One child owner
updates tasks/progress; central owner alone handles shared wiring/migration/codegen and program receipts.
Gate 2/merge does not waive staging/archive/activation. No task is complete merely because a double passed.

Contract gap: attach the smallest failing case and compatibility impact, contact the central/Foundation owner
and relevant service owner, stop only the affected adapter and continue unrelated authorized tests. Do not
modify accepted events/ADRs, invent fields, self-approve a gate or patch another member's files.

## Approved limited DEV-READY fallback

[Immutable candidate and pins](dev-ready.json): `b058120a8845833122b91b5f9778e4873cd7ba8a`.
The Orchestrator explicitly approved this limited local baseline. It is not F-READY or normal lifecycle completion.
Numbered-role assignments are recorded in the linked Issues; account handles have not been supplied. Each child's actual draft-PR exact-head Gate1/Apply remains required before implementation. The validator checks the exact provisional baseline/approval for A/B/C; it still rejects merge/staging/archive
before F-READY. No child Gate1/Apply approval is inferred. No provisional feature merge, staging, archive or
activation is permitted before the normal Foundation dependencies are satisfied.

Members branch from the unique commit introducing [the committed approval receipt](dev-ready-approval.json),
which contains both the b058120 implementation ancestor and approved policy/validator. The helper resolves
that ancestor publication commit and verifies its actual hosted CI; it does not select a pre-policy source or
demand a self-referential receipt SHA. Record b058120 as implementation_base and the printed branch-base SHA
in your child PR. No uncommitted R10 code enters that baseline.

Candidate evidence: actual A/B/C probes, immutable schema2/ports/Actor/ticket and REST r1 hashes, real SQL at
df327d2 with measured14.813992s/cleanup, and exact-head21-success/3-skip CI are pinned in the manifest.
R10 touches managed delivery/roles/guards, not these frozen member contracts. Exclude managed role/TLS, shared migrations/wiring, unapproved external wire adapters, deployment and activation from member scope; the approved digest r2 adapters are explicitly permitted.
That historical subset is superseded by the standing scope below for the already Gate1-approved children. A01–A06/B01–B07/C01–C06 local development and test preparation are authorized, with selective owner/schema/acceptance gates preserved.

Proposed commands, **only after those explicit approvals**:

```sh
git fetch origin
git worktree list
TASK_NOTIFICATION_DEV_BASE=$(python3 scripts/notification/member-baseline.py --dev-ready)
git cat-file -e "$TASK_NOTIFICATION_DEV_BASE^{commit}"
# Inspect existing branches/paths first; do not replace an existing member worktree.
git worktree add -b feature/add-notification-inbox ../astracode-notification-inbox "$TASK_NOTIFICATION_DEV_BASE"
# B: feature/add-moderation-notifications ../astracode-moderation-notifications
# C: feature/add-notification-realtime ../astracode-notification-realtime
```

Each child owner records `implementation_base` in their exclusive children/<change-id>.json record and
the approved DEV-READY authority, candidate SHA, pins and child Gate1 in their own
proposal-binding commit. Use the A/B/C owned-file/positive/negative/concurrency checklists above and the
child's proposal/design/tasks. No member edits central ledger, shared migrations, ports, generated artifacts,
router/gateway/composition or another child. Deterministic testkit supplies memory transactions/effects,
revocation/session state, clocks, records and native-port doubles; ordinary probes require no remote service.

Actual child draft-PR Gate1 review: exact reviewed child head; accountable owner from its Issue; approved baseline and hashes;
exclusive file list; mapped requirement/ADR/scenario tests; external gates; disabled integration; independent
review and explicit Apply authorization. PR evidence includes commands/results/skips and atomic updates
to only that child's tasks.md/progress.md and namespaced task record.

When F-READY is genuinely published, central owner verifies every candidate pin against that baseline and
compares R10-managed-only changes. Member fetches develop, obtains the publication-containing base using
member-baseline.py, and merges that verified base into their own branch (or rebases only an unshared branch
with explicit owner coordination). Resolve only owned-file conflicts, rerun probes/own tests, record new
baseline and obtain renewed review for any contract change. No force-push or silent pin update.
Escalate the smallest failing case to the Foundation and affected contract owner; stop only affected work.


## Current standing authority — all four members

Use [standing member development and isolated testing](program.md#standing-member-development-and-isolated-testing)
for current scope, ownership, resource envelope and escalation. It extends the former DEV-READY subset without
publishing F-READY. Existing member branches/commits are preserved; do not recreate worktrees or import the
whole Foundation/R10 tree. The branch base remains ba3a36e and implementation_base b058120. Complete tasks
only with their actual required evidence; later task preparation is not lifecycle acceptance.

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
