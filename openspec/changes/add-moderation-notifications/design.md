## Context

See [proposal.md](proposal.md), [NC-03/04](specs/notification/spec.md) and assignment [Issue97](https://github.com/nvawntien/astracode/issues/97).
Read [shared design](../../../docs/architecture/notification/design.md),
[persistence/ports](../../../docs/architecture/notification/persistence.md),
[event integration](../../../docs/architecture/contracts/notification/README.md#event-integration),
[accepted registry](../../../docs/architecture/contracts/events/registry.json), Accepted ADR0005/0007/0011 and
Proposed ADR0015. NFR-R04/privacy/recovery obligations in the proposal apply; tasks.md owns verification.
Foundation decoding/transaction/native ports exist at the approved local baseline, not live Problem/Auth servers.

## Goals / Non-Goals

Deliver safe author history and daily authoritative count-only digest. No detail/comment storage, Notification
moderation-detail RPC, cross-service SQL, producer/server implementation, SMTP, Contest or business activation.
B01/B02 need no live directory; unavailable external native sets gate only affected adapters and real acceptance.

## Decisions

### Boundaries and reusable interfaces

Own services/notification/internal/application/usecase/moderation/ and digest/; adapter/inbound/kafka/moderation*.go;
adapter/outbound/persistence/postgres/moderation*.go and digest*.go and matching tests. After native owner review
only, own adapter/outbound/auth/digest_directory*.go and problem/review_counts*.go. Abbreviated paths are under
services/notification/internal. No shared Actor/entity/port/testkit/base-frontier/transaction/schema, migration,
CI/harness, proto, runtime composition, UI or Auth/Problem server edits. A feature-private digest port can live
beside its usecase, without inventing a shared wire contract or changing frozen signatures.

Kafka adapters decode/select and delegate typed facts. Usecases map/orchestrate; EffectWriter performs only
owning SQL within the provided pgx.Tx and never commits its caller's transaction or does network work. Reuse
base.Decoder, entity.Fact/Effect/Reference/CountsSnapshot/RecipientPage, outbound.EffectUnitOfWork,
postgres.Store/EffectWriter, base.Frontier and testkit.Clock/MemoryTransactions/RPC/EventRecord/EventAssets.
ReviewCountsReader.Snapshot(ctx,requestUUID,dueAt) and DigestRecipientDirectory.ListSnapshot(ctx,requestUUID,
snapshotUUID,dueAt,pageToken) are existing internal ports, not proof of approved external protobuf.

### B01 — safe immutable fact mapping

Consume only astracode.problem.pre-check-completed.v1 and astracode.problem.moderation-decided.v1, source
astracode/problem-service, topic astracode.problem.events, exact subject key, shared content-review cohort.
Reuse accepted JSON schemas directly; do not copy or modify them. The decoder already validates raw bytes,
routing, exact numeric identity and optional compatibility. Payload.user_id is recipient, not a directory.

Failed precheck maps to PrecheckFailed; passed/system_error yields no failure notice. Approved/changes_requested/
rejected decisions map to matching entity.Kind; rejected keeps required controlled reason_category. Retain
content_kind, exact Fact.Subject text, review/decision UUIDs. Problem IDs can exceed2^53; quiz IDs are UUIDs.
No decision_id invented for precheck, no comment/diagnostics/premium text/title/address/URL projection. Output is
a declarative effect plan, not persistence/send. Distinct decisions remain separate historical notices; no
arrival-time current-winner replacement. Fact identity is source+id, not broker/publication identity.

### B02 — atomic fact/effect/version/disposition and offsets

Observe broker records through the shared claim-generation Frontier. Apply accepted plans, including no-effect
passed/system_error, through ApplyFactOnce with completed disposition. Unsupported/unselected/malformed/routing
mismatch uses existing sanitized disposition path without business dedup. Mark durable only after successful
commit; acknowledge only the contiguous durable observed prefix. DB failure leaves unresolved work; old rebalance
generation cannot acknowledge, and feature code never calls MarkMessage for a later completed record. Serial
processing per partition is the baseline; do not invent another concurrent offset protocol.

Foundation Store inserts fact/effect receipts, orders recipient locks and supplies the same transaction to the
feature moderation EffectWriter. Writer validates in_app/kind, inserts matching inbox target/origin/reference,
then increments recipient version in that transaction. Bind validated Fact context immutably per call if needed;
never shared mutable lastFact or a second transaction/commit. This is independent of Inbox's unmerged reader.
Schema2's deferred exact-target constraints remain active. Known identical duplicates recover existing effects;
conflicting known fields yield ErrConflict, rollback and no overwrite. No dedicated conflict disposition exists
in schema2: the owner-approved incident/partition-hold policy is recorded in program.md; its additive persistence/helper is still unpromoted. Do not add an enum, raw DLT or success ack.
An unresolved observed record cannot be skipped by later records in its partition. Correlation uses only validated
provenance. Concrete contract blockers belong in progress.md, not a guessed runtime policy.

### B03 — due window, session lock and run fencing

Use injected clock to calculate local date,09:00 due and exclusive09:15 cutoff in Asia/Ho_Chi_Minh, including
UTC/local boundaries. No historical daily backlog. A dedicated PostgreSQL session holds the nonblocking
advisory lock for digest-kind/date throughout a run; do not return a session-locked connection to the pool.
Lock loss cancels outstanding RPC/admission and prevents writes; reacquisition needs reviewed persisted fencing.
Use feature-private lock/storage doubles for permitted local logic; never enable the production scheduler.

Time before due yields no work; source/lock unavailable is deferral within the window, never authoritative zero.
No new effect attempt at/after cutoff. The approved digest-only correction cancels outstanding work,
reconciles started transactions and retains an actual admitted late commit without inventing commit time or
creating replacement attempts. Central owns the reviewed admission/generation/primary-recovery helper;
Contest/email/ADR0014 deadlines are unchanged. Existing digest schema lacks explicit fields for all conceptual
run-generation/request/expiry evidence; persistent mapping/additive schema review is a selective blocker, not
permission to put opaque state in scan_position or edit frozen migrations. Do not claim fencing from memory.

### B04 — reviewed count/directory clients

ADR0015 independent architecture/human acceptance and exact r2 Auth/Problem/security contract approvals are recorded. Approved generated clients are available in the scoped central handoff; actual server/security conformance remains separate. These exact approvals satisfy the contract prerequisite for local adapters; unrelated native sets remain gated. Current public Auth lookup is not that directory.
Use only pinned scoped digest-directory/digest-counts generation after actual approval; central coordinates
actual proto/pkg paths. Clients implement the existing internal ports; servers remain Auth/M1-07/M1-08-owned.

Native UUID/int64/Timestamp, certificate-verified method-scoped Notification identity,2s/call,3calls/5s operation,
daily cutoff and finite page/batch budgets. Stable request/snapshot/page bindings recover lost responses. No
names/emails. Zero counts differ from unavailable; expired/incomplete/mixed snapshots or unknown queue/eligible
population fail closed, never silently replace a frozen set. Active nonsuspended Moderator/Admin and Pending+
claimed-undecided definitions have exact r2 owner acceptance; owning servers must still implement/prove them. No network/RPC during per-recipient effect transaction.

### B05 — frozen evidence and restartable count-only fanout

Persist/recover first successful Problem count snapshot with exact browser-safe counts. Both0 closes the date
without effects. Nonzero requires frozen successful count evidence and COMPLETE same-generation Auth recipient
snapshot before fanout. Partial directory is not complete, outage not0, expired snapshot not a new population.
Durable request/expiry/run identity depends on the central mapping above; internal doubles prove logic only.

For each frozen recipient, use one owning transaction: validate daily/run/lock/cutoff evidence; lock recipient
state in the reviewed order; insert unique daily recipient, matching inbox origin/target/count/date; increment
recipient version once and commit recipient status together. No fabricated Kafka event/effect receipt for local
digest jobs, no network in this transaction. Preserve schema2 digest target FK and recover stable inbox IDs.
Dedup/uniqueness remain necessary despite advisory locking.

Lost COMMIT reply stays recovering until primary/in-flight transaction outcome is resolved/fenced. After cutoff,
recover real committed rows only, including an admitted late commit, never create missing effects or retry
history. Never fabricate commit timestamps or delete/reissue a real effect. Actual generation/advisory ownership,
no-new-attempt cutoff and cancellation/primary-recovery evidence remain required; physical commit-before-cutoff
is not the approved digest policy. Contest/email/ADR0014 deadline obligations remain unchanged.

## Risks / Trade-offs

Remote queue/recipient/snapshot definitions remain unapproved → gate B04/real digest only; continue moderation
facts and internal logic. Existing schema/helpers do not themselves prove run fence/cutoff → retain explicit
progress blockers. Foundation fixture selectors do not run new feature SQL automatically → central registration
and actual non-skipped tests are required; mocks are not SQL, mTLS, producer or managed readiness.

## Migration Plan and lifecycle

No runtime migration is performed by this proposal. Reuse frozen Notification Goose00001/00002 and expected
schema2; any later additive SQL version is centrally allocated/reviewed, never runtime DDL, cross-service SQL
or a member-renumbered migration. Keep composition/routes/workers disabled; central integration owns eventual
wiring. Rollback disables feature code without deleting receipts/history or automatically running Goose Down.

Follow [Team Workflow](../../../docs/process/workflow.md): assignment in the linked GitHub Issue; Gate1 on the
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
[program policy](../../../docs/architecture/notification/program.md#standing-member-development-and-isolated-testing).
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
