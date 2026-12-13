## Context

This is Discovery/Propose only, based on develop `0855e6bb8cf66af1484294952048c0170c427dc7`.
[Proposal](program.md), [coverage/dependencies](verification.md), and [decisions](decisions.md) distinguish
accepted architecture from draft M1-10 contracts. No implementation task has started. The actual child map and Foundation scope are now finalized in program.md; earlier macro T01–T14 remain traceability cards only.

Observed implementation: Auth, Problem, Submission and Judge only; no Notification/Contest runtime,
notification database, notification routes, recipient RPC, digest RPC or functional notification frontend exists. Header.tsx already has a static bell/popover saying “No notifications yet”; replace it only through central shell integration.
Auth's private `PublicUserService.ResolvePublicUser` returns public identity, not an email address or directory.
Auth `is_active` is verification/activation; suspension is independent. Submission has instance-local SSE,
purpose-bound tickets and a transactional outbox; it does not supply a cross-service notification bus.
Problem's current publish/hide lifecycle does not implement M1-07 review/decision history or quizzes.

Sources: [code architecture](../../codebase/ARCHITECTURE.md),
[flows](../../codebase/FLOWS.md), [data](../../codebase/DATA.md),
[development/harness](../../codebase/DEVELOPMENT.md), root `AGENTS.md` and
[workflow](../../process/workflow.md). There is no separate Harness Engineering document in this checkout.
Accepted [ADR-0005](../adr/0005-api-and-event-conventions.md),
[ADR-0007](../adr/0007-service-boundaries-and-data-ownership.md),
[ADR-0009](../adr/0009-email-delivery.md),
[ADR-0011](../adr/0011-local-goose-migrations.md) and
[ADR-0014](../adr/0014-contest-reminder-authorization.md) govern this design.
Permanent event documents sometimes describe their earlier Proposed checkpoints; the Accepted ADR headers
and immutable acceptance records govern current status. No historical or accepted document is rewritten.

## Goals / Non-Goals

Stable native ports, database invariants and private contracts must precede parallel feature code. One owner
controls migrations, shared types, generated code and final composition. Notification failure cannot block
Auth, catalog, submit or judging (NFR-A04). No cross-service SQL, content enrichment RPC, mail microservice,
new event schema, public recipient lookup or Contest server is introduced.

