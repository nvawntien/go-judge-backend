# M1-10 contract drafts

The unchanged self-owned Notification REST r1 is **reviewed for Foundation use**, with no implemented public API. External native/Problem candidates remain planning-only. New REST/private RPC surfaces are NON-BREAKING additions; no existing
wire field, judge message, event schema, route, public identity lookup or Accepted ADR is changed.
Read [design](../../notification/design.md), [persistence](../../notification/persistence.md), [decisions](../../notification/decisions.md) and the permanent
[event registry](../events/registry.json).

## REST inventory

[OpenAPI 3.1 draft](../../../../openspec/changes/integrate-notifications-core/contracts/notification.openapi.yaml) defines complete schemas, operation IDs, successful responses,
safe service errors and request examples. [Fourteen case groups](api-cases.json) map positive/negative/authorization
acceptance; these are specifications of future tests, not an executed HTTP test suite.

| Operation ID | Method/path | Purpose / source justification |
|---|---|---|
| listMyNotifications | GET /api/v1/notifications | F-21 on-site inbox, own safe history; page/limit |
| getMyNotificationUnreadCount | GET /api/v1/notifications/unread-count | F-21 unread count |
| markMyNotificationRead | PATCH /api/v1/notifications/{notification_id}/read | Minimal monotonic lifecycle needed for unread count; only `{is_read:true}` |
| issueMyNotificationStreamTicket | POST /api/v1/notifications/events/ticket | Authenticated bootstrap using repository's ticket/SSE pattern |
| streamMyNotificationChanges | GET /events/notifications?ticket=… | F-21 on-site updates, NFR-P05/C04; metadata-only |

A separately marked [Problem moderation-detail REST candidate](../../../../openspec/changes/integrate-notifications-core/contracts/problem-moderation.openapi.yaml) gives Member A an implementation-ready frontend boundary for D04/F-21. Its one GET operation is **M1-07/M1-08-owned**, needs Problem review, and is not Notification server scope. Author ownership, independent staff/track/visibility checks, immutable history, safe 404/403 and reason/comment examples are drafted; no endpoint is claimed implemented.

No caller-selectable recipient. Notification UUID is canonical; malformed path UUID is 400/40002, invalid
read body 400/40001, malformed/unknown/repeated pagination/query 400/40000. All non-stream routes require
gateway-verified JWT identity, supported role and logout-all cutoff validation. No staff ownership override.
Foreign/missing/invisible row returns the same 404/40400. Wrong role is 403/40300; no/invalid/expired credential
is 401/40100–40102; capacity is 429/42900; temporary dependency failure 503/50300, unexpected failure 500/50000.
Do not reuse legacy `50001`, whose existing mapping is HTTP 400. Gateway errors can be empty/non-JSON;
frontend uses HTTP status first and safely handles missing/unknown business code.

All service responses set private/no-store caching, including tickets. Request correlation follows ADR-0005;
it is not identity. Strict body allowlist rejects user_id, addresses and arbitrary text. Empty GET/ticket bodies
only; list/query keys are only page/limit. No automatic read on list or connection. Repeated concurrent read
preserves the original first read timestamp but returns CURRENT coherent version/unread_count; intervening mutations may advance that version. Version is exact decimal text; a `reference.subject` keeps the existing
CloudEvents string subject, not a retyped numeric event content_id. Frontend must not convert it to Number.
Render controlled templates, never HTML from a broker value. Moderation detail availability does not undo the
inbox row; show a safe unavailable state and retry the authenticated Problem request, without cached comments.

Notification SSE uses a distinct purpose/key namespace, exact owner binding and bounds in design.md. Reject
tampered, wrong-purpose, expired or revoked tickets; reject nonmatching nonempty Origin. Absent Origin is
allowed subject to authentication. After headers, cancellation/revocation/write failure closes and releases
the subscription. Heartbeats carry no business data. Last-Event-ID never authorizes replay or another owner.
No raw ticket/query URL in logs/APM. Existing Submission streaming semantics stay untouched.

## Private RPC inventory and common rules

Draft native protobuf sources are under [proto](../../../../docs/architecture/contracts/notification/proto); no runtime generation occurs. All methods require
certificate-verified encrypted transport, scoped authenticated Notification service identity and per-method
authorization, with no gateway/public route. Existing plaintext/internal-network gRPC is NOT sufficient. New Auth methods use a separate secure listener so existing PublicUserService clients remain compatible; never silently require TLS on their current endpoint. Prefer verified client certificate URI SAN scoped to Notification, with platform-reviewed trust/rotation and no X-User metadata as service identity.
Missing/invalid identity => Unauthenticated; authenticated wrong service => PermissionDenied; neither proves
no remote commit. Correlation uses approved x-request-id provenance, never grants authorization.

