## Context

See [proposal.md](proposal.md), [NTF-RT01–03](specs/realtime-updates/spec.md) and assignment
[Issue98](https://github.com/nvawntien/astracode/issues/98). References:
[Actor/session policy](../../../../docs/architecture/notification/authorization.md),
[persistence/native ports](../../../../docs/architecture/notification/persistence.md),
[REST r1](../../integrate-notifications-core/contracts/notification.openapi.yaml),
[API cases](../../../../docs/architecture/contracts/notification/api-cases.json), Accepted ADR0005/0007.
NFR-C04/P05 and security/session obligations in the proposal apply; tasks.md owns measurable verification.
Shared Tickets/Actor/RevisionReader already exist at the approved baseline, not a live public stream.

## Goals / Non-Goals

Provide durable metadata-only invalidation and bounded owner-authorized SSE. No Submission changes, new Kafka
fact, Redis Pub/Sub delivery guarantee, UI mutation, new auth stack, producer/server or managed replica activation.
No dependency on Inbox's unmerged implementation: reuse its frozen semantics, not its feature code.

## Decisions

### Ownership and existing ports

Own services/notification/internal/application/usecase/realtime/, adapter/inbound/http/handler/realtime/,
adapter/outbound/stream/ and adapter/outbound/persistence/postgres/revision*.go with matching tests. No shared
Actor/Tickets/entities/ports/testkit, migration, SQL writer, router/config/container, harness/CI, gateway,
Submission or UI edits. Feature-private helpers/interfaces stay inside owned packages; central owns shared
changes and composition. Frame fixtures may be shared through feature evidence, not another contributor's files.

Reuse auth.Tickets.Issue/Parse, Actor.Check/Visible and CheckOutput, Clock/Revocations,
outbound.RevisionReader.Snapshot(ctx,actor)→entity.Snapshot, testkit.Clock/Revocations and existing contract probe.
Native int64 versions become exact decimal strings. Use shared crypto/session policy rather than copying
Submission or implementing a second verifier. No native RPC/consumer is needed for this child.

### C01 — ticket wrapper and unchanged session authority

NON-BREAKING POST /api/v1/notifications/events/ticket, issueMyNotificationStreamTicket, uses authenticated
trusted Actor and empty body only, r1 standard200/20000 ticket/expires_at response, no-store. exp is min(now+60s,
original session_exp); role/session_iat/session_exp are original verified claims. Shared Parse enforces purpose,
issuer/key/algorithm/owner. No caller identity override or inbox mutation. New admission requires now<ticket.exp.
Accepted Auth refresh-role behavior remains: old token role is not a current-DB-role assertion, demotion without
cutoff does not retroactively revoke it, logout-all uses original iat. No Auth role RPC or renewed authority.

### C02 — durable snapshots and bounded polling

RevisionReader obtains version and unread count from one read-only REPEATABLE READ owning snapshot with the
exact REST owner/digest predicate; absent recipient→0/0. Only committed state is authoritative. A polling hub
polls once per distinct active owner per replica rather than per browser; per-subscriber role/session still
controls filtered count/snapshot, so a cached Moderator count cannot be disclosed to a User with the same UUID.

Use fixed/injected clock and bounded workers/latest-only signals. Reviewed local defaults:2s polling,
100connections/replica,3/owner,4concurrent read batches,100active owners/batch. These are local test bounds,
not provider or managed sizing proof. Durable polling repairs missed local wakeups across replicas without a
new broker dependency. Cancellation joins/retires unused owner state; no orphan per-connection worker growth.

### C03 — stream admission, fresh checks and cleanup

NON-BREAKING GET /events/notifications?ticket=..., streamMyNotificationChanges, accepts no owner selector.
Validate ticket/query/Origin/slots before headers. Matching or absent Origin is subject to authorization;
foreign nonempty Origin is rejected. Safe pre-header r1 errors: malformed400, credential401, forbidden403,
overload429, dependency503, unexpected500; use defined codes, never raw ticket/URL/error. After headers an
error closes/releases the stream, not another JSON response.

Use text/event-stream; Cache-Control:no-cache,no-transform; X-Accel-Buffering:no; configured Origin/Vary.
Flush setup/frames/15s heartbeats, retry3000ms. Initial notification.snapshot carries version/unread_count;
notification.changed only version; id=version is not replay history. No content in SSE. At connection/reconnect,
read the authoritative snapshot; Last-Event-ID never selects history or another owner.

Check shared Actor/revocation/expiry after blocking DB/pause and immediately before every private output and
heartbeat. Bound connection by min(admittedAt+5min,original session_exp); ticket.exp is admission, not session
renewal or ongoing authority. Fresh wall-clock plus cancellation/timer prevents stale output after pauses.
Unavailable revocation fails closed. Bounded write deadlines/queues and deferred release cover cancellation,
slow client, write/flush failure, expiry and revocation. Keep latest pending version, not unbounded replay.

### C04 — reconnect and independent-replica verification design

Create owned fixtures with two independent hubs/handlers sharing a deterministic durable reader; do not rely
on a shared in-memory wakeup. Model other-replica commit, rollback, missed version, old/future/missing event ID,
reconnect and scope-specific snapshot. Feature fixtures never create inbox effects merely by connecting.
Prepare opt-in real owning-DB/two-instance fixture source for centrally reviewed registration, not a separate
unmanaged runner. Real two-replica latency/resource measurements are separately authorized acceptance, not
mock timings. No local fixture or result authorizes managed multiple replicas contrary to ADR0007 §5.5.

## Risks / Trade-offs

Different role scopes share one durable user version → keep authorization/count filtering per subscriber.
DB/clock and stream mocks do not prove isolation, physical cleanup or p95 → require actual task evidence.
Foundation SLICE=realtime runs only baseline suites until central feature-selector registration. Public
listener/certificate/route configuration and managed scaling remain central/platform gates, not this child.

## Migration Plan and lifecycle

No runtime migration is performed by this proposal. Reuse frozen Notification Goose00001/00002 and expected
schema2; any later additive SQL version is centrally allocated/reviewed, never runtime DDL, cross-service SQL
or a member-renumbered migration. Keep composition/routes/workers disabled; central integration owns eventual
wiring. Rollback disables feature code without deleting receipts/history or automatically running Goose Down.

Follow [Team Workflow](../../../../docs/process/workflow.md): assignment in the linked GitHub Issue; Gate1 on the
actual child draft PR with proposal/contract scope; same child PR for Apply and independent cross-tool/human
Gate2. Technical guidance lives here, task definitions/verification in tasks.md, session progress/blockers in
progress.md. The previously approved central ledger/task-receipt checks remain existing evidence mechanisms,
not substitutes for issue assignment, PR review or permission. Do not add another packet/bootstrap/approval
framework, copy personal prompts into architecture docs or maintain a second child progress record.

Normal branching is feature/<change-id> from develop with one accountable owner. The Orchestrator-approved
**DEV-READY exception** allows only limited isolated local work from
ba3a36e152b8cfcfe0026142f94ea280f544c0fb (implementation ancestor b058120a8845833122b91b5f9778e4873cd7ba8a),
before Foundation merge/archive/F-READY. It still needs this child's independent exact-head Gate1 and explicit
bounded Apply. The Orchestrator explicitly approved the narrow Gate1 boundary against immutable ba3a36e,
with inherited Foundation changes disclosed in each develop-targeting PR. Gate1 PASS/Apply already exist in
PR99/100/101; this is no longer an unresolved branch blocker. The current standing scope is recorded in
[program policy](../../../../docs/architecture/notification/program.md#standing-member-development-and-isolated-testing).
Do not copy a current whole ledger/R10 runtime over member evidence. F-READY remains unpublished.

No per-task approval is needed for ordinary continuation inside an actually approved scope. At a blocked
criterion, leave the task unchecked, update the single child progress.md, and continue another authorized
independent task. Actual native-owner/resource gates remain selective. No merge, staging, archive, deployment,
activation, Azure or bypass is authorized. GOV-01 is the previously approved M1-10 timing policy, not a staging
or archive waiver; Foundation's own lifecycle and later F-READY publication remain genuine separate gates.

Doc impact: update this child's existing proposal/design/tasks/progress and owned feature documentation as
implementation occurs. Final Integration owns shared router/gateway/frontend-shell and final API publication;
accepted ADRs/event contracts, product/delivery plan, workflow and canonical specs are not rewritten here.

Standing local scope extends to this child's assigned implementation/test tasks, including later verification
preparation, on the approved DEV-READY baseline. Registered bounded own-machine fixtures use the standing
policy reference; no per-task/per-ordinary-run Orchestrator approval is needed. This does not complete any
acceptance criterion or waive external/shared-schema reviews, real integration evidence or lifecycle gates.
