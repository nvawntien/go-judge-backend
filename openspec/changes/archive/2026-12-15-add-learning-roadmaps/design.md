## Context
Based on `docs/codebase/ARCHITECTURE.md`, `FLOWS.md`, `DATA.md`, `DEVELOPMENT.md` and accepted ADR-0007 ownership and §4. Existing `pkg/contenttrack.TrackAccess` at d611bafc is the policy dependency. Membership PRs are independent; no import from them is needed. Official issue: #135.

## Goals / Non-Goals
Deliver actual domain/application rules and the task 2.1 PostgreSQL adapter without a new process or framework. The initial slice excluded persistence; this next slice implements it with a candidate schema. Applied/numbered migration integration, producer/backfill/events, gateway activation, client UI, generic LMS and subroadmaps remain outside this increment. HTTP contracts/handlers and library runtime composition are now implemented. Quiz contract e9c75187 is a handoff only, not runtime readiness.

## Decisions
- Isolated `go-judge-system/services/learning` module, Go 1.25.8, local replace to `../../pkg`, tested with GOWORK=off. No workspace edits.
- Flat definitions have an author-ordered node slice. Graph validation rejects duplicate/missing/self/cyclic edges before writes; mixed item identity is (kind, ID). Resource URLs allow absolute HTTP(S) without credentials, not embedded material or fetches.
- Domain completion derives from reading marks and a per-user solved set. Solved facts are monotonic and idempotent in this initial model; rejudge/correction/replay semantics need an owner contract before event adapter work. No client operation can mark practice solved. Empty practice means reading-only completion.
- A single transaction port owns canonical roadmap, reading/follow state and solved projection operations. The learning_db adapter provides a consistent transaction and serializes competing definition/progress/fact mutations. Rollback on callback errors is required. There is no production in-memory repository; tests provide a rollback-capable fake.
- Learner reads require publication for all roles. Only staff can save definitions; Moderator owns updates, Admin can update any. Authoring is the explicit privileged mutation path, never an unpublished learner-read bypass. Track remains immutable on update. Definition replacement retains reading marks for stable node IDs; authors must allocate a fresh node ID for materially changed readings. Removed-node marks are ignored.
- Safe node summaries include identity/title/prerequisite edges and counts/eligibility. Optional private sections are constructed only for Full and eligible nodes. Continue Learning uses the same projection builder and returns safe next-node identity/title only. No raw definition leaves a learner use case. Recheck TrackAccess per call using a trusted clock function sampled after the owning transaction lock, including exact expiry.
- Initial NON-BREAKING internal contract: application Actor is verified identity/role/expiry supplied by a future trusted adapter. Public read and node methods return projections; Follow/MarkReading use actor identity; ApplySolved is a separate trusted-owner entry point. It must never be wired to a learner route. Repository errors propagate and no listener currently exposes these methods.

## Risks / Trade-offs
- Adapter and candidate schema are implemented; no process or numbered migration is integrated yet. The schema belongs to learning_db and must become an owning versioned Goose migration, never accessing another service's tables.
- Publication/entitlement may change → transaction consistency and fresh explicit time protect this slice; authenticated gateway/revocation integration is a future adapter gate.
- Practice references have no live metadata or validation against owners → only typed references here; future Problem batch metadata degrades to structure/progress on unavailability under ADR-0007. No private quiz answers or testcases are stored.
- No event producer is added → node completion is computed; durable node-completed publication requires approved envelope/outbox and deduplication contracts.

## Doc impact and follow-up
This change folder records all design/spec/progress documentation; no canonical docs/spec edits. Future integration must update service/data/flow docs with actual runtime ownership and routes through Codex3. Runtime tasks remain unchecked and cannot be accepted from module test evidence.

The full Learning feature is already user-authorized. Remaining runtime tasks need normal ownership, contracts and integration coordination, not another user approval. This increment adds the PostgreSQL adapter after the initial domain/application slice; runtime integration remains incomplete.