UUIDs are validated canonical strings, timestamps native `google.protobuf.Timestamp`, revisions/counts native
int64 and bounded positive/nonnegative values; no floating-point IDs or opaque JSON payload. Enum zero/unknown
is rejected for execution/outcome requests; unknown response decisions fail closed and trigger same-ID recovery,
not definitive denial. Field numbers are stable drafts; removal reserves numbers/names before implementation.
Protobuf/ProtoJSON field/enum/int64 encoding is independent of REST snake_case/decimal-text projection.

| Native service/method | Callee / runtime owner | Caller, semantics, deadline and safe retry |
|---|---|---|
| NotificationRecipientService.GetEmailRecipient | Auth, coordinated M1-10 Auth owner | One UUID lookup, active/verified (=is_active)/not suspended; eligible address only or indistinguishable missing/ineligible. 2s/call, max 3 calls/5s total and delivery cutoff. Query retry safe; lookup timeout defers, never permanent ineligibility |
| ModeratorDirectoryService.ListDigestRecipients | Auth, exact directory-r2 owner/security approval recorded | 100-ID pages, active Moderator/Admin UUIDs only. Stable request UUID creates/retrieves an immutable snapshot during due batch; snapshot/page tokens bound to caller/due_at. 2s/call, 3 calls/5s per operation, shared daily cutoff and finite batch budget. No names/addresses. Same request/page idempotent; no silent population replacement |
| ReviewDigestService.GetWaitingReviewCounts | Problem / M1-07 with quiz coverage M1-08 | Approved background count-only dependency. Stable daily request UUID recovers same snapshot of nondeleted Pending problem/quiz items, including claimed-undecided by the approved owner queue definition. 2s/call, max 3/5s operation. Unavailable differs from zero. No details, author identity or content |
| ReminderAuthorizationService.AuthorizeReminderAttempt | Contest / M2-01 | Complete immutable binding, per-attempt serializable evidence. At most 2s/call, 3 calls/5s operation, max 30s grant bounded by captured start; no new obsolete grant |
| ReminderAuthorizationService.ResolveReminderAttempt | Contest / M2-01 | OBSERVE cannot prove absence final; SEAL_NO_GRANT serializes with Authorize. Same binding/ID, same bounds. Lost response remains uncertain; no replacement until terminal seal/denial or legal predecessor outcome |
| ReminderAuthorizationService.RecordReminderAttemptOutcome | Contest / M2-01 | Only after durable local outcome. Same evidence idempotent; conflicting/channel-invalid evidence rejected without opening retry. Same bounds; bounded read-only reporting after expiry is allowed, never send permission |

An eligible address must be one validated mailbox with no CR/LF/display-name injection; invalid authoritative data fails closed without echoing it. Proposed directory capacity is at most 100 pages of 100 IDs per daily batch; exhaustion is a visible capacity failure, not a falsely complete partial batch. Automatic recovery is additionally capped at nine RPC calls per attempt across restarts, within the smaller operation/deadline limits; separately bounded audit/report recovery never grants execution.

Counts are <=2^53−1 for exact browser display; higher/unrepresentable counts are an explicit OutOfRange capacity
failure, never rounded. Snapshot due_at must be the expected local 09:00 UTC instant, not caller-controlled queue
filters. First successful count snapshot persists until batch recovery deadline; directory pages must all belong
to the same snapshot. `FailedPrecondition(snapshot_expired)` closes/defer the batch under approved policy, not a
fresh silently changed recipient set. Empty complete directory is successful zero recipients, not an RPC error.

Application errors: InvalidArgument for malformed identifiers/ranges/bindings; FailedPrecondition for changed
binding/channel-outcome mismatch/expired directory; ResourceExhausted for bounded server admission;
Unavailable/DeadlineExceeded/Aborted for temporary uncertainty. No raw DB/SMTP/private address in messages.
For Contest, ANY RPC error remains uncertain unless an authoritative committed response recovers the decision.
Grant absence, UNKNOWN, stale deferral, database rollback message or permission error is not no-grant proof.

Decision responses carry complete binding, monotonic decision_revision, observed_at and bounded category.
GRANTED alone has immutable authorization_id/authorized_at/starts_at/not_after. DENIED_INELIGIBLE and
CLOSED_NO_GRANT are immutable terminal no-grant certificates; DEFERRED_NO_GRANT is nonterminal only through
its assessment revision. Notification persists evidence under its current fence before execution/replacement.
Changing predecessor/fence/channel requires a new attempt only after the prior attempt is conclusively closed.

