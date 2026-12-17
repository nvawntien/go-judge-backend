## Context

Contributor-executable Foundation: module/CI, migration harness, shared authorization/offset/native interfaces and A/B/C probes before feature code.

Reviewed packet edc70e5 is the historical program proposal; this child is now concrete and exclusively owns no added behavioral delta. Read the permanent [supported architecture](../../../../docs/architecture/notification/design.md), [shared actor policy](../../../../docs/architecture/notification/authorization.md), [persistence/native contracts](../../../../docs/architecture/notification/persistence.md) and [program ledger](../../../../docs/architecture/notification/program.md).

## Goals / Non-Goals

Accountable role: Central Foundation owner. Prerequisites: none beyond its own Gate 1 and separately authorized Apply. One owner updates this child tasks/progress; shared hotspots require Foundation/central coordination. No named members, new event schemas, owner database access, Contest server, deployment or email activation.

## Decisions

**F01 — Register Notification module in repository verification and required CI immediately.** Own `services/notification/go.mod; scripts/verify.sh; CI module/test matrix`. Acceptance: Go1.25.8 make test-quick/full and exact-head CI explicitly run Notification; TestFoundationDefaultDisabled passes; no silent unregistered module or business workers.

**F02 — Create reviewed owning schema/entities and migration startup contract.** Own `services/notification/migrations/ (versioned corrections, original00001 preserved); internal/domain; schema-version adapter`. Acceptance: TestFoundationSchemaInvariants and role/rollback/version-mismatch cases pass in separately approved owning SQL fixture; no runtime DDL.

**F03 — Implement shared Actor/session/visibility and exact ticket-claim primitives.** Own `internal/application/port; internal/domain/auth; inbound/http/trust adapter; approved gateway exp metadata contract`. Acceptance: TestSharedActorPolicy covers original iat/exp, token-role refresh semantics, cutoff, unsupported role, digest predicate, forged/missing expiry and unavailable revocation; no business handlers.

**F04 — Provide transactional effect/disposition and contiguous partition frontier infrastructure.** Own `internal/adapter/inbound/kafka/base; internal/application/port; postgres transaction/disposition helpers`. Acceptance: TestPartitionFrontier blocks later completion, handles observed numeric gaps, unsupported/malformed durable disposition and rebalance generation; permanent raw/identity fixture conformance passes.

**F05 — Freeze shared native DTOs and reviewed generation tooling before clients.** Own `internal/application/port; contracts manifest; generation targets and approved proto/package ownership registry`. Acceptance: Pinned protoc/plugins generation and regeneration-diff check pass for approved contract sets; unapproved external sets fail explicitly and are not imported; first approved client generation belongs here or affected child first adapter task, never integration.

**F06 — Publish deterministic doubles and executable A/B/C contract probes.** Own `internal/testkit; internal/contracttest/inbox; internal/contracttest/moderation; internal/contracttest/realtime`. Acceptance: Each make test-notification-unit SLICE=inbox/moderation/realtime command compiles/runs meaningful shared-policy/transaction/event/session probes without remote services or fixtures.

**F07 — Register migration/owning-DB harness and slice test commands.** Own `scripts/test-notification-postgres.sh; Makefile notification unit/db targets; scripts/test-postgres-integration.sh registration`. Acceptance: Reviewed make test-notification-db SLICE=... entrypoints exist and reject missing resource opt-in/incorrect marker; approved foundation SQL run records source/limits/cleanup; skipped tests are not PASS evidence.

**F08 — Wire disabled service composition and core contract/CI checks.** Own `internal/container; cmd/server; config; generation/contract CI checks; private listener test setup; explicitly approved R10 release/managed/staging source extension`. Acceptance: TestNoWorkersUnderDefaultFlags, ingress/schema health and cleanup tests pass; no public feature route or SMTP starts; API/proto/206 checks and approved generated-diff check run in CI from Foundation.

**F09 — Publish F-READY candidate evidence and lifecycle publication recipe.** Own `Foundation README; permanent ledger candidate receipt; gate checklist`. Acceptance: All three slice probes, quick/full, locked contracts, SQL harness and exact-head CI pass; candidate commit recorded, actual ready_commit remains null until genuine merge/staging/archive/postmerge receipts.