## Task 2.1 PostgreSQL persistence slice
- NON-BREAKING: implements the existing Store/Tx ports using database/sql and the existing pinned pgx v5.6.0; no business use cases, API/event contracts or shared modules change.
- One SQL transaction uses READ COMMITTED and takes a fixed transaction-scoped PostgreSQL advisory lock before any data reads/writes. All adapter instances use the same lock in the owning Learning database. Queries after lock acquisition observe the previous holder's commit. This covers absent-ID Create, definition/publication, progress read-modify-write, Continue across multiple roadmaps, and user-wide solved facts shared across roadmaps.
- This initial choice serializes ALL adapter transactions, including reads. It sacrifices parallel throughput for simple correctness without callback retries, generic lock ordering or process-local mutexes. Future throughput work must preserve this whole consistency boundary. Direct writers outside the adapter must coordinate the same protocol; migrations run while service traffic is stopped.
- Callback, SQL, context and commit errors propagate; deferred rollback releases locks on errors/panics. Callbacks run once. Commit connection failures can leave the outcome unknown; no automatic retry claims certainty.
- Three owning tables persist ordered nodes/private sections as JSONB, per-user/per-roadmap follow and reading maps, and solved identities (user, kind, item). No UUID restriction or cross-service FKs. Progress deliberately has no roadmap/node FK so absent/hidden unfollow and retained reading marks continue to work. Facts need no roadmap to exist.
- Candidate Goose-compatible Up/Down SQL is contracts/learning-schema.sql. Issue #135 records proposal learning00001 for Codex1; this change neither selects nor installs an applied migration number or schema-version expectation. Tests apply the exact candidate to a disposable PostgreSQL 15.6 database with a DML-only runtime role; they do not establish numbered Goose lifecycle readiness.
- Task 2.1 stays unchecked until actual numbered migration integration. Tasks 2.2/2.3 remain unchanged and incomplete. Existing domain/application behavior is preserved.

## HTTP and reading journeys (NON-BREAKING)
- Reuse the existing application/transaction boundaries. A safe paged catalog adds PublishedRoadmaps(after,track,limit) to Tx; PostgreSQL uses explicit C collation for the bytewise cursor and caps lookahead at51. No private catalog sections are representable in its response type. Staff definition reads explicitly require owning Moderator or Admin.
- Thirteen additive operations are specified in contracts/learning.openapi.yaml. Public paths always pass Guest, even with spoofed identity or claims. Personal paths are separate under /api/v1/me/learning; admin authoring/templates under /api/v1/admin/learning. No practice-complete endpoint exists. Request decoding accepts one known-field JSON object up to1MiB; responses use existing envelopes, snake_case DTOs and private/no-store. Request contexts retain earlier deadlines and otherwise expire after5s.
- NewServer composes the real PostgreSQL adapter/application/router after schema.VerifyVersion confirms learning_db and the caller-supplied allocated version, followed by a required-column probe. Startup is bounded to5s. There is no selected Learning version, process entrypoint, automatic seed, listener activation, environment change or deployment.
- Runtime private ingress requires TLS1.2+, verified client chains with a pinned configured gateway certificate URI, canonical unique user/session/expiry headers, then the existing shared authentication/Redis revocation middleware. Plaintext and ordinary spoofed headers cannot become an actor. Certificates/revocation dependencies are supplied by existing integration/platform composition; no parallel Auth/JWT implementation is introduced. The server requires verified client certificates and bounded header/read/write/idle limits.
- Actual original readings are unpublished detached templates: DSA arrays/hashmaps/two pointers/binary search and Beyond LeetCode OS basics (processes/threads, virtual memory, synchronization). Staff selection only returns a draft; create/update/publish uses the existing owning application transaction. Empty practice is honest reading-only progress until real M1-12 problem/quiz IDs are coordinated.
- The candidate remains unnumbered. Its Down now refuses any retained definitions/progress/solved facts, preserving data and Goose history atomically. Official Goose3.30 tests use a synthetic fixture version only, never an allocation or runtime schema claim.
- Real PostgreSQL HTTP tests cover draft invisibility, publish/catalog, follow/reading/Continue and premium teasers/expiry. TLS tests exercise an actual certificate handshake; startup fault probes test construction/rejection control flow only. Successful allocated-schema production startup, routes/certificates, client UI, owner event/history/backfill/outbox and full-feature acceptance remain pending normal owning integration.