F-21, FRD UC-01/UC-04/UC-08 and the M1-10 delivery row determine scope. NFR-R04 requires durable effect
deduplication; P05 targets p95 in-app visibility within 10 seconds; C04 requires two-replica verification.
S01–S03/S08–S09/S12–S13 govern auth/privacy; D05–D09 govern migrations/config/flags/evidence;
O01–O02 govern bounded, sanitized telemetry. See [traceability](verification.md#requirement-coverage).

## Decisions

### Service, layers and foundation

Use a new Go 1.25.8 module `go-judge-system/services/notification`, reusing Gin, GORM/PostgreSQL, Sarama,
shared middleware/config/response and the existing composition/Wire pattern. See [persistence and ports](persistence.md).
Business rules remain in domain/application, transport/storage behind outbound ports. No generic new application
framework. Future `pkg/mailtransport` contains protocol mechanics only; Auth and Notification retain separate
templates, policy, credentials, adapters and delivery ownership.

Foundation candidate is a reviewed/merged checkpoint; published F-READY additionally requires the actual lifecycle receipts in program.md, not directory creation: schema/ports/contracts freeze,
safe disabled composition, real owning-DB invariant tests, synthetic broker/RPC/mail/clock doubles,
identity/error tests and a compile/test command per member slice must pass. [Contributor cards](contributors.md)
define scope. Feature members own vertical slices rather than handler/use-case/repository layers.

### Public API and identity

[shared OpenAPI authority and revision](../contracts/notification/contract-management.md) is the API source of truth: list, unread count, mark one
read, stream-ticket issuance and SSE. No mark-all, mark-unread, delete, preferences or arbitrary-recipient API.
These five operations implement the minimum inbox/read lifecycle and on-site updates; all are NON-BREAKING
new routes. Notification UUIDs are new entity IDs. The new reference.subject projection preserves the existing CloudEvents string subject to avoid JavaScript int64 rounding; it does not redefine the numeric event content_id field.

Use existing `{status, code, msg, data}` responses and `pkg/response` codes. JWT is verified at Envoy;
shared auth middleware reads only trusted gateway-derived identity and logout-all cutoff. An untrusted direct
listener must be unreachable; do not implement an anonymous path trusting caller-supplied `X-User-*`.
Use a platform-reviewed gateway-only HTTP listener/ingress guard (verified proxy identity or equivalent tested private-source enforcement), so a direct untrusted request cannot make trusted claims merely by supplying headers. The middleware alone is not this trust proof; unproven ingress keeps routes gated. All ordinary roles can read only their own items; Moderator/Admin have no inbox ownership override.
Digest visibility additionally requires a verified Moderator/Admin token claim under the unchanged Auth role-refresh policy; no current database-role assertion is implied. Apply the same visibility
predicate to list, count and read. Missing and foreign items both return 404/40400.

Mark-read is monotonic, preserves the first `read_at`, and does not decrement twice. Count is an authoritative
owning-DB query, not an increment/decrement cache; list/count/read return a coherent recipient version and unread_count. Page/limit
follows ADR-0005; order is `created_at DESC, id DESC`. Concurrent inserts can shift pages: frontend deduplicates
by UUID and refreshes after invalidation rather than treating pages as an immutable snapshot.

### Event consumers and durable effects

[Event integration matrix](../contracts/notification/README.md#event-integration) selects exactly three types, not all 14.
Validate actual raw UTF-8 bytes (65,536 maximum), envelope, producer/source/topic, key/subject and selected
payload. Decode declared numeric tokens losslessly; ignore unknown optional numeric/revision values without
coercion. Go adapters retain `json.RawMessage`/exact tokens rather than float64. Reuse permanent schemas;
the Go validator must pass the accepted fixture corpus, including unsupported-first replay.

One Notification-owned transaction records event receipt, effect identity and inbox row or durable reminder
channel obligation. Commit broker offsets only after durable disposition; broker redelivery after commit is
safe. Transient DB failure leaves the offset uncommitted. Unsupported versions have no business/dedup marker.
Malformed supported input gets bounded rejection metadata and no business effect, never raw sensitive values.
No raw payload/body/address is copied to a DLT. Notification produces no new Kafka domain event in M1-10: durable inbox versions are a read-delivery mechanism, not a new fact type. No generic relay or Notification outbox schema is invented. [Recovery](verification.md#test-levels-and-resource-coordination)
distinguishes sanitized quarantine from an unavailable general-purpose raw-message replay tool.

Moderation is immutable fact history: approval, changes requested, rejection and failed pre-check create safe
author notices. A distinct decision is a distinct fact, not a replacement of history; duplicate versions/replay
cannot duplicate it. Same fact with conflicting known fields is quarantined for owner investigation.
No premium title/body, diagnostic, comment or email is rendered/stored in Notification. Frontend follows the
typed reference to Problem's authorized historical detail API (D04); its owning contract remains M1-07 review.

### Moderator digest

At 09:00 Asia/Ho_Chi_Minh, one durable daily batch obtains authoritative Problem-owned waiting counts and an
Auth-owned snapshot of active review-capable recipients. Counts include Pending problem/quiz items, including
claimed but undecided items unless M1-07's reviewed queue contract says otherwise. Never infer authoritative
counts from incomplete event history. ADR-0007 authorizes Notification → Problem counts; this is not a
moderation-detail RPC. Auth Moderator/Admin directory is a NEW coordinated private contract, not an existing API.

Persist the first successful count snapshot: zero closes the daily batch without effects; nonzero freezes counts and the completed paged recipient snapshot, then fans out with daily-date/recipient uniqueness.
Retry a partial batch without duplicating completed users; zero counts create no inbox effects. These are two internally authoritative snapshots with separately recorded observed_at values, not an atomic cross-service snapshot or historical time travel to exactly 09:00. Failed counts
or an incomplete directory never become zero or a partial 'complete' batch. Expired directory snapshots cannot
be silently reopened with a different population. Snapshot recovery needs owning review.

The Orchestrator approves the same-day [09:00,09:15) recovery window and no historical daily catch-up. Owner-specific eligibility/queue and native details still require confirmation. [D10-02](decisions.md) records alternatives
and role/queue-snapshot review. Production digest remains disabled until affected owner contracts and implementation/readiness gates pass. A prior in-progress batch may recover committed rows after cutoff, but starts no new effects.

### Realtime and frontend

The [shared Actor/session policy](authorization.md) is authoritative across REST and SSE. Ticket/session expiry and original-iat revocation bounds replace any interpretation that a new ticket renews authority. Managed replicas remain constrained by ADR-0007 §5.5; local two-replica tests are not deployment approval.

Keep Submission RT-01–RT-17 unchanged. Notification uses its own ticket purpose/key namespace, owner binding,
60-second issue lifetime, 5-minute maximum connection and a 15-second heartbeat. Ticket admission and heartbeat
check the logout cutoff; unavailable revocation storage fails closed. Never log URL tickets. Public stream
route bypasses gateway JWT only because the Notification ticket is its authorization, like the existing pattern.
No ticket/key is shared with Submission. Gateway/header spoof, cross-purpose and revoked-ticket tests are mandatory.

Use durable `recipient_state.version`, incremented in the same transaction as a visible change, plus bounded
per-replica polling of active users (proposed 2 seconds), to fan out metadata-only invalidation. This works
across replicas without Redis Pub/Sub loss or a new Kafka notification event. Poll once per distinct active
user per replica, not once per browser connection. Start/reconnect reads an authoritative snapshot; Last-Event-ID
is not historical replay. Slow subscribers retain the latest pending version; periodic checks repair missed
local wakeups. Snapshot includes filtered unread count; changes carry only version. No content in SSE. Proposed initial caps are 100 connections per replica, three per owner per replica, at most four concurrent revision-read batches and 100 active owners per batch; return safe overload before headers. These are testable local defaults, not managed sizing evidence.

This trades small bounded DB polling for fewer dependencies; C04/P05 must be measured before readiness.
Frontend inbox module owns its new files. One central integration owner edits Header/AppShell, gateway routes
and provider wiring. Use the existing AuthProvider/API client; no localStorage JWT copy or new auth framework.

### Email, reminder authorization and recovery

Separate in-app/email delivery records and grants preserve independent failures. Auth recipient lookup is
background-only, certificate-verified and method-scoped; active/verified/non-suspended accounts only. Expose the new Auth private service on a separate certificate-verified listener/method scope; do not flip existing PublicUserService/ProblemService listeners to TLS and break current clients. Problem/Contest owners provide equivalent scoped new-method ingress. Resolve
again immediately before every otherwise permitted email attempt; keep addresses in memory only.

[Private draft](../contracts/notification/proto/contest/v1/reminder_authorization.proto) represents Accepted ADR-0014 faithfully:
durably allocate attempt/binding/fence before RPC; same-attempt recovery for uncertain responses; only committed
terminal denial/seal proves no future grant. DEFERRED_NO_GRANT can advance only the same bound attempt. Existing
grants retain immutable deadlines after reschedule. One outstanding logical channel slot; no uncertainty reset.
Only email NOT_STARTED/transient non-acceptance or in-app proven no-effect can precede a fresh attempt.
Reject channel/outcome mismatches and stale/out-of-order evidence. Call bounds are 2 seconds each, 5 seconds
total, at most three calls per operation; grants at most 30 seconds and never beyond captured start.

Workers never hold reusable SMTP execution credentials. Candidate implementation uses a bounded trusted
per-attempt subprocess supervised by one controller; its private pipe carries transient address/body/credentials,
never DB credentials. Winning READY → MAY_HAVE_STARTED CAS commits before launch. Only the controller launches;
it attaches cancellation/socket deadlines, kills/reaps stale or timed-out children, and retains occupied capacity
if cleanup cannot be established. Lease expiry cannot start a second possibly running sender. Restart never
launches MAY_HAVE_STARTED; it becomes indeterminate unless durable conclusive evidence resolves it.
This borrows the bounded-supervisor principle, NOT M1-13's unmerged broker helper or implementation scope.

Positive final DATA acceptance remains accepted despite QUIT failure. Lost final DATA reply/crash after handoff
without persisted evidence is INDETERMINATE and cannot auto-resend. Only reliable transient non-acceptance can
retry with a new current grant/claim/address lookup. Proposed initial local limits: two SMTP sessions, three
physical attempts per logical email, capped 1s/5s retry backoff with jitter, and a 5-second send+cleanup budget
shortened by all caller/grant/start bounds. Auth limits are independent and unchanged. Preserve Auth adapter policy with structured DATA evidence plus separate cleanup category; an Auth-owner-reviewed behavior change is required before altering legacy account-email public outcomes, while Notification always respects positive DATA acceptance. Proposed per-attempt automatic RPC recovery is additionally capped at nine total calls across operations/restarts; report exhaustion visibly without resetting execution budgets. Read-only audit recovery remains separately bounded and never grants execution. Managed limits/quota need
owner approval and measurement; these defaults are not provider capacity evidence.

In-app locks delivery/attempt under its fence and commits inbox effect and outcome atomically. Recovery resolves
the primary/in-flight transaction barrier, never guesses from absence or applies SMTP uncertainty to local data.
Commit must be strictly before the minimum grant/start/caller deadline. Fresh DB clock checks, lock/statement
timeouts and conservative commit margin are candidate mechanisms, NOT proof of a hard commit bound. No PostgreSQL
clock check alone proves it. T10/T13 require measured lock/commit/cancellation and stale-sender evidence; if a
safe bound cannot be established, contest channel execution stays disabled and owners escalate feasibility.
No distributed atomicity between Contest L, Notification intent and SMTP is claimed.

### Sequencing without a Contest dependency cycle

Contract/F-READY checkpoint → M1-10 client/state implementation against deterministic doubles → M2-01 server,
scheduler and durable authorization → joint races/security/deadline evidence → separately approved activation.
M2-01 contract/server work can start against the reviewed client contract; it does not wait for full M1-10
production activation. M1-10 inbox/moderation/core can be reviewed with Contest features disabled; missing real
Contest evidence remains explicitly M2-01/M1-10-owned, not 'passed'. This dependency interpretation is explicitly approved, without editing the canonical delivery plan; live cross-service readiness is still required. See [gate matrix](verification.md).

## Risks / Trade-offs

- Broad milestone exceeds one 1–4 day change → seven functional single-owner changes plus a separate SMTP
  refactor prerequisite, now concrete proposals; each still requires Gate 1 and one accountable owner. GOV-01 is explicitly approved for this M1-10 timing only; it waives no staging or archive.
- Physical sender and exclusive commit deadlines are difficult → dedicated controller, conservative admission,
  real fault/clock tests; keep gated if proof fails. No token/lease-only correctness claim.
- Private servers and secure identities do not exist → contract sign-off, typed doubles and explicit server/readiness gates.
- Relay quotas may be shared with Auth → owner-reviewed allocation/reserve and controlled-recipient burst evidence.
- Durable IDs/tombstones need long retention → no automatic purge until replay/retention policy is approved.

## Migration Plan

Future only: allocate Notification-owned database/login and Goose `00001` through reviewed local platform work;
install schema with the dedicated migration runner, runtime checks expected version, never AutoMigrate.
Merge contract/foundation before features; wire flags off. Central owner reconciles route/config/protobuf/module
changes against latest develop and active observability/outbox work. Test Auth behavior before/after transport
extraction, then publish readiness evidence. Roll back code/disable effects without deleting effect history;
never roll down nonempty notification history or replay into a fresh empty dedup database.

Doc impact at Apply: contracts index/OpenAPI/private proto, codebase ARCHITECTURE/FLOWS/DATA/SERVICES/DEVELOPMENT,
service README and owning migration/config docs. Planned `application.md`, `data.md` and `integration-events.md`
are absent; do not invent them as 'updated'. Existing security/deployment docs need owner-reviewed private-listener,
egress and secrets additions at integration. Accepted ADRs, product docs and canonical delivery plan stay immutable.

## Focused review resolutions

M110-R01: F01/F05/F07/F08 now register module checks/CI, approved generation and migration/test harness before
members; F06 provides actual slice probes. I01 assembles already-covered components. Private unapproved wire
contracts gate only affected adapters, not common tooling or native internal DTO/double compilation.

M110-R02/R04: the permanent authorization/persistence contracts specify the single Actor/predicate, inherited
original session_iat/session_exp, existing Auth role-refresh semantics, coherent page/unread/version and first
read_at/current-version retries. Shared tests include role/session switches and stale frontend responses.

M110-R03: digest runs hold a dedicated PostgreSQL session advisory lock for their running lifetime (ADR-0007
§5). Namespace/key includes digest kind/local date; acquire nonblocking, not a session lock on a pooled connection
that can return to another caller. Each batch transaction uses that connection plus a persisted generation.
Lock/connection loss stops admission, cancels outstanding RPC work and prevents further writes; reacquisition
requires a new fenced run. Durability/uniqueness remain necessary even with the advisory lock.

Approved due/recovery is [09:00,09:15) Asia/Ho_Chi_Minh; eligible nonsuspended Moderator/Admin recipients and
Pending plus claimed-undecided counts have exact r2 owning approval. Zero authoritative count closes the day
without notices. Freeze successful count and COMPLETE recipient snapshot; partial directory is not complete.
At cutoff admit no new recipient effect, cancel/roll back uncommitted work and retain unresolved commit recovery.
The approved digest-only policy admits no new effect at/after cutoff, cancels outstanding work and resolves
already-started transactions on the primary. An admitted transaction that commits late in a cancellation/COMMIT
race remains an actual effect; never invent its commit time, delete history or create a replacement after cutoff.
This does not relax Contest/email/ADR0014 deadlines. Durable request/retry/generation evidence remains required.
The shared additive helper and source-only promotion are central; Member3 owns its reviewed BatchStore bridge.
The product direction and exact directory/counts-r2 eligibility/queue/native contracts have owning approval. ADR-0015 is Accepted after independent technical review and explicit human acceptance; ADR-0007 is unchanged. Runtime/source/security acceptance remains separate.

M110-R05: Foundation owns contiguous observed-record partition advancement and native state/response DTOs;
see persistence.md and contracts README. Supported, unsupported and malformed dispositions remain distinct.
No accepted event or ADR protocol was changed. M110-R06: eight actual single-owner proposals, permanent ledger,
52 unchecked leaf tasks and per-child lifecycle replace the unresolved program-only repartition.