No duplicate authorization or offset implementation; reuse Foundation ports/policy/frontier. Approved native generation happens in Foundation tooling or the first affected child adapter task after exact owner review, never first at final integration. Unapproved wire adapters stay blocked, deterministic ports/doubles enable unaffected work.

## Risks / Trade-offs

Remote/security approval and resource windows may delay affected adapters/activation. Do not invent wire fields, interpret skipped tests as evidence or claim live server readiness from doubles. Scope is 5–15 session tasks and one owner; split again before Apply if its actual work exceeds the workflow size.

## Migration Plan

Future only: additive owning Goose versions centrally allocated, flags off and no runtime DDL. Foundation must register module checks, migration harness, codegen/check entrypoints and all three slice probes before F-READY. It enables no business route/worker.

## Lifecycle and gates

Own independent Gate 1 before Apply, independent cross-tool/human Gate 2 and exact-head checks before merge to develop. Merge alone is not completion. Normal approved staging validation, explicit official archive authorization and postmerge CI remain required; managed activation has separate owner gates. GOV-01 explicitly approves M1-10 joint staged-evidence/dependency timing; it waives no staging, review, CI, external evidence, archive or activation requirement. See [per-child lifecycle](../../../../docs/architecture/notification/program.md#lifecycle-and-governance). No merge/staging/archive is authorized in this checkpoint.

Foundation F08 runs permanent contract/lifecycle commands and synthetic lifecycle fixtures. The proposal-only snapshot validator is deliberately excluded from implementation CI. Shared REST draft stays with Final Integration; Foundation archives retain the stable permanent contract index and published revision/hash.

## Focused Gate 2 acceptance corrections

R09–R11 reopen F02/F04/F07/F08/F09. [NULL/identity SQL cases](../../../../docs/architecture/notification/evidence/add-notifications-core/sql-reproductions.md)
and a hardened single-supervisor fixture require new separately authorized SQL acceptance. The self-owned package
and [bounded staging extension proposal](../../../../docs/architecture/notification/delivery/README.md) establish the exact additional Platform/release
approval dependency. Shared delivery wiring is not implemented without it. No staging exemption or feature scope expansion.

## Authorized R10 source execution

Independent R09/R11 PASS and R10 scope PASS at b058120 were supplied by the Orchestrator; source implementation
is now authorized within F08/F09. Historical records remain untouched. The earlier unmerged Notification-only v2 profile now conflicts with
merged M0-14 monitoring V2. The Orchestrator explicitly reassigns accountable V3 Platform/Foundation technical ownership to Codex1 and
authorizes source-only runtime Apply and semantic reconciliation. Codex1 accepts the unchanged independent
technical-PASS direction33ddf57a; exact-source independent implementation review and protected Gate2 remain
required. Preserve historical V1/V2 exactly. See the [proposed V3 compatibility contract](../../../../docs/architecture/notification/delivery/README.md#v3-compatibility-contract--source-apply-authorized). Notification remains S2-only and inactive. Protected-main executor promotion, OCI publication,
managed bootstrap/migrations, actual certificates/role/fencing/admission/shutdown/staging and normal lifecycle
remain separately gated. DEV-READY is separately approved for local A/B/C after each own Gate1/Apply, with
no feature merge/staging/archive/activation before required Foundation dependencies. See permanent onboarding.

## Member 3 dependency review at cfb49b1

This is a **proposed central correction**, requiring focused approval before shared implementation or
member adoption. It neither changes schema2 nor extends bounded child Apply. Review source:
`cfb49b1be0e3eb31c251b82211d30a6709a97435` in PR100. B01 is recorded complete there; B02/B03/B05
remain partial. Foundation's older child packet is not the current member progress record.

### B02 — hold conflicting facts; never classify them as completed

**Recommended policy for approval: durable incident plus partition hold, with no automatic repair/skip.**
`Store.ApplyFactOnce` compares the canonical known-field digest under `(source,event_id)` and rolls back on
`ErrConflict`. Preserve that result and the original fact/effects. PR100's
`TestModerationClaimLeavesConflictAndLaterRecordUnresolved` correctly stops before `Frontier.Durable` and
`MarkOffset`. A conflict is not malformed/unsupported/unselected and must never use those dispositions.

Central F04 would add a separate `event_conflict_incidents` table in a new owning migration: primary key
`(topic text, partition integer>=0, offset_value bigint>=0)`, `value_digest bytea(32)` (length CHECK),
`accepted_known_digest bytea(32)`, `incoming_known_digest bytea(32)`, `first_seen_at timestamptz`.
All fields NOT NULL; the two known digests must differ. Position and digests are immutable; retry inserts
the identical incident idempotently, and mismatching incident bytes fail closed. No raw value, moderation
comment, content, recipient identity, credentials or error text is retained. This is diagnostic evidence,
**not** a transport disposition or effect receipt. Persist it only after rollback of the rejected effect
transaction; incident write failure still holds the partition. A changed raw record at an already recorded
position is a separate transport-integrity alarm, not permission to replace an incident.

Notification owner opens a restricted operator incident containing position, hashes, source checkpoint and
producer-owner investigation reference. The producer owner must identify a decoder/canonicalization defect
or a genuine identity collision. Only an independently reviewed decoder fix that makes the original record
agree with the accepted fact permits ordinary replay; receipt/effects are never rewritten. Genuine conflicting
facts remain held until a separately approved correction policy exists. No SQL deletion, fabricated completed
receipt, offset reset, automatic dead-letter acknowledgement or replacement event can unblock this record by
itself. Ask the broker owner to preserve the record before retention expires through separately authorized
retention controls; if that cannot be guaranteed, stop and escalate rather than log/export its payload.
This deliberately sacrifices availability of the affected partition; other partitions may continue. Operator
acknowledgement of an alert is not resolution. Incident retention/closure tooling requires owner review;
there is no automatic purge while unresolved.

Acceptance: concurrent same-fact duplicates produce one effect; a conflicting known digest produces no new
fact/effect/version/disposition, one immutable incident and no offset advance; incident-storage failure,
restart, replay, later completed work and rebalance all retain the unresolved frontier. Unknown optional
fields remain compatible under the accepted decoder. Central owns the helper/table; Member3 keeps its
consumer/error propagation and may continue deterministic tests without inventing a disposition enum.

### B04 — focused native verdict: REQUEST CHANGES before generation

Candidate bytes exactly match PR95 comment7489728730:

| Set / existing source under docs/architecture/contracts/notification/ | SHA256 |
|---|---|
| digest-directory: proto/auth/v1/moderator_directory.proto | 0b57a825442d5b954f9731a80f7e75bec630670ed4a33ae967d29c15a7c53f2a |
| digest-counts: proto/problem/v1/review_digest.proto | c1745be82fb4485444803b02d87f8ebf41fd9d2bd33c97f21f3107b9337c821e |

UUID identifiers, Timestamp fields, positive bounded page size and exact int64 counts are suitable. ADR0015's
restricted background directory direction is supported. The following normative contract decisions are not
yet owner-approved; generation is blocked until they are made explicit in the existing contract source/index
and reviewed. No additional response fields are required merely to echo a request: the adapter may bind the
response to its exact request only after these server guarantees are approved.

1. **Auth owner:** confirm active, non-suspended Moderator/Admin eligibility at snapshot observation;
   subsequent role changes do not mutate a frozen directory. Existing REST/SSE visibility still applies.
   **Problem owner (including quiz):** confirm nondeleted Pending plus claimed-undecided waiting items,
   which content kinds are authoritative, and one consistent problem/quiz count snapshot. If quiz coverage
   is unavailable, return an error, never substitute zero. Zero means an authoritative successful query.
2. **Both source owners:** bind request UUID to authenticated caller, due instant and query kind; same-ID
   retries recover one immutable result, including a lost first reply. Reusing a request with changed due
   time/parameters fails FailedPrecondition. Validate due_at as the relevant 09:00 Asia/Ho_Chi_Minh instant;
   observed_at must be within that day's recovery window. Proposed expiry is the exclusive 09:15 cutoff,
   with request tombstones retained through that cutoff so expiry/eviction never recreates a snapshot.
   Any shorter retention requires explicit recovery-policy review. Notification checks all timestamps,
   UUIDs and count range 0..9007199254740991 before freezing evidence.
3. **Auth owner:** first page has no snapshot/token; subsequent pages require the same snapshot and due
   binding. Tokens bind caller/request/snapshot/cursor, are opaque, bounded and non-transferable. Sorted
   UUIDs are globally unique; repeated identical page requests return identical bytes. Empty next token
   alone denotes complete, including a genuinely empty first page. Reject unknown/expired/mixed tokens;
   never silently restart. All pages retain identical observed_at/expires_at. A partial directory has no
   fanout authority. Proposed maximum is 100 pages of 100 IDs; exceeding it is ResourceExhausted, not truncation.
4. **Both owners and Platform/security:** approve certificate-verified private service identity and
   per-method Notification-only authorization, bounded admission and Auth capacity isolation; no public
   lookup or cross-service SQL. Specify InvalidArgument for malformed values, PermissionDenied or
   Unauthenticated for access failure, FailedPrecondition for expired/changed bindings, OutOfRange for
   count overflow and ResourceExhausted for admission/capacity. Unavailable/DeadlineExceeded never means
   empty/zero. Responses/errors/telemetry contain no details, addresses or personal data beyond UUIDs.
5. **Notification and source owners:** freeze retry-budget units: propose 2s per call, at most 3 calls/5s
   per page/count operation, at most nine calls across restart recovery of that same operation. Persist
   retry accounting; a new controller cannot reset it. Directory paging is separately bounded by 100 pages
   and the daily cutoff. This clarifies the existing index's per-operation/batch ambiguity; it is not
   approval for unbounded retries or an aggregate 3-call limit that cannot fetch the directory.

Required contract tests: same request after lost reply; conflicting binding; exact cutoff/expiry and unknown
snapshot; complete empty vs partial directory; stable pagination under concurrent role/queue mutations;
cross-page duplicates/order/token loops/mixed metadata; count overflow/unavailable vs zero; wrong identity,
untrusted certificate and method denial; deadline/restart retry budget. Existing PR100 fanout doubles cover
some client behavior, not source snapshot guarantees. ADR0015 stays Proposed pending independent architecture
and actual Auth acceptance. Problem queue/native approval and Platform security review remain separate.
After approval, central records exact hashes in contract-sets.json and uses the existing pinned
`make generate-notification-contracts CONTRACT_SET=digest-directory` and `CONTRACT_SET=digest-counts`,
with promotion into proto/, generated diff/compile evidence and owner review. No server runtime is a
prerequisite for this contract review/generation, but real remote conformance remains a later gate.

### B03/B05 — smallest additive persistence and fencing contract

Schema2 is insufficient: digest_batches has snapshot UUIDs/counts/scan_position but no run generation,
request identity, observation/expiry evidence or complete durable population. Do not hide these in scan_position.
Reserve **00003 only after current committed migration allocation is rechecked and focused approval passes**.
The candidate is additive and owned by central Foundation persistence; it must not be copied into a member
branch as an approved migration. Existing00001/00002 bytes, schema2 startup/catalog and DEV-READY pins stay
unchanged until separately reviewed promotion, schema-version/catalog/role updates and source-specific SQL
acceptance. If the frozen interface must change, use a new optional port/implementation; do not change its hash
behind an implementing member.

Proposed migration contract (all identifiers native UUID; all times timestamptz):

| Existing/new relation | Exact additive representation and invariants |
|---|---|
| digest_batches | Add run_generation bigint NOT NULL DEFAULT 0 CHECK>=0; run_id uuid nullable only at generation0. CHECK explicitly requires nonnull run_id at generation>0. No lease timestamp is authority |
| digest_source_evidence (new) | PK(batch_date,source_kind), FK batch; source_kind in counts/directory. NOT NULL request_id, snapshot_id, observed_at, expires_at, frozen_at; unique(source_kind,request_id). CHECK observed_at<expires_at and frozen_at<expires_at; UUID nil rejected. Batch due/cutoff binding checked under locked batch row. Evidence immutable after successful freeze |
| digest_directory_members (new) | PK(batch_date,recipient_id), FK to that batch's directory evidence (source_kind fixed directory). No PII. Insert entire validated population and evidence atomically; empty complete directory has evidence with zero members. No partial rows exposed as frozen |
| digest_recipient_attempts (new) | PK attempt_id; FK(batch_date,recipient_id) to digest_directory_members. NOT NULL run_generation>0, run_id, target_id, started_at. UNIQUE(batch_date,recipient_id,attempt_id); target fixed by daily recipient identity. A new attempt requires primary proof of predecessor rollback/absence under the batch fence; uncertain outcome cannot permit replacement |
| digest_recipients | Preserve existing daily uniqueness/inbox binding. Add nullable attempt_id FK; new writes require full attempt/batch/recipient/target binding, enforced by an owning constraint trigger. Historical rows may remain null; no synthetic backfill receipts |

Evidence trigger checks counts snapshot/counts against digest_batches; directory evidence against the batch
directory UUID. Require both source evidence rows for fanout, except zero counts close the date without a
directory. Frozen evidence, members and attempt bindings are append-only for runtime; no broad DELETE/UPDATE
grant. Existing historical rows without source evidence are recovery-only, never authority for new effects.
Migration tests must explicitly reject NULL-bearing half-bindings and inconsistent historical/new combinations.

Helper contract to coordinate with Member3's RunLock/Lease/BatchStore before code:

- Acquire the existing date/kind advisory lock on a dedicated pgx connection. On that same connection,
  lock the batch row and increment run_generation/set a fresh run_id. Every mutating helper checks both,
  the lock-bearing connection and DB clock window, and holds the batch lock through its transaction.
  Do not obtain a lock on one session and write through an unrelated pool connection. Connection loss
  cancels/joins work; a new lock holder resolves old transactions before acquiring a new durable generation.
- FreezeCounts and FreezeDirectory compare immutable request/snapshot/time bindings. Same evidence is
  idempotent; changed evidence is ErrConflict. Freeze the complete directory and its members in one owning
  transaction. Recovery reuses the durable population, never re-queries and substitutes recipients.
- CommitRecipient locks batch then recipient_state, checks generation/expiry/complete evidence and fixed
  target, and atomically writes attempt, daily recipient, inbox and one version increment. No network call
  inside that transaction. ResolveRecipient reads the primary after waiting/fencing the predecessor; a
  timeout remains unresolved. A zero result is proof only once the predecessor cannot subsequently commit.
- **Strict commit cutoff is still a technical acceptance blocker, not solved by these columns.** A timestamp
  written before COMMIT, context deadline, advisory lock or server statement_timeout does not prove durable
  commit before09:15. A primary observation before cutoff can prove an already visible commit happened
  earlier; absence or observation after cutoff cannot establish its commit time or prevent a late commit.
  Never expose such an observation as Member3's RecipientCommit.CommittedAt. The helper must remain disabled
  until an independently reviewed PostgreSQL commit-bound mechanism proves the strict rule under delayed
  COMMIT/WAL, disconnect and failover. If the current database cannot meet it, escalate that exact feasibility
  issue to the Orchestrator; no policy weakening or fabricated timestamp is proposed here.

Focused approval requested: central additive representation/ownership and session-generation helper shape;
Notification/Member3 reviews the BatchStore mapping, database/platform reviewer owns cutoff feasibility proof.
Approval of storage alone does not approve a false durable deadline claim or complete B03/B05.

### B06/B07 — executable feature-test registration boundary

At cfb49b1 there are no owning moderation/digest SQL tests: moderation_effect_test.go uses a fake pgx
transaction; fanout tests use a storage double. Existing SLICE=moderation executes Foundation SQL names only.
It must never be reported as feature acceptance. Central will register **real existing** member test functions
in scripts/notification/postgres_fixture.py, using its existing compiled postgres package, invariantPool
enrollment/marker, guarded loopback roles and shared supervisor. No second runner or arbitrary DSN.

Agreed registration targets for Member3 to supply (proposed names, not tests claimed to exist):

| Target in postgres/moderation_live_test.go or digest_live_test.go | Required actual SQL assertions |
|---|---|
| TestModerationFactAtomicitySQL | accepted fact+effect+inbox+version one transaction; failure at each write rolls all back; duplicate/concurrent replay increments once; conflicting known fields leave original intact and no completed disposition |
| TestDigestEvidenceAndGenerationSQL | generation takeover/stale writer, dedicated lock session loss/reacquisition, immutable complete source evidence, expiry/NULL/mixed bindings, empty directory/zero count, least-privilege runtime access |
| TestDigestRecipientRecoverySQL | daily unique recipient+target+inbox+version, partial restart, lost COMMIT reply and primary reconciliation; no replacement while unresolved; strict cutoff proof including delayed COMMIT, not merely a pre-COMMIT clock check |

Central updates the selector only after these test functions exist and are reviewed, requires every named
test to PASS without SKIP and rejects an empty/missing selection. Keep Foundation and managed suites explicitly
separate. Schema3 would also require updating hard-coded version/table-count/catalog expectations under review.
This is a concrete registration mapping, not fabricated passing tests or permission to implement member files.

SQL resource request, once reviewed source exists and the host is explicitly released: one source-pinned
SLICE=moderation invocation through the existing supervisor, one container/1CPU/512MiB/tmpfs, maximum300s
including independently verified cleanup, no remote/Azure/host volume/retry. This needs **fresh authorization**;
the authorized managed-role run cannot be reused. Kafka offset/rebalance acceptance requires a separate
reviewed, authorized broker fixture: committed effect then lost offset, conflicting offset followed by later
work, broker restart/redelivery, revocation during transaction and generation-fenced commits. No broker
runner/resource bounds are approved yet; deterministic session tests are not broker acceptance.

Use supported Go1.25.8 Linux hosted verification for repository quick/full, launch guards and POSIX fixture
tools. Ordinary member unit tests may run on independent Windows machines; do not weaken Linux guards or
skip required checks to compensate. Central shared-host builds/tests remain held until explicit release.


### V3 focused review completion boundaries

The existing delivery contract draft now explicitly preserves the single approved privileged executor digest
across candidate/fallback/source reuse and separates it from reader-package/workflow/release identities.
V2/V3 monitoring dispatch must preserve M0-14 core independence, expiring telemetry authority and separately
authorized physical retirement/detach; no new core drain or emergency dependency. These runtime corrections are within the explicitly authorized source Apply;
independent exact-source implementation review remains required. Frozen schema2
and successful historical SQL/image receipts are untouched; no shared runtime conflict is resolved by this draft.

### Focused V3-R01 correction

Independent ChatGPT review of701480ade0c43bb3f07c640913a0149a05388d78 returned REQUEST CHANGES:
first V3 cannot use a three-owner V2 fallback under existing exact map guards. The revised existing
[delivery contract](../../../../docs/architecture/notification/delivery/README.md#first-v3-admission-failure-recovery-and-backward-boundary-v3-r01)
requires a genuine separately reviewed V3 forward fallback with the same four-owner target/prefix/catalog
map; actual separately authorized fourth-owner bootstrap/observations; retained markers/forward recovery
for incomplete migration; and rejects direct V3-to-legacy rollback. Historical V1/V2 receipts and strict
equality guards remain unchanged. No new transition framework or fabricated Notification version is added.
Independent technical contract PASS33ddf57a resolved V3-R01. The Orchestrator reassigned Platform technical
ownership and explicitly authorized runtime source Apply to Codex1; see [technical disposition](https://github.com/nvawntien/astracode/pull/95#issuecomment-7592242984).
This is not independent implementation approval, executor promotion or staging authority.

### F07 follow-up — isolated C06 performance enrollment

Central registers only `SLICE=realtime-performance` / `TestRealtimePerformanceAcceptance` in the existing
supervisor and a fixture-tagged `central_performance_fixture_test.go`. Member1 retains the actual
`runC06OwningRealtimePerformanceFixture` implementation at Realtime source2f1872a20c09f0b35ba115ba26c605669715b27d.
No C04/C05 rerun, feature implementation, member receipt edit or alternate runner is part of this handoff.
Missing helper/source, unpublished F-READY, unaccepted C05 or absent separate measurement authority fails
before Docker. The existing full lifecycle validator and ready-commit ancestry check run before enrollment;
the accountable owner must still verify actual approvals rather than infer them from status strings.

The proposed 80s wrapper cannot cover ten15s round ceilings plus lifecycle assertions. The same300s supervisor
budget is partitioned into40s preparation (including compilation/migration),225s test envelope,5s postchecks
and30s cleanup. The Go watchdog is220s; wrapper210s includes a20s setup ceiling,150s round ceilings,35s member
lifecycle checks and5s margin. If preparation cannot leave the complete measurement allowance, fail without
starting measurement; never clip rounds, drop missing samples or retry. Use warm Go1.25.8/module caches and
an already local PostgreSQL15.6 image. Official checksum-pinned Goose preparation stays inside that40s phase.
The C06 image identity is `sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec`
(the member's recorded existing fixture image); a different local tag identity fails without pull/build fallback.

Central allocates two distinct loopback HTTP listeners and two independently traced pools (maximum4 each).
UUIDv5 seeds use namespaceOID and `astracode:c06:owner:<0|1>` / `astracode:c06:owner:<0|1>:item:<ordinal>`;
initial versions100/1000,12/10 unread ordinary items. Default2s polling and3tabs/owner/replica remain unchanged.
Ten rounds produce20 confirmed owner-round commits and60 matching replica-B samples. Logs preserve commit
ack separately; supervisor recomputes nearest-rank57/60 p95<=10s and rejects missing/failed/cut-short samples,
wrong versions, duplicate identities and incomplete node evidence. Report per-node poll/query/batch/pool costs.

The32MiB sampled load HeapAlloc growth threshold was accepted in focused review of723ae4b1 as a local
regression sentinel, not a proven leak bound or product memory NFR. Keep the helper's boundary samples; record
baseline/load/drain process heap,100ms sampled RSS and Linux process VmHWM. PostgreSQL alone has the existing
1CPU/512MiB memory-and-swap cap and256MiB tmpfs; the race-instrumented Go process/compilation runs on the host,
so report its RSS separately and confirm host capacity. Do not describe the whole experiment as512MiB-capped.
The wrapper checks joined sampler, closed listeners and zero pool/query resources; supervisor independently
checks process exit/listener refusal and owned container absence. The executor separately verifies DB socket
and released shared lock after completion, preserving failures and cleanup diagnostics without automatic retry.

This measures COMMIT-call-to-Go-SSE-frame backend latency only. It does not accept full NFR-P05 synthetic
event-to-browser item/badge visibility; consumer-lag/commit/SSE/refetch/browser milestones remain Integration
and Inbox/UI acceptance. Actual C06 execution needs genuine Foundation publication, C01–C05 acceptance and a
separate source/image/artifact-pinned one-shot authorization. Preparation is not execution permission. The
actual integrated execution SHA must be recorded after Member1 independently adopts the reviewed Central
hunks and genuine F-READY receipts; never invent that future SHA or import the complete Foundation/R10 tree.

C06-R01 correction retains every available stdout/stderr record in sanitized failure/timeout logs, with file
hash/size and stream-availability metadata. No16KiB tail truncation. Failed/timed-out measurement explicitly
remains incomplete even if60 sample lines arrived; missing output is recorded as unavailable, never PASS.
Timeout kills the process group, drains the captured cumulative streams without duplicating their prefix,
and joins; bounded drain/join share the existing command envelope (for225s,222s execution+2s drain+1s join).
An inherited pipe cannot consume the30s cleanup reserve. Independent container cleanup still runs once;
failed evidence is preserved without retry. These are diagnostic safeguards, not actual C06 measurements.
Subprocess decoding explicitly uses UTF-8 replacement so a killed partial codepoint cannot discard earlier
samples. C06 receipts label `cleanup_verified` as container-only; process/listener cleanup remains separately
null/unconfirmed until independently checked. Container removal does not authorize retry while it is uncertain.