## Focused review correction delta (LEARNING-R01–R03)
- Time-sensitive application calls take a trusted clock function instead of a precomputed timestamp. HTTP passes its injected function unchanged. Each TrackAccess check evaluates it in the owning transaction callback after Store acquires the consistency lock; ReadNode delegates to that same Read boundary. No second time/policy framework or locking change.
- DTO-specific UnmarshalJSON checks exact declared object keys, duplicate decoded keys and supplied nulls before typed decoding, including nested nodes/practice/resources and prerequisite elements. Explicit update-id presence is tracked separately from its string value. Request budget, single-value rule and safe envelope are unchanged.
- Roadmap/node IDs use the bounded single-segment ASCII rule shared by domain validation and OpenAPI LocalIdentifier. External practice/owner identifiers are unaffected. Existing accepted templates remain byte-identical.
- Real PostgreSQL regression confirms all five affected operations wait on the actual advisory lock, advances a deterministic injected clock to expiry, and proves teaser-only projections/no reading mutation. An official Go overlay reproducing pre-lock sampling makes that regression fail, without changing tracked source. JSON regressions assert zero transaction/write calls and unchanged state; identifier tests reject authoring before writes and exercise valid HTTP route round trips.

## Transaction-scoped solved application

ApplySolvedInTx accepts only a caller-owned Tx inside Store.Transact, validates the same trusted fact identity and delegates to MarkSolved without opening another transaction. The existing ApplySolved wrapper retains prevalidation and opens exactly one owning transaction before using that helper. This extraction does not approve event eligibility, create durable receipt/completion identity or publish events. Future consumer integration must reuse the same owning lock/transaction for those approved effects; no transaction-opening wrapper may be nested.

## Reading process increment
- The own cmd/server loads explicit LEARNING_* inputs and reuses NewServer without duplicating its routes/authentication. Schema/column verification, non-owning DML role and Auth Redis checks precede both binds. Remote primary/fallback database targets verify TLS; literal loopback fixtures may use local transport. No runtime migration/grant/seed/publication operation exists.
- Business TLS retains verified gateway mTLS and existing session revocation. A separate literal-loopback HTTP listener exposes only healthz/readyz, so exec probes do not need gateway private keys and cannot reach business routes. Readiness checks owning schema, runtime grants and revocation-store availability under2s. Both servers drain within5s on process cancellation; resource pools close after serving stops.
- Packaging follows existing pinned Go1.25.8/root-context/scratch/UID65532 conventions. RUNTIME.md is the single actionable configuration/build/probe/rollback handoff. Deployment, image publication, routes and certificate binding remain Codex2-owned.
- Codex1 allocated learning00001 in1357644713847; official SQL promotion, expected-version/workspace/verification enrollment remain centrally owned. The existing test runner stages candidate SQL under a synthetic fixture filename; this is not official-chain activation. It uses separate DML-only roles/databases for persistence tests and a real PG/Redis/mTLS reading process/restart test to avoid cross-test role escalation.
- The running-process fixture proves persisted source-level reading DemoA, isolation, revocation, restart and absence of startup publication. It does not prove actual allocated-chain readiness, gateway JWT/browser/S2 acceptance, practice history/consumer effects or node-completion Outbox acceptance. Tasks2.1/2.2/2.3 stay open.

## Committed practice event decoding

The Learning inbound practice adapter decodes the existing permanent Submission judged and Quiz answered envelopes, binding type/source/topic and Kafka key/subject. Numeric identities retain exact positive int64 tokens; Quiz identity is canonical UUID. It reports the owner's accepted/correct outcome separately from Learning eligibility. Decoding neither authenticates broker delivery nor applies a projection, acknowledges delivery, stores deduplication evidence, backfills history or publishes completion. Task2.2 remains open until those actual owning contracts and integrations are accepted. Unknown optional event fields remain opaque, with bounded payload size and no payload-bearing errors.
## Central numbered migration and module enrollment

Codex1 allocation in Issue124comment7644945119/135comment7644713847 selects
learning_db Goose00001. The official migrations/00001_initial_schema.sql is the
byte-identical corrected151 candidate (SHA256
1e5edc33802a8f23107079cbe4c5ecfa3227d887edd88e993d0c18a5fd72ebb2), including
retained-data Down refusal. No behavior/schema rewrite, practice eligibility,
completion identity or event namespace is introduced. NON-BREAKING enrollment adds
the existing module to go.work, the existing root verification list and existing
CI Go matrix only, under the user's explicit central registration assignment.
Official runtime configuration must use LEARNING_SCHEMA_VERSION=1 with this chain;
Codex2 retains owning migration-image/database/role/route/image publication and
GitOps registration. Runtime169 remains owner4's accepted executable, not copied
or replaced here. Reading DemoA is independent of the separately approved monotonic
Practice credit policy and its still-required immutable owner-history contracts.