Email outcomes: NOT_STARTED, TRANSIENT_NOT_ACCEPTED, PERMANENT_NOT_ACCEPTED, RELAY_ACCEPTED, INDETERMINATE.
In-app outcomes: NOT_STARTED, EFFECT_COMMITTED, EFFECT_NOT_COMMITTED. Any cross-channel combination fails
without state mutation. In-app RECOVERING is local nonterminal state, not an SMTP terminal uncertainty.
See Accepted ADR-0014 for linearization, stale-worker/response recovery and exclusive deadline requirements;
native drafts do not weaken them or implement the Contest server.

Auth/Problem methods can be drafted within M1-10, but their server/native/security reviews are coordinated gates.
Contest's three server methods remain wholly M2-01-owned. Problem historical moderation detail endpoint remains
M1-07-owned; frontend needs content kind/subject/review/decision and current authorization. The cross-owner REST candidate above is not declared implemented or approved and no Notification→Problem detail RPC is added. If that owner contract is unavailable,
the UI can show a safe reference/unavailable state; actual reason/comment acceptance stays explicitly blocked.

## Event integration

For every row use M1-06's immutable schema, envelope and registry, not a copied event definition. All keys are
exact UTF-8 CloudEvents subject. Content-review types share their approved cohort/representation lane; no
full-type-derived independent lane. M1-13 owns publication lane/runtime, Notification consumer effects here.

| Selected type | Source / topic / key | Recipient, effect and ordering |
|---|---|---|
| astracode.problem.pre-check-completed.v1 | astracode/problem-service / astracode.problem.events / content subject | failed only → payload user_id; unique `(source,id,user,in_app)` effect; review/content reference, no diagnostics. passed/system_error cause no author notice. M1-07/M1-08 producer |
| astracode.problem.moderation-decided.v1 | astracode/problem-service / astracode.problem.events / content subject | payload user_id; approval/changes_requested/rejected → one in-app fact effect, controlled rejection category; preserve review/decision IDs and historical order-independence. M1-07/M1-08 producer |
| astracode.contest.starting-soon.v1 | astracode/contest-service / astracode.contest.events / contest UUID | payload user_id; independent in_app/email logical deliveries, keyed contest/revision/user/same 30-minute kind/channel. Normal/catch-up share identity. M2-01 producer; execution only after own grant |

All other 11 types (content-submitted, review-pending, quiz-answered, judged, contest registered/standings-finalized/
finished, node-completed, Auth registered/verified/entitlement-changed) are intentionally unselected. They create
no notification or dedup marker; other consumers retain ownership. Unknown types/versions skip safely before
supported payload identity rules; malformed envelope/raw oversize is rejected before effects.

Validate source/type allowlist, producer topic, aggregate key/subject/data consistency, canonical known request
correlation and raw UTF-8 size including whitespace/escaping/multibyte content. Consumer optional fields remain
compatible. Declared numeric identities/revisions are parsed exactly, not UUID/time/arrival order or Number.
Durable dedup excludes type/publication ID and survives selected-version switches. Redelivery after transaction
commit/before Kafka offset commit returns the existing effect. Known duplicate alias cannot create a reminder
under a new fact ID. An incompatible alias/binding is visible conflict, never permission to send.

Rejected supported messages have no business effects; store sanitized broker location/hash/category only, then
ack the rejection after that diagnostic disposition commits. DB failure retries without offset advance.
DLT/replay policy must preserve privacy and owner-controlled repair; no raw unsafe payload persistence or generic
SMTP resend tool is authorized. Replay and restart preserve read/delivery/uncertainty evidence and deadlines.

Reusable commands, locked dependencies and descriptor-only syntax verification are in the
[check responsibilities](checks/README.md). Use `validate-contracts.py` and `validate-lifecycle.py` for permanent
verification. `validate-proposal.py` intentionally guards only this 0/52 Propose snapshot and must never enter
implementation CI. Descriptor syntax checks generate no Go code. The [REST registry](rest-contracts.json) and
[controlled publication policy](contract-management.md) resolve active/archived owners and final canonical promotion.

Auth private methods also need independently bounded admission/query timeouts and Auth-owned role/active indexes/snapshot migrations; a separate listener alone does not prove isolation. T12/T13 test directory/email lookup bursts against reserved Auth core capacity. Frontend clears owned item/cache/ticket state on logout or user switch, and never converts API unavailability into a false empty inbox.

## Focused shared contracts

