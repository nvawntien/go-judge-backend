## Context

See [proposal.md](proposal.md). Historical P0 baseline develop is `93dd209ebc9eef85680711887c3d43d8b678e8b8`. ADR-0007 assigns both kinds and moderation to Problem/`problem_db`; no distributed snapshot is needed. Existing `Problem.IsHidden`, migrations 00001/00002 and CM-13 provide draft/publication visibility, not review authority. At that baseline there was no Quiz store or Problem outbox; subsequent dormant LCQ/P1 source is recorded below. M1-07 and M1-08 change folders did not exist at baseline; this uses the established M1-07 identity, without creating a Notification tracker or claiming full M1-08 implementation.

The exact contract and owning/security semantics are approved in PR104 comments [7511774502](https://github.com/nvawntien/astracode/pull/104#issuecomment-7511774502) and [7511844810](https://github.com/nvawntien/astracode/pull/104#issuecomment-7511844810). The latter explicitly excludes server implementation. Notification's standing member Apply covers its children, not this new owning source. The original bounded request is [authorization-request.md](authorization-request.md); later approved increments and the current reconciliation authority are recorded below.

## Goals / Non-Goals

**Goals:** executable owning request/snapshot persistence and dormant adapter; explicit complete-coverage port; deterministic verification and actual PostgreSQL test implementations; byte-preserving native adoption. A fail-closed partial source checkpoint is an eligible first handoff, clearly labeled unavailable for real counts.

**Original P0 non-goals (later bounded LCQ/P1 and Community additions are recorded below):** full contribution/Quiz product, eligibility acquisition, sandbox pre-check execution, public lifecycle APIs, event producers, relay, historical detail, entitlement implementation, listener/pool/network provisioning, schema promotion or runtime activation. No changes to another owner's evidence.

## Decisions

### 1. Concrete source boundary

Add namespaced files only:

| Area | Permitted paths after bounded Apply approval |
| --- | --- |
| Domain | `services/problem/internal/domain/reviewdigest/*.go` |
| Application | `services/problem/internal/application/usecase/reviewdigest/*.go`; `services/problem/internal/application/port/outbound/review_digest.go` |
| Persistence | `services/problem/internal/adapter/outbound/persistence/postgres/review_digest*.go` |
| Private adapter | `services/problem/internal/adapter/inbound/grpc/review_digest*.go` |
| Native | `proto/problem/v1/review_digest.proto`; `pkg/pb/problem/v1/review_digest.pb.go`; `pkg/pb/problem/v1/review_digest_grpc.pb.go` |
| Candidates/evidence | This change folder, including `contracts/00003_review_digest.sql`, prerequisite model documentation, evidence and provenance |
| Required test dependency only | `services/problem/go.mod`, `services/problem/go.sum`, only if SQLmock is not already present |

No existing composition roots, `grpc/server.go`, active migrations or schema pins change. Tests live alongside the namespaced source. Documentation impact stays in this change until implementation evidence exists; future promotion must update DATA/ARCHITECTURE/FLOWS/DEVELOPMENT through its own authorized scope.

### 2. Durable binding before materialization

Use a globally unique request ID key, never a `(day, request)` key. Commit a small immutable binding row before observation: authenticated caller, counts purpose, exact due seconds/nanoseconds and recovery date. Insert conflicts load and compare the existing binding. Rows survive expiry and payload eviction indefinitely; no runtime delete/rebind/recreation operation is exposed. Store capacity/retention acceptance remains a promotion gate; memory admission does not establish reserved database capacity.

Materialization takes that row's transaction lock on the primary, checks binding/state/expiry, and returns already committed evidence before reading queues. A prepared row can materialize only while today's recovery window remains valid. The row lock serializes first creators and blocks behind an unresolved earlier transaction. After a commit error return sanitized unavailable; a later same-ID call reacquires the lock and reads the primary outcome. There is no server retry loop and no new request ID or replacement observation on uncertainty. A definitive rollback leaves no durable observation; unresolved storage never permits an assumption of absence.

Persist snapshot UUID and all count/time evidence atomically with the request becoming ready. Evidence eviction marks a terminal tombstone and removes only optional payload; binding and terminal identity remain. Expiry is checked again against trusted time before returning success. Early valid evidence that commits in a cancellation race remains recoverable with the same identity, never replaced; successful reply still requires a live call/window.

### 3. Observation time and precision

The clock is injectable at the application policy boundary. Validate native timestamps before conversion, reject noncanonical/zero UUIDs, and require due exactly at today's 09:00 in Asia/Ho_Chi_Minh. Native evidence is represented and persisted as integer seconds plus nanoseconds; PostgreSQL `timestamptz` is not the sole serialization of native evidence. New database-derived observations can naturally have database precision; recovered evidence must never be silently rounded.

After the request lock, obtain both counts in one owning SQL statement under READ COMMITTED. That statement's MVCC snapshot supplies both aggregates. Retain its `statement_timestamp()` lower boundary, in-statement `clock_timestamp()` observation sample, and MVCC token internally. Require both statement start and observation inside the window, with start no later than observation. This prevents a pre-window snapshot from being relabeled by a later sample (P0-R02). Check database clock again before commit and application clock before and after I/O; cutoff races fail closed. The observation is the count statement's acquired MVCC snapshot and in-statement sample, not request entry, transaction start, commit time or recovery time. Real SQL interleaving tests establish which committed version was visible. No pre-COMMIT timestamp is labeled commit time.

Both aggregates must use exact integer results and independently reject values above 9007199254740991. Unit doubles exercise maximum/overflow without allocating enormous queues.

### 4. Authoritative lifecycle prerequisite and fail-closed first slice

Implement a coverage-aware owning queue port whose baseline PostgreSQL implementation returns coverage unavailable. Do not invent an authoritative table from visibility flags or attach a success-capable synthetic query to production composition. Actual snapshot persistence must be testable with a transaction-bound fixture queue source while the baseline path remains unavailable.

Before replacing this unavailable path, the reviewed M1-07/M1-08 model must provide:

- Problem and Quiz content identity, mandatory owning track and deletion status; Quiz persistence is not optional.
- Stable review-cycle identity and current-cycle reference; explicit Draft, pre-check, Pending, claimed-undecided and final-decision states.
- Successful pre-check evidence before actual Pending admission; Pending time is distinct from submission time.
- Admission evidence: verified account, five distinct accepted problems, three-pending-item limit, track access; M1-04 prerequisites and M1-03 DSA-only invariant remain enforced at admission. Per P0-R01, later author entitlement/activity changes are not digest-time exclusions.
- Claim/decision/current-cycle/deletion mutations serialized atomically with authoritative queue membership; decided or superseded cycles cannot remain waiting. No copied queue without all mutation paths participating.
- Explicit authoritative completeness for both kinds, established by reviewed migration/backfill and transition coverage; missing objects/version/support always fails unavailable. A boolean toggled by a caller is not coverage proof.

The first slice may define domain predicates and candidate model constraints for these prerequisites and test them, but does not activate or assert them. No public business transition or synthetic success queue is authorized by approving snapshot/adapter source. A functioning query requires the actual model/transition approval and SQL evidence. This is the precise remaining owning business gate, independent of Foundation completion.

### 5. Dormant private adapter and native adoption

Implement the generated server interface without registering it in the existing server. Require TLS peer authentication information with a verified client chain and an exact certificate URI SAN matched against a trusted injected Notification workload allowlist for this method. Do not use arbitrary metadata/CN/string context values as authentication. Validate the verified leaf identity, client certificate validity and method authorization; trust roots, hostname/certificate policy/rotation and actual allowlist remain Platform/owner activation gates. Test direct adapter calls separately from real private transport conformance.

Use a fixed positive constructor admission bound, nonblocking acquisition, deferred release and a derived context deadline no later than two seconds or the caller's earlier deadline. Propagate that context into binding, lock, query and commit operations. Reject cancellation before returning success. No consumer retry budget is implemented here. Returned status messages and any telemetry use bounded classes only; never log raw errors, IDs, content, certificates or metadata.

| Failure | Native status |
| --- | --- |
| Malformed UUID/native time | INVALID_ARGUMENT |
| Window/expiry/changed binding/terminal eviction | FAILED_PRECONDITION |
| Exact integer overflow | OUT_OF_RANGE |
| Admission saturation | RESOURCE_EXHAUSTED |
| No verified identity / no method access | UNAUTHENTICATED / PERMISSION_DENIED |
| Storage, uncertain outcome, unavailable coverage | UNAVAILABLE |
| Caller cancellation / deadline | CANCELED / DEADLINE_EXCEEDED |

Adopt only immutable handoff `a6f50dc24622d594d88d6e888241de7d50aa265f`, with Codex4 narrow-source coordination. **NON-BREAKING**, no field/comment edits or local generation. Expected SHA256:

| File | SHA256 |
| --- | --- |
| `proto/problem/v1/review_digest.proto` | `f8d4cc0a3f57b592eac6b7859bbfa93117c5c8861dfa45dae628dd6d0f7a3d8e` |
| `pkg/pb/problem/v1/review_digest.pb.go` | `4b719ff1ebd4484c0f4e1f5d1710721b137c4fa64fb3cbba27142c67bc9eee4e` |
| `pkg/pb/problem/v1/review_digest_grpc.pb.go` | `f190ae97210446fd039cfa98b4edd25913324d868762c80cc06dc89db4fa5b3a` |

Read existing registry/approval evidence but do not copy or overwrite shared registries/ledgers. Record handoff/provenance/hashes locally in this change. No whole PR104/112/Foundation adoption.

### 6. Verification and separate acceptance levels

[verification.md](verification.md) maps all 15 required groups to concrete planned test names. Hosted Go1.25.8 Problem tests/race/vet verify domain/application/SQLmock/adapter source; permanent event checks, strict OpenSpec and whitespace/scope checks remain required. The original checkpoint compiled real PostgreSQL tests without executing them; the later 9eb664ed execution evidence below supersedes that label only for its actual selected cases. No SQLmock/in-memory result satisfies SQL acceptance. Private-server conformance needs separately authorized test transport/fixture and later real workload/certificate acceptance.

At the original P0 checkpoint the shared-host hold excluded local `make test-quick`/`make test`; later PR114 and PR131 progress records report actual successful runs. This planning-only reconciliation uses strict OpenSpec, byte equality, links, scope and whitespace checks; it needs no Go/full/resource execution or runner changes.

## Risks / Trade-offs

- [Missing lifecycle/Quiz authority] → first source checkpoint fails unavailable; do not claim a functioning Notification dependency.
- [Uncertain commit/lock wait] → primary row-lock recovery, caller deadline, same immutable identity; no success inferred from timeout.
- [Timestamp precision] → integer seconds/nanoseconds and exact round-trip tests.
- [Persistent tombstone growth] → never silently evict identity; storage quota/retention and reserved capacity require promotion review.
- [Certificate evidence from unit doubles] → separately label private-server and actual integration evidence; no listener activation.

## Migration Plan

Prepare only `contracts/00003_review_digest.sql` after Apply approval. It is a candidate, not an active Goose migration. Preserve released 00001 SHA256 `af5a27fa4937f70bfe3e991f3ede5146211575e4a19f2fa494d130c6e32e9edf` and 00002 SHA256 `bd85a98f68abbf40dd8c5dfe52c18d155b803ba591ff7c66dc89e1241aef5ae2`. Do not execute DDL, change active expected versions, add startup DDL or invoke a migrator. Future promotion selects the then-current unused version under ADR-0006/0011; this candidate reserves no released number. There is no activation or rollback operation in this slice.

## P0-S01/S02 correction invariants

P0-S01 makes retention a database invariant, including direct permitted updates: every eviction uses `pg_catalog.clock_timestamp()` in a trigger with a pinned `pg_catalog` search path. Neither supplied observation timestamps, custom GUCs, application time nor the controlled test clock can advance retention. Prepared-to-evicted preserves the complete absence of evidence; ready-to-evicted preserves the exact original UUID/statement/observation/MVCC fields while removing counts. Canonical tombstone shapes reject partial histories. DELETE is rejected by the existing row trigger and TRUNCATE by a statement trigger. Binding/expiry are immutable, and terminal rows cannot be reused.

`EvictExpired` independently uses the fixed real database clock query rather than the test observation-clock override. Real SQL retention tests derive a past or future recovery day from the actual database clock: controlled observation fixtures can exercise materialization policy, but cannot authorize retention. SQLmock boundary tests prove repository policy/query selection only. No production clock bypass is added and no actual SQL execution is claimed.

Promotion must supply a distinct non-owner runtime role with only necessary SELECT/INSERT/UPDATE privileges on the owning table. DELETE/TRUNCATE must be denied through direct grants, PUBLIC and every inherited membership. Runtime must not own the database/schema/table/function, inherit owner/superuser/escalation ability, disable/drop triggers, replace schema/functions, or SET `session_replication_role`. These triggers do not constrain a DDL owner/superuser. Exact migration/runtime role mappings and catalog/negative privilege evidence are required at promotion; the candidate creates no grants or roles. Trigger tests under a disposable owner are defense-in-depth evidence, not proof of runtime grant separation.

P0-S02 adds a final context check immediately before each successful application and adapter return; the adapter builds its response before the final guard. Deterministic regressions cancel during final clock validation, after valid dependency evidence and the earlier context guard. The deadline regression waits on the actual child context during final clock sampling. Both gRPC regressions verify the permit is released. The two-second maximum, earlier caller deadline, certificate/method checks and sanitized statuses remain unchanged.

## LCQ dormant follow-up authority and allocation

Actual user response as Orchestrator: **"Approve as Orchestrator: proposed business choices and dormant D09 slice"**. This answers the campaign request for LCQ-D03/D05/D07/D08 as proposed and dormant D09 at `b981faf246677ae93a82c7d3b4b563a1ba40f465`. [Exact decision receipt](https://github.com/nvawntien/astracode/pull/114#issuecomment-7592075248). This is actual Orchestrator source authority, not inferred owner/security acceptance or independent review. D01/D02/D04/D06 still require actual applicable external-owner decisions; Counts remain UNAVAILABLE. Existing native contracts and cross-tool/human/protected gates remain intact.

Disjoint source allocation before writes: lifecycle child owns `services/problem/internal/domain/reviewlifecycle/*.go`, selected application ports/usecases/tests if needed, and planning/evidence. Lead owns only `contracts/00004_review_lifecycle.sql` and its static acceptance preparation in this change folder, in a separate worktree. No parallel shared-schema edits. The 00004 filename is an unpromoted candidate label; no migration number is centrally allocated or reserved. Original worktrees remain untouched.

First useful implementation boundaries: immutable Quiz v1 payload (outer trim; four distinct nonblank options; correct index1–4; UTF-8 limits16KiB question/4KiB each option/64KiB explanation), frozen review input bindings, cross-kind reservation/state policy, and candidate immutable content/revision/dataset/solution storage. Existing DSA-only containment is preserved. Policy helpers are not trusted admission/precheck authority. Candidate storage omits live transition/backfill/complete-writer proof until implemented and reviewed; it cannot supply a success-capable digest source. Separate pending tasks retain full LCQ obligations instead of calling this partial source complete lifecycle coverage.

All released migrations/schema pins/listener/composition remain unchanged. Existing outbox adoption and P1/history contracts are separate gates; no relay, native wire or external service source added. The LCQ checkpoint then retained the local Go/resource hold and used hosted Go1.25.8 CI and lightweight checks. Later actual SQL evidence is scoped below; its consumed grant does not cover this reconciliation head.

D09 internal storage preparation additionally includes `internal/application/port/outbound/quiz_revision.go` and `internal/adapter/outbound/persistence/postgres/quiz_revision*.go`: a constructor accepts an existing caller-owned `*sql.Tx`; Save persists both immutable revision rows and never owns transaction lifecycle. This is an internal owning port, not an external authority/native contract. A partial-write failure must reach the caller, which must roll back the complete UoW; no independent commit or retry is introduced. No composition/read/admission path is added.


### Historical initial P1-A source authority (superseded for P1-B below)

The actual user, acting as Orchestrator, answered **"Approve P1-A producers only"** to the specific b981faf2 P1-A/P1-B boundary question. Only P1-A's existing dormant source slice is granted: reviewed pkg/outbox pin3ce3892b, accepted Problem local registry problem-notification-v1/lane content-review.v1, immutable owning fact/publication records and same-owning-transaction bridge. No P1-B contract/handler Apply, routes, migration promotion, activation or resources are granted. Continue source implementation without repeated ordinary-operation permission. Record actual owner mapping and migration dispositions separately; a candidate number reserves no version.


### Corrected Orchestrator P1-A and P1-B authority

The user corrected the earlier answer explicitly: **"Approve both bounded dormant source slices and the existing detail contract as Orchestrator."** This supersedes only the earlier P1-B exclusion. The exact NON-BREAKING historical-detail contract SHA256904572ec9ae820d154b31c8d546da8e5e7c8df21d7279bf754d5bbabb203be59 is now the dormant implementation target. Enforce current ownership, staff authorization, deletion, visibility, TrackAccess and no-store on every read; missing authority remains unavailable. Independent disjoint writers implement the two approved slices. No public route registration, active migration promotion, runtime activation, resources or deployment is approved. Outstanding external-owner contracts/lifecycle/formal review gates remain; Counts unavailable until complete authority.

## Reconciled source and evidence chronology (2026-12-11)

The immutable original owner folder is PR114 `9eb664ed8a8b10b85f8d11c3bc1ed7a486039b17`. All 34 non-core files, including candidate SQL, referenced authority docs, manifests, source hashes and accepted receipts, are restored with identical blob bytes and paths. Original task sections 1–7 and checkbox states are preserved verbatim. Earlier statements of absent source, proposed authority, unexecuted SQL or held resources are checkpoint history, read with the subsequent actual approvals/results here. They neither revoke accepted work nor confer new authority. Candidate labels 00003–00007 remain unpromoted and reserve no active version; no hash manifest or consumed grant is rewritten for this successor.

At `9eb664ed`, actual PostgreSQL 15.6 acceptance passed for 00004 immutable revisions and 00005 lifecycle transactions, `TestReviewLifecycleSQLProducerConformance` (7 parents/11 leaves), `TestReviewSupersedePostgres`, 17 `TestReviewDigest.*SQL` groups without skips, and 00007 legacy backfill/replay plus restricted-nonowner privilege scripts. Its original progress records fixture cleanup and earlier setup/identity failures; the later successful run did not weaken endpoint guards. These synthetic fixture receipts establish only those selected SQL behaviors: the negative legacy corruption matrix, private transport, complete writer coverage and real external authority were not accepted. Original verification documents remain unchanged as dated historical receipts; latest outcomes are summarized in progress.md.

The other immutable source is PR131 `65f195b7b90cc096822a326dee9376f24643d66f`, actually merged to develop as `bc1c685a96ac0e75d4e8ea072be6dca2b6a3eb9c`. Its dependency commit `409b2cdd` adopted selected PR114 `79fe83b9` values/ports and PR125 `d57c90bc` TrackAccess; that narrower adoption does not substitute for integration of the PR114 successor. Its original tasks 1.1–1.6 map to section 8.1–8.6, and its CM-32/33 append unchanged to original CM-25–31. Historical implementation `8eadd4a3` has 19 successful hosted checks / 3 conditional skips, local quick/full and focused race/vet PASS, and the Issue127 handoff. The parent's reconciliation instruction supplies the historical ChatGPT PASS verdict; no fresh review or CI acceptance of this documentation head is inferred.

## Integrated Community application design

ADR-0007 places both kinds and moderation in Problem. The merged Community package under `services/problem/internal/application/usecase/community` composes the existing `ReviewUnitOfWork` and `ReviewPublications`; it creates no competing transaction, Outbox or migration implementation. Canonical lookup supplies the author, frozen inputs, public subject and track. Trusted middleware supplies actors; internal application input is no alternative authentication path.

Claims and decisions require supported authenticated moderation staff, current full TrackAccess, undeleted canonical content and DSA containment. The owning transaction rechecks author/current cycle/frozen inputs/claim ownership. Logical commands hash complete typed inputs, including private decision text; replay retains exact binding and same-command primary recovery on commit uncertainty. The decision and typed moderation publication share the owning callback and database decision time. Publication failure rolls back the mutation; notification metadata excludes private reasons/comments. Missing canonical payload/publication cutover keeps approval unavailable.

Eligibility consumes verified owner evidence bound to the exact author and submitted inputs, including five distinct Accepted problems and retained cross-kind reservations. Missing, future, expired or inconsistent evidence is unavailable; definitive eligibility/entitlement failure is denied. Policy tests do not provide Auth/Submission freshness policy or frozen-input Judge execution. D01/D02/D04/D06 and actual adapter handoffs remain required. The existing reservation operation expects an admitted cycle; it does not supply missing initial admission/precheck completion. Section 8.4 therefore remains open alongside original 6.3–6.5; section 8.5 retains queue/UI work.

## Current authorized integration boundary

The current user explicitly authorizes integration preserving both accepted intents and the necessary conflict fixes. This documentation pass owns only `openspec/changes/add-community-submission-lifecycle/**`: exact restoration of the original supporting artifacts and coherent reconciliation of the six core paths on develop `e0cca3ab` (Foundation95, Community131 and Contest132 already merged). The earlier narrow source allocations and per-head resource grants are provenance, not new per-edit approval gates. No actual missing external-owner decision, complete writer/backfill proof, canonical cutover, runtime grant/security/capacity acceptance, public registration or activation is waived. Counts remains UNAVAILABLE; admission/precheck/approval and queue/UI remain unfinished.

Current verification is change/all strict validation, exact non-core blob comparison, original task/requirement preservation, meaningful local link and scope checks, and whitespace. No source/runtime/active migration/shared ledger edits, resource fixtures, deployment, push, PR or owner messaging belong to this pass. Parent handles review and publication; no original receipt is claimed to accept this reconciled head.

## Application owner eligibility observations (NON-BREAKING)
Final-sprint owner authorizes new outbound/review_authority.go and usecase/community/authorities.go with tests, within incomplete admission task8.4. Canonical ReviewLookup supplies current author/review/full frozen revision; caller never supplies eligibility or ownership. Auth account eligibility and Submission distinct-Accepted observations are separate explicit outbound ports. Requests mirror accepted139 request_id/author_id/review_id/revision_id/purpose=review-admission-v1 semantics. Negative eligible or count<5 is denied; missing/malformed/changed binding, negative count, future/expired observation, transport/time failure is unavailable. No Problem copy of Submission status/rejudge rules or Auth activation predicate is implemented.

An explicitly supplied positive observation lifetime is mandatory; no5s/default lifetime or private transport acceptance is inferred. The application combines both bound observations with the EARLIEST expiry and reuses existing CheckSubmissionEligibility; returned evidence authorizes no write. Actual admission must recheck expiry/current frozen identity under the existing owner lock with the full actual reservation set. Current no policy/transport means runtime remains unavailable. Verified role/expiry comes only from the existing trusted actor; shared TrackAccess plus DSA containment remains current. This is a prepared application adapter, not an always-allow production authority, distributed transaction or new notification mechanism.

## Full admission evidence and Quiz structure (NON-BREAKING)
User's next vertical slice requires retaining the complete original authority observations and policy revision. Add ObserveAdmission as an additive entry point over the SAME existing authority calls, keeping Observe's accepted eligibility-only behavior unchanged. The record contains the exact bound request, original account/solve response timestamps and decisions, explicit configured lifetime/policy revision and derived evidence. No production lifetime/revision is selected by this source. Owning admission calls Recheck after acquiring locks with its reloaded current author/frozen binding/track and actual full reservations; expiry during lock wait, altered policy/observations/binding or changed identity yields no admission. Recheck performs no RPC or write. The persistence owner serializes accepted records in the existing admission receipts, never a parallel store.

QuizStructuralPrecheck validates exact attempt and FrozenBinding plus existing immutable QuizRevision.Validate, content/revision identity and quiz-v1 validator. It returns only bound structural evidence with no answer key/private prose and uses no Judge. Actual owning writer must persist that exact evidence/precheck transition in its existing transaction; this helper establishes neither admission nor publication. Coding Problem D06 remains separate. No new transport, public API, schema/event/Outbox or production activation.

## Authorized Claim/Decide HTTP (NON-BREAKING)
Codex1 handoff127/7644945549 requests actual moderation entry points over existing NewModeration. Add POST /api/v1/content-reviews/{review_id}/claim with command_id, and POST /api/v1/content-reviews/{review_id}/decisions with command_id, decision_id, decision and optional reason_category/reason/comment. Existing historical detail GET remains separate. New contract moderation-operations.openapi.yaml describes the exact additive operations; no gateway mapping or default Wire activation is included. Task10/CM35–36 belong170; this increment reserves11/CM37–38.

Use typed verified pkg/auth claims only, validate canonical nonzero UUIDs/supported staff and preserve PremiumUntil, before reading any body. Parse at most16KiB of valid UTF8 single-object JSON; reject duplicate/unknown fields and malformed required strings/nulls. Apply existing Decision.Validate, without a new decision policy. Optional private reason/comment may be omitted/null; rejection reason and changes-request comment remain required by that validator. Public request cannot set actor/author/recipient/content/frozen binding. Return only canonical review/decision IDs after confirmed application success; errors are fixed registry envelopes with no private text/driver diagnostics. Cancellation/uncertain commit emits503 and callers retain the same command/input for primary recovery.

Prepare RegisterCommunityModerationRoutes on the existing Router with no-store before existing authentication, and ProvideCommunityModerationHandler from canonical ReviewLookup/existing UoW/Publications. Default provider/router/gateway remain unchanged pending actual owner readiness. Codex1 owns central registration/schema/pinned Wire; Codex8 retains actual lookup, transactions, outbox and relay. Approved remains unavailable while the existing owning guard is present; do not remove it or publish through another path. Protocol doubles prove only software behavior; no unchanged SQL campaign rerun or actual moderation-demo claim.

Codex1 decision127/7644714358 accepts community-eligibility-v1 lifetime5s/RPC2s and observed-state consistency with locked recheck. Admission/author observation remains a separate operation; do not re-query current contributor eligibility to reject an already admitted review or invent a permissive authority. This HTTP increment selects no admission policy/default and adds no authoring/precheck writer.

Session-store failure retains the existing auth middleware HTTP500/code50004 envelope before business/body invocation, including cancellation during that lookup; it is not rewritten by a second auth layer. Cancellation observed while this handler reads its body is50300, taking precedence over a parser read error. Both cases remain no-store/fail-closed.

## Quiz admission caller integration (NON-BREAKING)
Existing199 FindQuizAdmission, NewQuizAdmissionLookup and AdmitQuiz are consumed by QuizSubmission.Submit through CommunityQuizAdmissions. The six stable command/request/admission/review/public Quiz/revision IDs map exactly to the owning input; verified actor is separate. Recover the original primary command before looking at a mutable draft or contacting owner authorities, including when those authorities are unavailable. New work reuses EligibilityAuthorities.ObserveAdmission and its explicitly injected policy/lifetime, then forwards the complete original AdmissionEvidence to the owning locked transaction. No external RPC runs inside that transaction. The adapter adds no SQL, status predicate, reservation or publication; owning199 remains authoritative. Confirm only the expected ReviewID, preserve uncertain-commit retry identities and suppress canceled success. This internal application operation confirms admission only: automatic precheck is a separate existing194 command, and no new HTTP route, schema, event or default runtime registration is introduced.

## Contributor runtime composition (NON-BREAKING)
The existing204 continuation adds the concrete contributor entry points in contracts/quiz-authoring.md, preserving prior13 admission semantics. QuizAuthoring delegates draft persistence to existing198 QuizDraftStore, admission to QuizSubmission and automatic structural precheck to the existing194 command through the same-primary CommunityQuizAdmissions adapter. Precheck starts only after confirmed admission; review HTTP succeeds only after confirmed precheck. Retry uses separate stable submit/precheck commands and never replaces committed admission observations. Canonical current lookup supplies exact owner/Quiz/revision binding for precheck; no copied SQL or caller pass flag. Existing181 approval and195 original-fact recovery remain owning implementations. The Router registration method uses existing session validation/no-store, and the provider requires actual authority ports plus explicitly configured accepted policy5s/2s. Central Wire/gateway/schema/relay adoption is unchanged and remains Codex1-owned.

## Architecture correction: application precheck authorization
The existing204 correction injects the existing ReviewLookup into QuizAuthoring. The application resolves canonical review metadata and enforces author/public Quiz/kind/revision matching before invoking the precheck port with the resolved author/frozen binding. CommunityQuizAdmissions.Complete now only translates that application-owned input to existing CompleteQuizPrecheck. The owning writer still reacquires its established locks and validates exact current state/binding before atomic precheck/Pending/publication; unlocked application authorization is not a replacement for those invariants. Public contracts, error statuses, retry IDs, schema and events are unchanged. ARCHITECTURE.md and ADRs are not changed to waive the defect.

## Architecture correction: owning authoring OpenAPI
ADR0005 requires formal owning OpenAPI for implemented REST operations. The two existing draft/review commands are now published in docs/architecture/contracts/openapi/problem.yaml alongside the original fifteen operations, whose definitions and schemas are preserved. Only authoring-specific schemas/examples and default-off registration metadata are added; existing Markdown runtime/transaction semantics remain authoritative alongside handler validation. The existing contract validator checks seventeen implemented operations and fifteen original change-draft operations, authenticated alternatives and synthetic valid/invalid authoring envelopes. No new business route, event, checker framework or architecture-document waiver.
