## Context

See [proposal.md](proposal.md) for motivation and [NC-02](specs/notification/spec.md) for behavior. Assignment
and accountable owner are tracked in [Issue96](https://github.com/nvawntien/astracode/issues/96), including the
UI contribution; the child remains one owned change. Foundation/native interfaces exist at the approved local
baseline, while public Notification handlers/UI are not implemented or activated.

References: [Actor/session policy](../../../../docs/architecture/notification/authorization.md),
[persistence](../../../../docs/architecture/notification/persistence.md),
[contract management](../../../../docs/architecture/contracts/notification/contract-management.md),
[REST r1](../../integrate-notifications-core/contracts/notification.openapi.yaml),
[API cases](../../../../docs/architecture/contracts/notification/api-cases.json), Accepted ADR0005/0007/0011.
This design relies on NFR-R04, S01–S03 and the NFR IDs in the proposal; measurable criteria belong to tasks.md.

## Goals / Non-Goals

Provide a coherent inbox/read vertical slice with disjoint backend/UI files and one Actor/visibility policy.
No mark-all/unread/delete/preferences, recipient override, Auth role RPC, SMTP, Contest producer/server,
moderation-detail backend, new API framework, public route activation or other-child implementation.

## Decisions

### Stable ports and file ownership

Reuse existing outbound.InboxStore exactly: ListOwned(ctx,auth.Actor,page,limit)→entity.Snapshot;
CountUnread(ctx,auth.Actor)→entity.Snapshot; MarkReadOwned(ctx,auth.Actor,uuid.UUID)→entity.ReadState, all with error.
Reuse entity.Item/Reference/Snapshot/ReadState, shared auth.Actor.Check/Visible, Clock/Revocations,
http/trust and existing pgx conventions. The native int64 version projects to exact decimal text; reference
subject stays text, never JavaScript Number. Frozen schema/interface pins are in
[DEV-READY manifest](../../../../docs/architecture/notification/dev-ready.json).

Backend owns new services/notification/internal/application/usecase/inbox/, inbound/http/handler/inbox/,
postgres/inbox*.go and recipient_state*.go, with matching tests. All abbreviated adapter paths are under
services/notification/internal/adapter. UI owns only website/src/features/notifications/ and
website/tests/notifications-*.test.*. The backend owner alone maintains child tasks/progress/task receipt and
single child PR. UI submits its owned commits/evidence for that owner to integrate; no competing child PR or
shared branch writes are prescribed. Shared contracts, migrations, Actor, transaction.go/schema.go, testkit,
router/container/config, CI/harness, proto, Header/AppShell/AuthProvider/lib/api and gateway remain centrally
owned. UI page implementation is isolated under features until central public-route integration is authorized.
This uses vertical feature ownership without concurrent edits to shared infrastructure.

### A01/A03 — owning query and read transaction boundaries

Implement ListOwned/CountUnread as read-only REPEATABLE READ snapshots containing rows/count/version together.
Apply recipient_id=Actor.UserID and the same digest visibility predicate to rows, totals and unread count before
pagination. Order created_at DESC,id DESC. Read recipient_state.version in the same snapshot; absent recipient
state means empty/version0, not a new row written by a GET. Validate offset arithmetic before SQL; retain the
existing indexes and precise subject values. Separate reads at READ COMMITTED could mix versions, so are not used.

MarkReadOwned begins READ COMMITTED, locks the owning recipient_state first, then selects only the visible
owned target. Foreign/missing/hidden share ErrNotFound even for staff. Only a first transition writes read_at
and increments recipient version; preserve the first timestamp under the schema trigger. While holding the
recipient lock, read current filtered unread/count/version and return that coherent response after commit.
Other visible writers use the same lock discipline; cross-recipient lock order is UUID order. No network/RPC
inside a transaction. Rollback/cancellation keeps state atomic; uncertain COMMIT returns unavailable, and a
retry recovers durable state rather than inventing success. A frozen first response would become stale after
another mutation, so idempotency freezes read_at, not returned version/count.

### A02 — application and HTTP responsibilities

Use cases depend on InboxStore plus shared Actor/revocation/clock, validate business arguments and delegate;
they contain no Gin parsing or SQL. Handlers perform strict query/path/body allowlists, obtain the already
trusted Actor, invoke use case and project native values to pkg/response's existing envelope. Existing Problem
handlers illustrate thin adapters; do not copy legacy role/claim handling that loses original session bounds.
Register handlers on isolated test routers only; production wiring is central.

NON-BREAKING operations: listMyNotifications GET /api/v1/notifications; getMyNotificationUnreadCount GET
/api/v1/notifications/unread-count; markMyNotificationRead PATCH /api/v1/notifications/{notification_id}/read.
Use exact r1 request/response/example schemas, page defaults1/20/maxlimit100, stable page metadata, unread_count
and decimal version. PATCH accepts only {is_read:true}, canonical UUID, no extra/trailing input. GET has no
body/unknown/repeated query. No caller-selected owner, list side effect or arbitrary text.

Map malformed query400/40000, read body400/40001, UUID400/40002; credential401/40100–40102 per r1,
unsupported role403/40300, missing/foreign/invisible404/40400, temporary DB/revocation503/50300 and unexpected
500/50000. No legacy50001 (HTTP400), raw SQL/claims in errors or false empty success. Cache-Control:no-store;
correlation is not identity. Reuse gateway provenance/Actor; never trust direct X-User headers or add a current
role lookup. The contract remains a single Integration-owned OpenAPI, not copied into feature files.

### A04 — UI state and integration boundaries

Reuse existing apiRequest/buildApiUrl/ApiError/NetworkError, AuthProvider and Vitest conventions without
editing their shared files or adding an authentication framework. Feature-local types mirror r1. Bind each
request and canRetry callback to an injected opaque credential-scope generation plus owner/role identity;
AbortSignal and response-discarding alone cannot stop cross-scope automatic retry. HttpOnly cookies are not
readable JWT storage. AuthProvider exposes its existing opaque generation through notificationCredentials.
The shared Auth owner enforces the [credential boundary](../../integrate-notifications-core/design.md#a04-credential-scope-and-canretry)
in lib/api.ts before sending any cooperating session change. Read-only identity reconciliation stays available
when coordination fails. A blocked sign-out must alert the user and reconcile the session.

Maintain exact version watermarks per scope, with query/request generation for pages. Reject old-scope replies
regardless of version and lower same-scope versions; surface equal-version contradictions in the same snapshot
instead of guessing. Clear/cancel state and stream/ticket on logout, role/credential/user change or unmount.
Preserve first read_at, use returned authoritative count/version, never blind decrement. Paging/invalidation
may shift rows; deduplicate UUIDs and refetch rather than treating pages as immutable.

Render loading/empty/populated/error/unavailable/pending-read states and controlled templates for approved
kinds/references only. No event HTML, premium text, arbitrary URL or persisted detail/ticket cache. An injected
invalidation client uses notification.snapshot(version,unread_count) and changed(version) only; reconnect gets
current state, not Last-Event-ID replay. Backend Realtime is separately owned. Only the explicitly selected
Problem-owned historical detail adapter may fetch feedback. Never cache comments. When disabled, preserve
the notice and show safe unavailable details. Central owns actual page/shell/provider
wiring. UI reports blockers in Issue96; the accountable owner maintains the single child progress.md.

## Risks / Trade-offs

SQL isolation/lock correctness cannot be proved by mocks → require the task's real owning SQL evidence.
Frontend live scope/detail dependencies are unavailable → keep those integrations gated without weakening
unavailable/stale-response behavior. Baseline fixture slice selectors run Foundation tests, not automatically
new Inbox cases → central registration and non-skipped case evidence precede SQL acceptance.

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