The permanent [Actor/session policy](../../notification/authorization.md) governs all five Notification
operations. List returns unread_count with page/total/version from one filtered snapshot. Read retries preserve
first read_at but return CURRENT coherent version/unread_count; frontend rejects stale versions and previous
credential-scope replies. Original JWT session_iat/session_exp, not ticket issuance time, bound all authority.
The proposed X-Token-Exp verified gateway mapping is NON-BREAKING and Foundation/platform-reviewed, not a header
trusted from callers or an Auth role-policy redesign.

Native contracts are split into FOUR files: eligible-email service, Proposed moderator-directory service,
Problem counts and Contest authorization. Six RPC methods remain. Pinned generation/check targets are a
Foundation deliverable; each explicit approved contract set is generated there or at B04/D01/E01 before any
wire adapter. No first meaningful client generation waits for integration. Pending sets compile only internal
ports/doubles, never invented protobuf. See contract-sets.json for separate ownership/gates.

Authorize and Resolve return ReminderAttemptState. It contains the full echoed ReminderDecision and any
committed ReminderOutcomeEvidence; report returns that same state. A report stores complete binding/grant,
channel/outcome/evidence UUID, Notification recorded_at, Contest committed_at and positive outcome_revision.
The response is immutable/idempotent for identical evidence. Changed binding/grant/evidence/outcome/channel is
FailedPrecondition with no mutation or retry permission. Lost/uncertain responses recover the SAME attempt/evidence.
Missing outcome, UNKNOWN or an older assessment is not proof no report can commit. Persist only consistent
higher decision/outcome evidence under the current fence, compare their revisions separately, and fail closed
on conflicting terminal history. Resolve recovers outcome after expiry as audit evidence, never new authority.

For digest runs the dedicated session advisory lock and daily unique recipients are both required. A failed or
partial directory cannot become a complete empty population. Original source snapshots/requests remain stable
across response loss; cutoff/recovery product direction is explicitly approved in decision-record.md; owner-specific eligibility/queue semantics and ADR-0015 acceptance remain pending.

## Foundation generation recipe

F05 provides `make generate-notification-contracts CONTRACT_SET=<approved-set>` and a regeneration-diff CI check.
Contract-sets.json records the proposed toolchain: Go1.25.8, local descriptor compiler 36.1 candidate,
protoc-gen-go1.36.11, protoc-gen-go-grpc1.6.2, Wire0.7.0. Existing Auth generated headers record compiler7.35.1;
this differs from the local syntax-check compiler and is not silently treated as reproduced output. F05 must
review/pin exact compiler source/checksum and plugin versions, then verify generation/compile before publication.
No latest-version installs or unrelated proto/Wire regeneration. No generator installation/runtime output now.

After a selected draft is owner-approved and placed at its actual proto path, the scoped future command is:

```sh
# Future F05/B04/D01/E01 only; example generates the approved eligible-email set, not every proto.
protoc -I . --go_out=. --go_opt=module=go-judge-system --go-grpc_out=. --go-grpc_opt=module=go-judge-system proto/auth/v1/notification_recipient.proto
```

B04 owns the separately approved directory/count sets, D01 the email set, E01 the Contest set; the central
approved-generation owner coordinates their distinct files. A/C and moderation-fact probes import shared
native ports/testkit and require no unavailable external generated client. Integration only assembles already
reviewed generated artifacts. No unapproved native schema is invented to satisfy compilation.


## Approved digest native handoff

Only directory-r2/counts-r2 are promoted; original draft files were moved, not copied. Their approved SHA256
values remain6e7ba2f37e40c150c4ebed91557930c37084c30c87737e7b8b59f7d141274257 and
f8d4cc0a3f57b592eac6b7859bbfa93117c5c8861dfa45dae628dd6d0f7a3d8e. Frozen source comments
record the earlier planning/review state; the authoritative current status is contract-sets.json and its actual
owner/ADR/generation receipts. No approved source bytes were silently edited to relabel those comments.
Independent ChatGPT technical ADR review and explicit Orchestrator human acceptance are separately recorded
in ADR0015. Platform approval is contract design, not certificate/network/runtime readiness.

Pinned generation --set digest-directory/digest-counts and --check both passed; Go1.25.8 pkg/pb race/vet and
in-memory generated-client wire probes passed. Stubs are not server implementations. B04 uses the exact
source/client checkpoint after its own Apply authorization; never merge the entire candidate branch or
import its unpromoted SQL/R10 inheritance. Counts/directory adapters retain actual observed_at in a private
evidence type and enforce the approved request/snapshot/expiry/budget semantics. No real remote service is
required for client/double work; server security/capacity and joint acceptance remain independently gated.
