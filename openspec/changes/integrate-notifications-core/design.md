## Context

Implement the integration vertical slice against the reviewed Foundation and permanent contracts.

Reviewed packet edc70e5 is the historical program proposal; this child is now concrete and exclusively owns NC-01, NC-06, NC-09. Read the permanent [supported architecture](../../../docs/architecture/notification/design.md), [shared actor policy](../../../docs/architecture/notification/authorization.md), [persistence/native contracts](../../../docs/architecture/notification/persistence.md) and [program ledger](../../../docs/architecture/notification/program.md).

## Goals / Non-Goals

Accountable role: Central integration owner. Prerequisites: inbox, moderation, realtime, email, reminder. One owner updates this child tasks/progress; shared hotspots require Foundation/central coordination. No named members, new event schemas, owner database access, Contest server, deployment or email activation.

## Decisions

### Bounded early I02 — Auth moderator directory source

The Orchestrator acting as accountable Auth owner explicitly authorizes early source implementation only
([actual scope record](https://github.com/nvawntien/astracode/pull/112#issuecomment-7540161525)). Reuse exact
directory-r2 SHA2566e7ba2f37e40c150c4ebed91557930c37084c30c87737e7b8b59f7d141274257, Accepted ADR0015 and
already generated a6f50dc native bytes. No new generation, public RPC mutation, listener registration or
full Integration Apply. I02 remains unchecked. Existing Auth assignments were inspected before source edits.

The new application port/use case in services/auth/internal/application/usecase/directory owns validation,
exclusive09:15 expiry, max100-ID pages/10000 IDs, request/caller/due/page-size binding, HMAC continuation
tokens and fixed-label telemetry. Inject a stable >=32byte token-signing key, authoritative clock and bounded
admission count (constructor permits1–16; proposed deployment setting2, not measured capacity). First-page
retry recovers the same snapshot; later pages cannot create missing evidence. Changed page size is a binding
failure. Expired request identities cannot create replacement populations. Storage outages never mean empty.

The dormant Auth GORM store uses only auth_db. A dedicated transaction advisory lock serializes snapshot
creation and retained/daily capacity checks. READ COMMITTED ensures a waiter sees the previous writer after
acquiring that lock; one ordered users query captures eligibility plus observation time from a single statement
snapshot. Eligibility is is_active IS TRUE, is_suspended IS FALSE, role Moderator/Admin; NULL/unknown roles
fail closed. LIMIT10001 detects overflow rather than falsely completing10000 recipients. Complete UUID-only
membership commits atomically with request/snapshot metadata; retries after uncertain COMMIT recover that row.
SQL logging is disabled for this adapter session, and application/RPC errors retain no private SQL cause.

Candidate [Auth migration](contracts/auth-directory/00002_moderator_snapshots.candidate.sql) remains OUTSIDE
services/auth/migrations. It freezes the entire ordered unique UUID array, forbids UPDATE/DELETE, retains
request tombstones and provides capacity indexing. Constructor-enforced caps permit1–16 snapshots/day and
at most4096 retained snapshots; proposed review settings4/day and1024 retained. Exhaustion returns
RESOURCE_EXHAUSTED. No eviction or cleanup worker is implemented; eventual UUID-population minimization and
retained-request policy require owning review without reusing expired request identities.

Before promotion: independently review SQL constraints/concurrency/recovery, allocate the next actual Auth
Goose version, update Auth expected version/catalog and exact SELECT/INSERT-only runtime grants, approve a
dedicated bounded private-query pool and indexes/capacity evidence, then authorize source-pinned real SQL
acceptance separately. Frozen Auth00001 and Notification00001/00002 remain untouched. No runtime DDL.

The private generated-interface handler requires verified TLS>=1.2 chains and an exact configured SPIFFE
URI; caller metadata/CN or missing/unverified identity provides no authority. Wrong workload is denied before
the use case. It is deliberately not registered on PublicUserService or any listener. Actual private listener,
certificate/identity provisioning, network policy, reserved Auth core capacity and security acceptance remain
Platform/owning gates. Source-level conformance tests use deterministic TLS contexts, not real certificate or
managed security evidence. Candidate SQLmock tests are query/transaction regressions, not PostgreSQL proof.

### DIR-R01 and candidate owning-SQL acceptance

DIR-R01 source6a3ec0c6 enforces recipientCount<=100*effectivePageSize in application, pre-insert persistence,
recovered snapshots and candidate CHECK. Zero still means100. Oversized snapshots return capacity failure
before INSERT/COMMIT, never silent page-size change or truncation. Hosted6a3ec0c6 CI passed21checks/3conditional
skips. Unit/query tests cover100/101 at size1,5000/5001 at size50, default10000, replay/token identity and
malformed recovered populations. This is not real PostgreSQL constraint or concurrency acceptance.

The candidate now durably binds a SHA256 signing-authority identity to each immutable request. Runtime receives
the same >=32byte signing secret across restart/replicas; raw secret never enters SQL/telemetry. A changed
authority rejects an existing request rather than silently issuing different replay tokens. No native field
or approved contract byte changes. Key provisioning/rotation remains an Auth/security deployment decision.

Candidate minimization permits only the table-owning security-definer function to erase expired UUID arrays,
in bounded batches1–1000, while preserving immutable request/snapshot/bindings, recipient count and expiry.
PUBLIC/runtime cannot execute it or acquire its maintenance role; a custom session setting grants nothing.
The disposable grants file supplies a NOLOGIN maintenance role only for testing. No maintenance job or real
identity is activated. Permanent minimal request tombstones still count against the retained cap; cap exhaustion
fails closed. The proposed4/day and1024retained policy, future rotation/retention availability and real grants
need explicit Auth-owner review; no header deletion/reuse is silently introduced.

Five real tests in services/auth/internal/adapter/outbound/persistence/postgres/moderator_directory_live_test.go
exercise population/eligibility/SQL CHECKs, concurrent same-request creation, actual committed row with a lost
COMMIT-response shim and primary recovery, privilege/immutable/minimization boundaries, expiry/capacity/signing,
and canceled advisory-lock waits/catalog. They compile ordinarily but SKIP without separate resource authority.
The enrolled invocation rejects SKIP/missing PASS and runs all five actual groups, never Foundation fallback.
The constructor fixes DB clock expressions; only same-package fixture code substitutes a fixed SQL instant,
allowing9:00 cases at any time. No request/config/GUC override exists. These tests prove real transactions under
controlled clock conditions, not physical deadline, browser, real mTLS or managed core-capacity readiness.

Use the EXISTING supervisor via `make test-notification-db SLICE=auth-directory-candidate`, only after an actual
source-pinned Auth-candidate grant. Both NOTIFICATION_FIXTURE_ALLOW and AUTH_DIRECTORY_FIXTURE_ALLOW must be1;
NOTIFICATION_RESOURCE_AUTH_REF and AUTH_DIRECTORY_RESOURCE_AUTH_REF must name that exact grant. This preparation
does NOT supply it and cannot consume another candidate's grant. The supervisor stages exact Auth00001 plus
candidate00002 only into a temporary migration directory and isolated auth_db. Active migrations stay unchanged.
One local already-present PostgreSQL15.6 container/1CPU/512MiB RAM+swap/256MiB tmpfs,300s total including compile
and30s cleanup reserve, existing exclusive lock, source/SQL/grant/image hashes, no remote DB/pull/build/retry.
Independently verify container/socket/lock cleanup and preserve diagnostics; no shared-host execution during M0-14.
Auth enrollment is a minimal additive diff against this Integration branch's inherited supervisor; member
supervisor variants were inspected and not overwritten. Accepted47c4d154 Runner is reused verbatim; accepted
C06 wrapper/source in Foundation and member branches remain untouched. Future adoption must preserve each
owner's existing selectors and may not restore a complete shared file over legitimate owner changes.

Before actual promotion, allocate/recheck the next Auth Goose version and reviewed catalog/fingerprints,
function/table owner equality, exact SELECT(id,role,is_active,is_suspended)/snapshot SELECT+INSERT grants,
maintenance EXECUTE separation and startup compatibility. Dedicated private pool2 is demonstrated by fixture
construction only; production reserved capacity and secure listener remain unproven and inactive.

### Remaining Auth-email and Contest owner decisions

Auth-owner business semantics and bounded early source are now explicitly Orchestrator-approved for exact
candidate c436abbb023f16b4ebeb3585c68fb4cb9dccf76766fc52a3980d0818741f2847 at
`docs/architecture/contracts/notification/proto/auth/v1/notification_recipient.proto`. Source67bbdcc5 adds only
new Auth domain/emailrecipient, usecase/recipient, outbound/email_recipient port and owning postgres reader/tests.
Canonical nonzero UUID; existing IsActive activation plus explicit non-suspension; missing/inactive/suspended
indistinguishable; strict single mailbox validation without stored-value normalization; fail-closed errors,
2s context bound and2concurrent dormant admissions. Existing verification and approved provisioning both use
Activate(); no new verification field, role policy or public Auth behavior. The new reader is one SELECT,
conditionally projects eligible mailbox and silences its own SQL logger, not the public logger or pool.

Platform/security approval is STILL pending: certificate-verified Notification-only method ACL, identity/error
mapping, aggregate private-pool isolation and actual capacity evidence. Neither source tests nor Auth business
approval establish those controls. No native promotion/generation, generated-interface adapter, listener,
certificate provisioning or active pool change is authorized. Actual Auth owning SQL and runtime acceptance
remain separate; deterministic SQLmock tests are not live conformance. This bounded source exception does
not grant full Integration or D01–D06 Apply; delivery still requires Foundation and actual SMTP Archived.

Contest candidate5c1cf02c806223102bd6d774dd823e2dfb3f2e5e50f8e6aa4523f3c40e1dc453 and PR110 comment7524083371
still need actual Contest/Notification/Platform-security decisions on full bindings, durable no-grant revisions,
grant/deadline/Resolve/report semantics and capacity. ADR0014 remains authoritative. No Contest server source,
unapproved generation, physical execution or joint runtime evidence is included in this I02 prerequisite.

**I01 — Assemble reviewed features without deferring Foundation tooling.** Own `container/providers; cmd/server; config`. Acceptance: Module CI/migration/harness and necessary generated clients already exist in Foundation/approved child tasks; only assembly/shared compatibility reconciliation here.

**I02 — Implement reviewed Auth private servers under Auth ownership review.** Own `Auth eligible-email/directory inbound adapters and owning approved migrations`. Acceptance: Separate secure method-scoped listener, original public RPC unchanged, complete snapshot/eligibility/privacy/isolated-capacity tests; generated schema already approved.

**I03 — Register public routes and shared frontend shell centrally.** Own `envoy/routes and gateway config; Header/AppShell; shared API glue`. Acceptance: Trusted exp provenance/route parity; unified Actor for all surfaces, no direct-header bypass; private methods never gateway exposed.

**I04 — Run owned-stack and replica/session integration acceptance.** Own `approved integration fixtures/evidence`. Acceptance: SQL/Kafka/SMTP/Auth/Frontend concurrency/recovery cases; no source server readiness inferred; managed single-replica ADR constraint retained.

**I05 — Coordinate joint remote and managed-readiness evidence.** Own `cross-owner gate ledger only`. Acceptance: M1-07/08, M1-13, M2-01 and platform evidence scoped by capability; unproven channels remain off, no circular demand for full M2-01 before client work.

**I06 — Prepare runbooks, contract publication and per-child evidence mapping.** Own `permanent program/contract index/codebase docs; own progress`. Approved pre-merge accounting: actual integrated API/draft/example/authorization checks, reviewed revision/hash and prepared publication/runbook/index changes with complete scenario mapping. Canonical publication executes only after actual Staged acceptance and before archive. Preserve accepted event/ADR bytes and canonical delivery plan; timing is explicitly Orchestrator-approved below.

**I07 — Complete pre-merge integration evidence and Gate 2 packet.** Own `integration verification/review packet and own task evidence`. Approved pre-merge accounting: I01–I06 actual acceptance, genuine independent technical implementation PASS, required exact-source tests/current-head CI and review/staging/rollback/publication/archive plans. Formal human Gate2 and actual merge/staging/publication/archive/postmerge receipts remain mandatory later lifecycle gates; no fabricated future receipt. Actual bounded Orchestrator timing acceptance is recorded below; no Apply is implied.

No duplicate authorization or offset implementation; reuse Foundation ports/policy/frontier. Approved native generation happens in Foundation tooling or the first affected child adapter task after exact owner review, never first at final integration. Unapproved wire adapters stay blocked, deterministic ports/doubles enable unaffected work.

## Risks / Trade-offs

Remote/security approval and resource windows may delay affected adapters/activation. Do not invent wire fields, interpret skipped tests as evidence or claim live server readiness from doubles. Scope is 5–15 session tasks and one owner; split again before Apply if its actual work exceeds the workflow size.

## Migration Plan

Future only: additive owning Goose versions centrally allocated, flags off and no runtime DDL. Reuse the merged Foundation harness and contract manifest; do not renumber its initial migration or edit another slice files.

## Lifecycle and gates

Own independent Gate 1 before Apply, independent cross-tool/human Gate 2 and exact-head checks before merge to develop. Merge alone is not completion. Normal approved staging validation, explicit official archive authorization and postmerge CI remain required; managed activation has separate owner gates. GOV-01 explicitly approves M1-10 joint staged-evidence/dependency timing; it waives no staging, review, CI, external evidence, archive or activation requirement. See [per-child lifecycle](../../../docs/architecture/notification/program.md#lifecycle-and-governance). No merge/staging/archive is authorized in this checkpoint.

## Shared REST contract ownership

This change owns the sole evolving Notification REST draft in contracts/notification.openapi.yaml and the explicitly cross-owner Problem candidate in contracts/problem-moderation.openapi.yaml. A/C propose owned-operation edits through the central contract owner with reason, compatibility, affected operation IDs/contributors, examples/tests and reviewed revision/hash. Only after actual integrated Staged acceptance and before archive, verify actual behavior and promote the finalized Notification draft by move to docs/architecture/contracts/openapi/notification.yaml, update registry/index/manifests/references and record acceptance; retain no competing editable draft. Problem canonical publication needs M1-07/M1-08 owner approval. See the permanent contract-management policy.


## Member-facing shared integration boundaries

### Final sprint frontend configuration

Under the final sprint Codex3 frontend assignment, the existing runtime accepts the
NON-BREAKING build-time `NEXT_PUBLIC_NOTIFICATIONS_ENABLED=true` setting as its default
when no `enabled` prop is supplied. Explicit false still disables all Notification work;
omission or any other setting remains off. Header and Inbox keep the existing shared
controller and credential source. Pagination pending state belongs to its captured
scope; a validated realtime frame restores the consecutive reconnect retry budget.
This adds no backend registration, migration, gateway contract or deployment activation.
Codex1 coordinates PR112 integration and Codex2 supplies frontend image-build configuration.

These are central I03/I04 boundaries. The Orchestrator separately authorized early source Apply only for
the shared Auth credential prerequisite of I03, including its bounded browser mechanism
([actual authorization](https://github.com/nvawntien/astracode/pull/95#issuecomment-7513291278)).
The rest of Integration Apply remains gated. RESTr1, schema2, migrations, shared Go ports and task IDs remain frozen.

### A04 credential scope and canRetry

Inspected source: AuthProvider owns operation identity/retirement and HttpOnly session reconciliation;
lib/api.ts owns cookie-write serialization, sessionVersion and the existing canRetry callback. The early
I03 implementation adds useAuth().notificationCredentials, backed by that same lifecycle. A mounted flag,
user UUID or AbortController alone is insufficient. Central I03 owns this adapter and its Auth regression tests;
Member4 owns only feature-local UI against this injected, synchronous interface:

```ts
interface NotificationCredentialSource {
  capture(): object | null;
  isCurrent(scope: object): boolean;
  subscribe(onChange: () => void): () => void;
}
```

The object is an opaque reference-equality key, not a JWT, credential, authority grant, timestamp or
serialized version. It contains no publicly readable claims and must not be persisted or logged. Capture
returns one stable object only while the existing AuthProvider owner/user/role is reconciled and its
credential generation is current; otherwise null. isCurrent reads live ownership/generation synchronously,
not a captured React render, and also rejects null/foreign/retired objects and unmounted providers.

Retire the old object and notify subscribers before dispatching any app-controlled login/logout or token
refresh that may change cookies, and on owner/role invalidation/unmount. Keep capture null during uncertainty;
publish a new object only after existing Auth reconciliation establishes the current identity. A failed or
uncertain cookie operation never revives an old object; recovery creates a fresh one. Ordinary profile edits
that do not alter identity/role/credential authority need not rotate it. No JWT decoding, per-Notification
role RPC, session extension or change to Accepted ADR0007 refresh-role policy is introduced.

The approved bounded browser mechanism uses one lib-api-owned non-secret random epoch/phase marker in
same-origin storage and a Web Lock shared by cooperating app cookie writers. Initialization/recovery also
acquires that lock; a crashed writer's hint never causes replay of its lost action. capture/isCurrent reread
the marker synchronously, before delayed storage events. Storage changes, blur/pagehide, visibility loss,
and focus/pageshow revalidation retire the old scope; a successful current /me response and committed Auth
render are required to publish a fresh one. Old render facades cannot capture a later session's scope.
Logout-all/password revocation paths participate in the same boundary; ordinary Auth retry remains outside
the writer lock, preventing nested refresh deadlock. Locally detected missing Web Locks,
inaccessible/malformed storage, pending writes, unsupported roles or unavailable identity evidence fail
closed for that tab's Notification source. This is not a global health assertion about other tabs.
No personal identifier, credential or token is stored in the marker.

App-controlled login, logout, refresh, logout-all, password change/reset and membership checkout require
the existing exclusive COOKIE_LOCK. Before dispatch the writer must publish and verify its own fresh
changing nonce inside the lock. A queued intent also retires old scopes early. Without coordination,
reject the change before network I/O and never fall back to an unlocked request. Read-only reconciliation
can still query /me. A blocked logout cannot report success. An administrator's role assignment does
not issue cookies. Preserve existing token role and cutoff semantics, and retire on observed role changes.

If settlement fails after dispatch, leave the changing marker in place. A cooperating reader must retire
on observing it, even before delivery of storage events. Recover under the same lock, then obtain a fresh
/me response. Never replay a lost mutation or issue authority from a marker.

This is a conditional same-origin app-tab boundary, not proof of universal cookie-change detection.
Truly unannounced HttpOnly replacement outside this coordination boundary is unobservable to frontend code;
fresh lifecycle /me reconciliation covers observed return-to-page events, not an unnoticed replacement in
an already active page. A stronger server-attested binding would need separate review. Deterministic tests
exercise two API realms and simulated browser events; actual browser/staged acceptance remains separate.

Member4 captures immediately before each feature request and opts in with
credentialScope: () => source.isCurrent(captured), plus signal. A plain canRetry callback or an external
isCurrent check followed by ordinary fetch does NOT protect dispatch, particularly mutations. The shared
API acquires the existing exclusive COOKIE_LOCK, revalidates the originating scope AND API epoch inside
the lock immediately before fetch, and retains it until response headers (or awaited fetch cancellation).
Cooperating credential writers therefore cannot change cookies between admission and credential attachment.
Response-body reading happens after releasing the lock; check isCurrent before applying success OR error.
An admitted server mutation is not rolled back by discarding its response or aborting the client.

Scoped requests have one 10-second bound over lock wait, fetch, refresh and body read; an earlier caller
cancellation wins. The AbortSignal cancels queued admission and native fetch, and listeners/timers are
cleaned up on return. Holding a lock ends only when the admitted fetch resolves at headers or rejects,
not by abandoning an active fetch promise. This bound is an implementation review baseline, not server-side
rollback or a physical server-transaction deadline. Scoped Auth operations are rejected to avoid nesting
cookie-write locks; unrelated non-opt-in APIs retain their existing behavior.

After a scoped401 the dispatch lock has already been released. Refresh must acquire the same lock anew,
revalidate the originating scope/epoch and existing operation/retry predicate at admission, THEN intentionally
retire it and perform its own bounded cookie write without recursively acquiring the lock. A queued foreign
transition invalidates that admission even when tab-local sessionVersion is unchanged. No obsolete request
may refresh a replacement session. Refresh retirement makes the originating Notification guard false;
a new-scope UI load after Auth reconciliation replaces it rather than replaying under changed credentials.
No feature-local retry loop is needed. canRetry remains available as an additional operation-ownership guard.
Subscribe immediately clears rows/count/page/version watermarks, closes streams/tickets and invalidates
old business work through the Core-owned credentialInvalidation option below. Hard caller/lifetime abort
remains separate; cleanup unsubscribes. Scope/version watermarks use reference identity plus owner/role, never object stringification.

Required deterministic cases: same-scope success/retry; invalidation before dispatch, during401 refresh,
after refresh before replay, and between response/body read and state commit; same-user new credential;
logout/login to another user; role change; failed login/reconciliation; stale React closure; unmount;
foreign object; repeated cleanup. Invalid scope cannot display an old result or trigger refresh/replay.
Member4 owns feature-local consumption and mocks, not AuthProvider/lib-api. Use the immutable central
source-only handoff after its focused independent implementation review; do not import the whole Foundation
branch. Shared deterministic evidence does not satisfy the member's own UI/integration acceptance.

Concrete adapter usage inside the existing AuthProvider tree (illustrative consumer logic, not new UI):

```ts
import { apiRequest, CredentialScopeInvalidation } from '@/lib/api';
const { notificationCredentials: source } = useAuth();
// Inside the feature request effect, capture ONE immutable token.
const captured = source.capture();
if (!captured) return;
const lifetime = new AbortController();
const retired = new CredentialScopeInvalidation();
const invalidate = () => {
  if (!source.isCurrent(captured)) {
    clearOwnedNotificationState(); // feature-owned synchronous invalidation
    retired.invalidate();          // not lifetime.abort()
  }
};
const unsubscribe = source.subscribe(invalidate);
invalidate(); // close capture/subscription races; Core also rechecks at dispatch
void apiRequest(path, {
  signal: lifetime.signal,
  credentialScope: () => source.isCurrent(captured),
  credentialInvalidation: retired,
}).then(
  value => { if (source.isCurrent(captured)) commitValue(value); },
  error => { if (source.isCurrent(captured)) commitError(error); },
);
// Actual caller cancellation/unmount: unsubscribe and abort the hard lifetime.
// Do not use hard lifetime abort for scope-only retirement or scope-state clearing.
return () => { unsubscribe(); retired.invalidate(); lifetime.abort(); };
```

The source token is ephemeral and compared by reference; never serialize it or synthesize a generation in
Notification. Existing feature-local NotificationScope can wrap it without changing frozen REST contracts.
Use the corrected source handoff for focused review and deterministic feature integration. This example
requires verified marker publication before mutation and retains the live acceptance gate above.

### A04 historical moderation detail

The sole candidate remains contracts/problem-moderation.openapi.yaml, operation
getAuthorizedModerationDecision, owned by M1-07/M1-08. Central must obtain Problem owner acceptance of the
exact candidate/route, immutable review+decision+content binding, author/staff/visibility/track checks,
no-store and safe error mappings before wiring a live adapter. No owner approval or server implementation
is claimed. Member4 uses an injected detail loader and mocked historical responses; never guesses a route,
adds a Notification-to-Problem RPC or persists reason/comment. A notice remains visible when details are
unavailable;403/404/503 disclose no protected text. This gate blocks live detail integration only.

### I04 feature SQL selector registration

Central owns scripts/notification/postgres_fixture.py selection and its fake-runner regression tests;
members own real feature SQL tests and corrections. At inspected PR99 source5e830784, the actual groups are
TestInboxSnapshotConsistency and TestReadRetryAfterMutation. Register SLICE=inbox only after the member's
focused corrected source is identified; pin tests/store/supervisor/migration/grant bytes in a separate
bounded request. The inherited Foundation fallback is not Inbox SQL acceptance.

At inspected PR101 source1815ccfe, no feature SQL test function exists. Member1 supplies the actual
revision/snapshot/session SQL source and function names first; central then registers precisely those names
for SLICE=realtime with no-SKIP/actual-PASS enforcement. Do not create placeholder functions or invent
a suite name. Real SQL must cover committed version visibility, identical owner/digest filtering, absent
recipient zero/read-only behavior and committed update/rollback ordering. Local two-replica SSE/reconnect/
cleanup/p95 tests are a distinct C05/C06 resource request, not covered by one PostgreSQL fixture or unit probes.
No SQL selector registration grants resource execution, child Apply expansion or live integration acceptance.


## Central-only assembly order and owner handoff gates

This section preserves the historical planning-only checkpoint. The authorized minimum runtime increment below
now assembles the reviewed shared Auth/Inbox/Realtime source; it does not complete the broader I01–I07 criteria.
The member-owned Inbox, Realtime, Moderation and A04 UI are read-only until their exact source/task/evidence
handoff and the Orchestrator's applicable integration authority. Inactivity or a failing test transfers no ownership.

| Task / dependency | Central-owned deliverable | Mandatory review / acceptance |
|---|---|---|
| I01 / Foundation plus reviewed feature merges | Composition, config and shared wiring only; preserve source/contract compatibility for each admitted feature | Actual immutable member handoffs; no unfinished branch import, competing feature or deferred Foundation module/codegen infrastructure |
| I02 / approved native sets and Auth owner | Separate method-authorized private Auth servers for approved recipient/directory contracts, within actual Auth ownership authorization | Auth/private-security review, quotas/snapshot consistency/UUID-only directory, isolated capacity and original public RPC unchanged; no wire generation without approval |
| I03 / accepted backend/frontend sources | Central gateway/router parity, trusted expiry/identity propagation, existing shared Auth credential adapter and shell wiring | Feature-owner handoff; original iat/exp/revocation/role semantics and corrected credentialScope/canRetry; no member UI implementation or Submission SSE change |
| I04 / I01–I03 and actual registered tests | Owning-stack SQL/Kafka/SMTP/Auth/frontend and local two-replica/session verification | Applicable resource authority and committed test selectors; no managed replica or real-browser readiness inferred from mocks |
| I05 / relevant external owners | Joint producer/server/security/deadline/capacity evidence by capability | No cross-service DB, live grant or readiness fiction; unproven capabilities stay disabled; M2-01 may build against reviewed client/doubles |
| I06 / integrated behavior and reviews | Prepare the finalized single Notification draft, reviewed publication plan, runbooks/indexes and scenario/evidence mapping | Pre-merge behavior/revision/hash/examples are real evidence; actual canonical move waits for Staged and precedes archive. Task timing is explicitly Orchestrator-approved; Problem owner boundary unchanged |
| I07 / I01–I06 | Complete actual pre-merge verification/independent technical review and Gate2 packet | Formal human Gate2, protected merge, staging, canonical publication, archive and postmerge remain separately enforced actual receipts; task timing is explicitly Orchestrator-approved, no GOV-01 waiver |

The exact shared Auth source handoff preserves the accepted three corrections at6ca46d06, e4da164f and
8bec20c6 (reviewed atf1a58698); immutable source links and usage live in the existing design below. Adopt
only the reviewed shared files when the lifecycle/ownership permits. Use opaque credentialScope at the
existing lib-api request boundary, not user-ID/time/storage-derived UI counters. Preserve COOKIE_LOCK
through dispatch/headers, refresh admission revalidation and independent ordinary/scoped refresh ownership.
An asymmetric failure to publish the marker now blocks the cooperating writer before dispatch.
Managed acceptance remains gated. External cookie changes are outside this protocol.

The full Auth/directory server implementation is not implied by a generated client. Digest r2 clients/ADR0015
were approved in the central source-only handoff a6f50dc24622d594d88d6e888241de7d50aa265f; their actual
runtime/server/security readiness is separate. Auth owner Codex9 accepted the exact auth-email source policy
in [Issue107](https://github.com/nvawntien/astracode/issues/107#issuecomment-7624503332). Its NON-BREAKING
source promotion/generation preserves candidate bytes; Platform/independent technical review and operational
activation are not implied. The Contest candidate still needs its own owner decision. Never implement
Contest or Problem-owned servers through I02.

### Foundation and release lifecycle separation

Normal F-READY requires actual Foundation merge, authorized stage/archive/postmerge receipts and a committed
publication record. DEV-READY is limited development authority and is not F-READY. Branches at publication
must contain the receipt and verify ready_commit ancestry; do not branch from a pre-publication source SHA.
The proposed V3 release/reader correction remains central Platform-reviewed work, not a member prerequisite
for ordinary local mock/unit development. It neither changes schema2 nor promotes the candidate schema3.

GOV-01 permits assembling reviewed feature merges before their individual archives, then one immutable
approved staging release with separately mapped evidence and dependency-ordered archives. Foundation and
SMTP retain their independent lifecycle. No Azure startup, publication, merge, stage or archive is authorized
by this proposal. The canonical delivery plan and accepted ADRs remain unchanged.

### Proposal checks versus future runtime acceptance

Run strict OpenSpec, contract/lifecycle/API/examples/descriptor/immutable-boundary/link checks and confirm
all seven checkboxes stay unchecked. Full runtime stack, browser, managed and owner tests await actual
handoffs/Apply and resource authority. A Foundation probe is never evidence of a member feature's SQL,
Kafka, SMTP or replica behavior. Report owner defects once on the existing PR and let that owner correct them.

### Focused INT-R01/INT-R02 approved accounting

Actual independent reviewer is ChatGPT, reviewing exacte9459e9313311f80b8821688e66f72264d32406d;
verdict REQUEST CHANGES for INT-R01/INT-R02, supplied by the Orchestrator. No formal GitHub review or
Apply authority is inferred. The identified accounting contradictions are I06 publication before its
existing staged-publication guard and I07's future lifecycle receipts before all-task Gate2 eligibility.
This focused correction leaves validators/receipts and all seven IDs unchanged. The Orchestrator
explicitly approved the bounded interpretation atc9923797d259ff1ee820a8287dcd81b207bae0dd
([actual decision](https://github.com/nvawntien/astracode/pull/112#issuecomment-7524707845)); the separate
SMTP decision was not inherited. Focused technical re-review and full Integration Gate1/Apply remain pending.

I06's pre-merge deliverable is the verified/reviewed publication package, not an implemented canonical copy:
keep exactly one authoritative draft under this change, reconcile actual integrated router/handler/gateway/UI
behavior and examples/error/authorization cases, pin its accepted revision/hash, and prepare the controlled
move/index/reference update. If staged behavior differs, update/re-review the draft and affected examples
under the existing contract-change procedure; pre-merge review never permits publishing mismatched behavior.

I07's pre-merge deliverable is the completed implementation verification/review packet after genuine
I01–I06 acceptance, independent technical implementation PASS and exact-source/current-head CI. Its
acceptance receipt proves only these real pre-merge facts. Human formal Gate2/last-push approval is obtained
through the normal protected review afterwards; deployment authority, real staging, publication and archive
remain separate. No planned/synthetic receipt may stand in for those operations.

Mandatory sequence under this approved interpretation:

1. Actual I01–I07 acceptance and atomic checkbox/namespaced evidence updates permit Implemented only.
2. Actual formal human Gate2 and hosted CI permit Gate2Approved; protected merge authorization and merge
   evidence permit Merged. No inherited Foundation merge through this proposal branch.
3. Authorized immutable release staging with separately mapped evidence permits Staged. GOV-01 does not
   remove this requirement or Foundation/SMTP independent lifecycle prerequisites.
4. Only then reconcile the staged API, move the sole reviewed REST draft to
   docs/architecture/contracts/openapi/notification.yaml, update existing index/registry/manifests/links,
   record actual publication evidence/hash and remove the editable draft. No competing authoritative copy.
5. Obtain separate official archive authorization, archive through OpenSpec, verify canonical specs/contracts
   and postmerge CI, then close the lifecycle. Do not prepopulate any operation receipt to satisfy a task.

Existing lifecycle.py requires all tasks for Implemented, genuine gate/merge/staging receipts, published REST
only at Staged or later, and publication before Integration archive. That validation remains byte-for-byte
unchanged. This is bounded accounting acceptance, not a staging exemption, technical Gate1 approval or Apply execution.

### A04-AUTH-R01 — separate invalidation and hard transport cancellation

NON-BREAKING optional Core request option, explicitly authorized by the Orchestrator after the confirmed
failure atf1a58698/455ef11e. NotificationCredentialSource's capture/isCurrent/subscribe signatures and
AuthProvider's authoritative lifecycle are unchanged. The old advice to abort the generic caller signal
for every scope notification is superseded by the typed CredentialScopeInvalidation usage above.

Every retirement still immediately invalidates the old token/UI and cancels old business dispatch, queued
lock admission, body handling and replay. COOKIE_LOCK revalidation remains mandatory at dispatch and refresh
admission. Once refresh is admitted, intentional cookie retirement can invalidate its originating business
scope without cancelling its own transport: the Core refresh retains the separate hard caller/deadline
signal until headers or joined fetch cancellation. No old-scope request may replay after that refresh.
The original single10-second bound covers lock waits, refresh and body handling; explicit caller abort,
actual effect-unmount cleanup and timeout still cancel admitted refresh and release its lock only after
fetch settles. Scope-only invalidation never extends the deadline or grants replacement-session authority.
Do not bind the hard lifetime controller to scope-state clearing alone.

External login/logout/account/role changes still retire immediately. Cooperating cookie writers serialize
behind an admitted refresh; they cannot replace cookies during its attachment/headers boundary. No old
business response/retry becomes current, and a fresh token requires authoritative /me reconciliation and
committed Auth state. Ordinary unscoped refresh ownership/deduplication is unchanged. No global isRefreshing
flag, suppressed subscriber event, Auth role-policy change or asymmetric-storage safety waiver is added.
Managed browser acceptance remains gated.

Actual deterministic author evidence: original aborting-subscriber regression fails at1d0d6ab2 because
refresh.signal.aborted is true; corrected source22155be3 passes61 focused Auth/Core tests (including41
credential cases), typecheck, targeted lint and formatting. New combined cases cover multiple subscribers,
simultaneous401s, foreign realm writers, account/role/logout, pending admission, explicit/unmount/deadline
cancellation, failed refresh and fresh-scope loading. These are fixtures, not real-browser/security/staging
acceptance. I03 and all seven tasks remain unchecked; only this early shared prerequisite is implemented.

### Minimum Inbox/Realtime runtime — I01/I03/I04 source increment

NON-BREAKING composition of the five operations in the existing sole REST draft
`contracts/notification.openapi.yaml`. Adopt only reviewed Inbox source19a5ad50 and
Realtime97b1ae91; original joint SQL/TLS handoff SHA256
98087fcb6221a2aa19aea888b2644c07eb7f162a423cc44026d3a05d4ff70d61 remains historical.
The corrected RESTr1 SSE cache assertion and safe diagnostics produce current fixture SHA256
c700bbf24442c6a6545a5e5b6e4852ee33c368de9d02cfeee20ab057ec7f48ea; actual SQL/TLS PASS is source8f1f1d8f.
No schema/migration, event, private Auth interface or frontend credential contract changes.
Foundation00003/schema3 is reused from merged PR95; no schema2 rollback is implied.

The process defaults to disabled Foundation. Explicit `NOTIFICATION_ENABLE_FEATURES=inbox,realtime`
selects the owning runtime: verified gateway mTLS on the configured listener, exact gateway URI,
shared Auth Redis logout cutoff and the existing dedicated HS256 ticket signer. Missing dependencies
fail startup; no identity-header-only fallback exists. REST and ticket issuance use GatewayHeaders;
SSE uses the signed actor/session ticket and fresh output revocation checks. Polling uses the
existing bounded hub and owning revision reader. Close cancels polling/subscriptions before bounded
HTTP shutdown. Other Notification capabilities remain unregistered.

Gateway integration requires coordinated Platform-owned TLS cluster/certificate/probe configuration
before route activation. The existing generator has no Notification upstream and parity tests freeze
50 legacy routes; changing inventory alone would produce unusable generated configuration. Exact five
paths, JWT/ticket authority and timeout requirements are handed to Codex2 in issue94. Existing sanitized
original JWT iat/exp transport remains unchanged. This increment does not claim gateway registration,
live SQL/browser acceptance, activation or task completion. Existing frontend51f4da9e calls the exact
same methods/paths/envelopes and keeps its build-time feature flag default-off.

### Private Auth recipient runtime — I02 source increment

The current owner Task A directive explicitly authorizes private listener/pool/lifecycle
composition and supersedes the earlier dormant-only implementation boundary above.
It does not authorize Directory migration promotion or operational activation.

NON-BREAKING opt-in composition of the existing generated recipient contract and
accepted Auth-owned reader/use case/handler. `AUTH_PRIVATE_ENABLE_FEATURES=email-recipient`
selects a dedicated verified-mTLS listener and read-only two-connection Auth pool.
The public Wire graph, User/Membership/JWT logic and public RPC registration stay
unchanged. Missing configuration, shared/elevated database identity, incorrect owning
schema, absent column grants or bind failure prevent startup. The existing handler
checks exact verified Notification SPIFFE identity; the private server caps admission,
message size, deadlines and shutdown. Auth's lifecycle observes private serving failure
and stops its public listeners; default-off reads no private credentials.

No migration or event contract is changed. Auth00002 remains Membership; Directory00003
remains an unpromoted allocation and its production registration stays disabled.
Notification Inbox/Realtime neither requires that Directory nor an Email client/worker.
Deployment variables, private port recommendation and role grants are in Auth README;
Codex2 owns actual Secret names, certificate issuance, service/GitOps/network bindings.
Loopback TLS and mocked SQL tests establish source behavior only, never managed or
real business-event/browser acceptance. I02 and the broad integration tasks remain
unchecked while Directory, independent exact-head review and actual acceptance remain.

### Coordinated gateway and builder activation — I03 source increment

Codex2 explicitly allocated the generator/routes and website builder ARG/ENV hunks
to Codex1 in Issue94comment7644311386; publication, Secrets, GitOps and cloud remain
Codex2-owned. NON-BREAKING route inventory adds the five existing RESTr1 operations
behind a default-off `notifications` selection. Canonical bootstraps retain their
50-route parity; explicit `--notifications --output-dir <separate-directory>` renders
the existing generator with a verified-mTLS Notification cluster, exact DNS SAN/SNI,
dedicated client credentials, four JWT routes and ticket-only SSE(timeout0/idle75s).
All query bytes reach strict handlers; no private Auth RPC is public. Existing Lua
identity/iat/exp sanitation and core authorization are reused unchanged. Envoy README
lists exact mount paths and protocol; Codex2 must select/provision the rendered profile.
The Next.js builder now declares default-false ARG/ENV before build. Runtime injection
cannot alter it. Local config/loopback tests do not establish staged forwarding or demo.

The private listener drains its own admitted use cases before closing gRPC transports.
Pinned grpc1.82 GracefulStop can hold its mutex while waiting for a disconnected
handler, blocking concurrent Stop; its default pending-handshake timeout is120s.
Both defects were reproduced by focused bounded regressions, then corrected with
a one-second handshake bound and two-second owned-admission drain before direct
transport Stop. No additional supervisor or framework is introduced. Shutdown may
retire an in-flight response; existing recipient reads/request-identity replay remain
safe. Production dependencies must honor their existing request deadlines.

### Reviewed shared Outbox core adoption — I01 dependency

The final product-sprint directive authorizes central adoption of the independently
reviewed M1-13 shared core. Current develop74fc5daa has no pkg/outbox. Adopt only the
12 pinned paths from3ce3892b413344bd6d76ca0122c281afe1d70165, whose tree
478e59e24495a9045f227c9cb617f534cebc4768 equals reviewed8e13b47d and retained actual
SQL/evidencef2b46a3a/f0d191ae. All Go implementation/test bytes remain identical;
README historical links point to that exact owner commit instead of importing
unaccepted later checkpoint tooling. PR89's f41a checker/proposal/legacy rollout is
not implicitly adopted or accepted. This is NON-BREAKING shared package enrollment,
not a service relay replacement or migration/registry activation. Producers still
supply owning same-primary sql.Tx, catalog/grants and validated immutable mappings;
ProcessSender packaging/security and real producer/consumer journeys remain explicit
activation requirements. No new Outbox implementation, event or broker is introduced.

### Moderation consumer binding — I01/I04 source increment

NON-BREAKING runtime binding, no API/event/schema change. Selectively reuse PR100
63143596 author mapper, owning SQL writer, serial claim processor and focused tests;
no whole inherited branch, ledger, supervisor or Digest source is imported. Only the
claim's persistence call gains a two-second operation context. Foundation3's existing
ApplyFactOnce and Frontier own atomicity, identity/digest consistency and offsets.
New Sarama glue uses existing pinned1.46.2/broker3.7 protocol/private topology, fixed
group notification-moderation-v1 and existing astracode.problem.events. Empty/false
NOTIFICATION_ENABLE_MODERATION constructs nothing; true requires Inbox/Realtime.
Accepted event artifacts remain single-source docs/architecture/contracts/events;
image packaging to /app/contracts/events is coordinated with Codex2.

The App owns group cancellation/join and reports terminal worker failure to main.
Construction/readiness share5s but worker lifetime remains the service context.
Unavailability is bounded to3attempts; conflict holds stop without skip, including
racing session cancellation/transport errors. Main exits on failed join before
shared dependency cleanup. Pre-start clients have asynchronous owned cleanup so a
slow Close cannot escape startup. Existing SQL/broker supervisors/selectors are
reused; no new fixture framework or production repair is added. Actual producer
operation/canonical lookup/Problem relay and lifecycle4–7 cutover remain owner
handoffs; no direct Inbox insert or synthetic event can satisfy the product demo.

### NON-BREAKING private Community account observation seam (2026-12-12)

Explicit bounded central assignment under I02 adds proto/auth/v1/review_account.proto
and its generated Go service, a dormant Auth ReviewAccountHandler reusing the
adopted user.NewReviewAccountObservation, and Problem's outbound.ReviewAccountAuthority
client adapter. No public User/Membership method, gateway route, event or database
contract changes. The native request mirrors accountstate.ReviewRequest exactly:
request_id, author_id, review_id, revision_id (canonical nonzero UUIDs) and purpose
review-admission-v1. The response binds original_request, eligible and observed_at;
protobuf Timestamp retains the owning seconds and nanos without clock substitution.
An authoritative negative requires a successful current owner read; unavailable,
invalid observation/time, cancellation and transport failures never become a denial.
Freshness and admission decisions remain in the existing Problem application.

Auth checks completed TLS>=1.2 verified leaf chains and the exact configured Problem
SPIFFE URI before validating any payload. Missing/unverified TLS is UNAUTHENTICATED;
a wrong verified workload is PERMISSION_DENIED. Invalid bindings are INVALID_ARGUMENT;
source/time failures are UNAVAILABLE; cancellation/deadlines preserve context status.
Each side caps a call at two seconds, preserving any earlier caller deadline and
rejecting success returned after cancellation. Problem requires secure client roots,
server name and client credentials, disables retries, performs one bounded RPC and
rejects nil/malformed timestamps or any changed returned request field. It neither
caches eligibility nor repairs noncanonical IDs. Errors carry no source cause or PII.

Generated with existing pinned protoc36.1, protoc-gen-go1.36.11 and
protoc-gen-go-grpc1.6.2. Focused tests reuse EmailRecipient security contexts and its
mTLS/bufconn test pattern; cover unauthorized-before-payload/source, canonical bindings,
current eligibility/source failures, exact timestamp precision, deadlines/cancellation,
and generated RPC over verified TLS. These are source tests, not production acceptance.
Existing private_server/private_runtime, container registration and dedicated query
pool provisioning remain unchanged and parent-owned. No listener registers the new
method, no production activation is authorized, and new source still requires review;
no inherited or fabricated PASS, I02 completion or deployed readiness is claimed.

### NON-BREAKING private Review runtime registration (existing #204 follow-up)

Native seam 0d371b80 is unchanged and still requires focused source review. The existing
NewPrivateServer accepts zero or one optional typed ReviewAccountHandler after
its existing arguments; a Review-only caller passes nil Email and Directory.
Only selected Email/Review services are registered by runtime selection. Existing
explicit Email+Directory constructor support is preserved; runtime Directory remains
off. Static certificate validation, cloned TLS config, shared two-RPC
non-queuing admission, two-second/earlier call budget, one-second handshake bound
and corrected two-second drain/forced-stop lifecycle remain the existing path.
No public Auth/User/Membership registration is changed.

AUTH_PRIVATE_ENABLE_FEATURES remains empty by default and reads no private
credentials while disabled. Supported explicit values are email-recipient,
review-account and email-recipient,review-account; other selections fail closed.
Review-only reads AUTH_PRIVATE_REVIEW_DATABASE_URL and AUTH_PRIVATE_PROBLEM_URI
plus existing common AUTH_PRIVATE_LISTEN_ADDRESS/TLS_CERT_FILE/TLS_KEY_FILE/
CLIENT_CA_FILE, never Email's database URL or Notification URI. Email-only does
not read Review inputs. Both selected features must pass their prerequisites
before the listener is constructed; no partial startup is offered.

Each enabled feature owns a distinct pool capped at two open/idle connections,
with a five-minute lifetime. Review never borrows public Auth, reserved Email or
history-writer capacity. Both use privateConnectionConfig's pinned search_path
pg_catalog,public, read-only sessions, 2000ms statement/1000ms lock timeouts and
2s connect timeout, removing DSN options overrides. Startup shares a bounded 5s
budget and verifies auth_db's current schema version (2). Review composition is
NewCurrentAccountStateReader -> NewReviewAccountObservation -> ReviewAccountHandler;
its exact configured Problem SPIFFE identity is checked before payload/source.

Review requires a dedicated login matching current_user/session_user. Startup
rejects elevated/predefined role membership, public Auth or active Email role
membership, database/schema/relation ownership membership, database CREATE/TEMP
or application-schema CREATE. Required grants are column SELECT(id,is_active,
is_suspended) on public.users and table SELECT on public.goose_db_version.
Other users columns (including mailbox), other application relations, sequences,
column/table writes and Goose writes are rejected, including inherited/PUBLIC
grants. Thus operations must revoke default PUBLIC TEMP if present; runtime
performs no DDL/grant. Combined configuration rejects duplicate DSN role names
and checks Review against the actual connected Email role. Cleanup stops the
listener through its existing lifecycle before closing all owned pools.

Focused SQLMock tests verify schema/role/grant-check failures and sanitized errors,
not execution of PostgreSQL privilege predicates. Existing mTLS fixtures exercise
actual Review-only/combined service registration, workload/certificate rejection,
cancellation and disconnected-reader bounded shutdown. Default-off and Email
regressions remain covered. No accepted PostgreSQL campaign is repeated and no
new-role PostgreSQL grant acceptance is claimed; actual dedicated-role privileges,
real runtime composition/pool isolation and operational activation remain owning
acceptance limits. Parent owns final wiring, #204 adoption, source review and
deployment handoff. No production activation, new PASS or task closure is inferred.

### I04 Quiz transport configuration (NON-BREAKING)

The authenticated Kafka component supplies the existing broker address to
Problem and Notification. Selecting transport alone must not enable Community
or moderation. The configuration loader must honor KAFKA_BROKERS even when
the mounted YAML has no Kafka section. A missing address stays empty unless
configured in YAML. Keep the existing TLS, identity, ACL and approval checks.

For local browser acceptance, allow HTTPS on localhost port 3000 with a
trusted local CA. The Notification runtime requires HTTPS. Retain the exact
staging target and reject other hosts, credentials in origins and insecure
origins. No change to the API, event schema or selected release.

### I04/I05 InApp outcome recovery composition (NON-BREAKING)

Assemble the accepted E02 recovery path independently of execution. The
default-off NOTIFICATION_ENABLE_INAPP_REPORTS selector requires Inbox/Realtime,
schema 5 and a private Contest client with NOTIFICATION_INAPP_CONTEST_TARGET,
NOTIFICATION_INAPP_CONTEST_CA_FILE, NOTIFICATION_INAPP_TLS_CERT_FILE and
NOTIFICATION_INAPP_TLS_KEY_FILE. Use the existing verified TLS policy and
Reminder r2 contract. This worker has no execution pool, clock-health provider,
broker, SMTP credentials or grant-creation path. Schema six stays unselected.

On a writable primary reserve one due, unacknowledged terminal InApp outcome
using report_next_at and SKIP LOCKED. Rebuild the original fact from its stored
alias and delivery, including the native start remainder. Release SQL locks
before OBSERVE. ResumeInAppReport checks the original fence and winner, reports
only missing evidence and records the authoritative acknowledgement. A failed
or ambiguous reservation never starts an RPC. A short durable retry delay
survives worker shutdown and exceeds the five-second recovery budget. Concurrent
late reports remain idempotent under the existing authority and acknowledgement
CAS. Never reauthorize, change delivery state, create an effect or report an
Email outcome. Join the worker and close the client before releasing the pool.

### I04–I06 integrated startup and REST verification (NON-BREAKING)

The composed executable must finish selecting dependencies and bind its TLS
listener before workers process business work. Broker group setup can establish
readiness during assembly, but a claim must wait before reading records. A
revoked session leaves without acknowledging a position. Digest, Email and
outcome recovery wait before their first scheduling or storage call. On failure
cancel and join all workers with their original cleanup paths. Keep the disabled
Foundation server and all default selections unchanged.

Check the five Gin routes against the same registered and hash-validated REST
artifact as the Inbox examples. Publication changes the registered location
only after actual staging. A missing published artifact cannot fall back to a
draft. No publication or API changes are part of this implementation.

### I04–I06 Quiz moderation release preparation (NON-BREAKING)

Compose the existing private Auth and Submission bindings and authenticated
Kafka transport in one unselected backend component. It depends on the staging
on-demand workload templates. Only Problem Community and Notification moderation
are added to those prerequisites. Preserve approved template parity, separate
client identities, owner-specific grants and existing NetworkPolicies. Never
select Reminder execution, report recovery, Email or Digest with this component.

The gateway bootstrap remains bound to the canonical release. Rehearse the
seven approved Quiz routes in a temporary rendering with the existing
Notification and Membership profiles. Never inject routes into an older
signed release or select the component in any default overlay. Real selection
requires the private-authority, retained Kafka and release procedures.

### I04–I07 executable Quiz release candidate (NON-BREAKING)

Keep the existing overlay inactive. An optional, separately reviewed Quiz
bootstrap in the exact release source selects the canonical website detail
flag, the S2 gateway and the existing moderation component together. Refuse an
unrecognized bootstrap, migration set or mismatched bound configuration.
Historical sources, the current tree, rehearsal and S3 retain their profiles.
The offline command must use temporary files only and never publish images,
write desired state, connect to managed infrastructure or activate features.
Check the four owning schema versions and effective grants separately in
read-only owner sessions before cutover. Keep the scheduled and physical
workers off. No interface, schema, contract or shared authority changes.

For the Quiz-only candidate, narrow the shared Auth profile to review-account.
Project only that database binding, the Problem identity and mTLS files. Only
Problem may call this listener. Leave the shared three-method profile intact
for other consumers. Use an exclusive review-only bootstrap mode so this
candidate never needs to provision unrelated private credentials.

### I04/I05 protected Quiz credential delivery (NON-BREAKING)

The S2 operator pre-creates empty Opaque Secrets at the nine reviewed workload
references during the maintenance hold. The App loader gets and patches only
named bindings. Judge's Kafka identity belongs only in astracode-judge. The
seven certificate bundles supplement the two existing private review modes.
Use exact JSON field sets, text PEM and properties, and canonical base64 for
binary PKCS#12 fields. Decode binary fields once before Kubernetes encoding.
An occupied binding must already match exactly. Reject unexpected ownership,
stale resource versions and failed readback. Keep CA signing keys outside these
bindings. Issuer, chain, expiry, login and ACL verification remain mandatory.
This mode does not create Secrets, affect the default profile or start clients.

### I05 retained Judge transport compatibility (NON-BREAKING)

Submission SHALL use the existing [J23 dead-letter representation](../../specs/judging/spec.md#requirement-j23-dead-letter-record-retention)
on the shared Judge DLT. When a failed result has invalid JSON or invalid UTF-8, preserve its exact bytes as a
base64 string with `original_value_encoding` set to `base64`. Otherwise retain embedded JSON without a marker.
Preserve the source coordinates, key, error and retry count. A failed publication holds the partition.
On redelivery, acknowledge the result only after the broker accepts the DLT record. No changes to Judge
jobs, results, business events, attempt correlation or topic permissions are required.