## Completion storage proposal (task 2.2)

Review contracts/completion-storage.sql with Codex1 before allocation. Preserve 00001.
Backfill active keys from stored Go node JSON and retire missing keys evidenced by
retained reading marks. Earlier removals without retained evidence are unknowable.
On authoring validate changed requirements and retired keys under the existing lock,
insert fresh keys and retire removals atomically. Titles, links, order and newline
normalization are cosmetic. Other reading text or practice/prerequisite set changes
require a new key. No read path mutates history.

Evaluate every affected published roadmap after reading or ApplySolvedInTx using
current marks and facts. Recorded history only suppresses duplicates. Resolve each
returned key to its active UUID. Insert completion ON CONFLICT (user_id,
internal_node_uuid) DO NOTHING RETURNING event_id, completed_at. Only returned
rows enqueue node-completed.v1 with that ID and UUID subject via shared Outbox.
Keep receipt, evidence, solved fact, completions and enqueue in one Store.Transact.
Hold conflicting digests without acknowledging. Bind validated source and key to
the original payload SHA256. Preserve eligible non-Contest Accepted and correct
Quiz credit through rejudges. Subscription precedes recovery. For Submission use
owner-serialized positions from zero in pages up to 100 and advance only after
commit. Replay from zero is safe with receipts. Coverage starts at atomic owner
publication. Quiz recovery binding and authenticated transport remain pending.

## Atomic credit integration

The schema 1 reading process remains independent. The post-cutover NewCreditStore
wraps its existing transaction and advisory lock. Use this same store for HTTP
authoring, reading and practice when the ledger is officially enabled. Stop
schema 1 writers before cutover. Reverting to a writer unaware of identities
would violate retirement guarantees. Preserve data and use a forward fix.

Shared pkg/outbox is now on develop. Compile the credit store in the standard
build and keep schema 1 on the reading store until ledger cutover. Verify mixed
problem and quiz completion on disposable PostgreSQL, including replay and
rollback. The binding uses the existing Registry and PostgreSQL Enqueue
on the same sql.Tx. No local relay or alternate event schema. The proposed
registry learning-completion-v1 uses roadmap-node, node-progress, UUID subject
and astracode.learning.events. Reserve it with the shared registry owner.
Run python3 services/learning/scripts/test-postgres.py --credit in a checkout
containing the shared package and its PostgreSQL test schema from #182.
The disposable fixture uses broader grants for fault injection than production.

The Sarama handler is unwired. Supply an authenticated owner-only group and
private Submission history reader. After assignment, partition zero scans
history from zero before processing its live claim. Rebalance restarts recovery
from zero. Receipts converge concurrent live claims and recovery. The bounded
owner page contains at most 100 records. Each effect has a five-second budget.
A conflicting digest, unsupported message, invalid evidence or uncertain commit
returns an error without marking the position. Shared-topic disposition for
unrelated types, group lifecycle and recovery duration versus rebalance timeout
must be reconciled before activation. No Quiz history coverage is claimed.

For both write paths, compare the current graph before and after the mutation.
Only newly satisfied keys reach the unique completion insert. Existing ledger
rows suppress duplicate publication. No historical events are synthesized.

## Enrollment recovery against accepted develop (2026-12-12)

Compared 00001 against accepted #188/#189 at 74fc5daa before merging.
The reading candidate remains byte-identical SHA256
1e5edc33802a8f23107079cbe4c5ecfa3227d887edd88e993d0c18a5fd72ebb2.
NewServer still selects the reading Store and probes its three original tables;
credit composition remains separate. contracts/completion-storage.sql is SHA256
955e870addf8bd6655c5483923dc841b948afa2e6394c331f58bd4a16df3f0e8;
its identities/completions/receipts/retirement trigger and shared Outbox storage
are additional cutover requirements, not silently folded into 00001. No initial
version has been merged/applied and actual S2 has no Learning. This recovery
preserves the proposed split without allocating a credit migration. Preserved actual Goose3.30.0 numbered-chain SQL proof covers these identical
initial bytes: Up/repeat-Up, empty Down/reapply, retained-data Down refusal
and unchanged ledger, plus TestLearningPostgres race execution without skips.
It does not establish credit cutover or staged runtime readiness.

## Owner-directed HTTP architecture correction
NON-BREAKING internal extraction follows the existing Auth, Problem and Submission handler packages. Learning's named handlers and typed DTOs move under inbound/http/handler; router.go composes routes and shared middleware. The configured logger is injected at container.Config.Logger, with shared release logging as the runtime default. Shared request metadata precedes the completion logger and recovery. Existing private gateway verification, strict JSON, clocks, limits, response mapping and application authorization are preserved. The thirteen-operation OpenAPI contract, owning00001 and business behavior are unchanged. No architecture documentation is changed to relax these requirements. Shared logger service identity enrollment is coordinated with Codex2.

The strict reference-conformance successor follows the actual Auth Membership
service and Problem repository conventions: unexported implementations return
consumer interfaces, DTOs live in application/dto, and existing business methods
live in application/usecase/learning. Named user/admin HTTP handlers use the
existing pkg/response helpers. Providers use the existing pinned Wire0.7.0 graph
and common logger/metrics middleware. The precise source comparison and retained
security/transport exceptions are in reference-conformance.md. Official schema,
transaction semantics, HTTP/events and business outcomes are preserved.

## Local practice integration (NON-BREAKING)

The optional Learning profile adds verified gateway routes for the existing
Learning HTTP contract and Quiz detail and answers. An authenticated workload
RPC (learning.v1.PracticeHistory/Read) implements the private recovery contract
for each owner. Only the configured Learning URI may request a contiguous
page of 1–100 original facts after a nonnegative exclusive cursor. Submission
and Problem retain their own records. Learning receives no database access to
either owner. Original topic, key, SHA-256, event and attempt identity must
agree before credit. Kafka deliveries wake the consumer. In local Compose
they cannot authorize a solve independently of authenticated owner history.
On assignment recover both streams from zero, retain receipts across restarts,
and leave offsets unmarked on failure. Keep the existing v1 envelopes and
shared outbox, including node-completed publication on astracode.learning.events.

For fresh isolated installations, stage additive Goose migrations for Problem
10, Submission 3 and Learning 2. Select them explicitly with the paired runtime.
Leave the standard reading and Contest inventories unchanged. A retained target
requires a quiesced registry cutover and forward-only recovery. No managed
activation is part of this local integration.

## Branching progression and combined runtime (NON-BREAKING)

Order each level by definition order and place a skill one level below its
deepest prerequisite. Use the same layout for draft preview and the personal
projection. Expose prerequisites as text as well as edges. Never derive
permission from a layout position. Use the existing recommendation and reload
personal state on return. Catalog cards show scope from skill names and workload
from the definition. No new API or event fields are required.

With both profiles, supply PracticeEvidence to the Contest graph. Keep one
result consumer, priority dispatch, a v2 judged store and the private history
listener. Fresh local databases may start at v2. Retained installations must
first drain the prior registry and advance each mapping through the owning
store. No live upgrade is part of local testing.

### Practice reference validation (NON-BREAKING)

The current history only includes solved items. It cannot establish whether
an unsolved reference is valid. Add PracticeCatalog.Check on the same private
Problem listener, with the same pinned Learning identity. Return one boolean
for a published DSA Problem or Quiz, without statements, answers or personal
data. Validate unique references before authoring writes outside the Learning
transaction. Recheck staff ownership on write. Fail closed on owner error.

### Retained Submission upgrade (NON-BREAKING)

The private Practice History profile appends the existing opt-in Goose migrations to each owning ledger. Submission 3 requires a quiesced producer, a drained job and event outbox and no unfinished verdict. Use the shared store's per-stream AdvanceMapping under the operator fence. Validate registry fingerprints, preserve historical facts and resume a mixed v1/v2 inventory after interruption. No automated startup migration or fallback to v1. Contest and Learning continue to consume the existing verdict type independently.
