# P0-COUNTS-01 — consolidated bounded Apply request

Status: **APPROVED — bounded source Apply**, by the Orchestrator on 2026-12-09 for exact planning head `c97680613e085b6b59e83872f925067f6f8b08c7`, base `93dd209ebc9eef85680711887c3d43d8b678e8b8`, PR114. Independent ChatGPT coordinator technical Gate 1 review: PASS. This records the user's actual decision, not a fabricated formal GitHub review. All exclusions remain binding.

Mandatory implementation clarifications supplied with approval:

- **P0-R01:** admission eligibility is not a digest-time author eligibility filter. Later author entitlement/activity changes do not remove an otherwise valid Pending or claimed-undecided item.
- **P0-R02:** observation time must be bound to the consistent SQL observation. A statement/snapshot begun before the window cannot be relabeled using a later clock sample. Verify application/database clock disagreement, statement timing and exclusive cutoff races.

Execution addendum at reviewed head `d8e302faa83f4387e4f13c6ac4bd0197cef47c5b` authorizes two bounded corrections without another ordinary-operation approval: **P0-S01** database retention/evidence integrity in the existing candidate and three persistence files; **P0-S02** final application/gRPC cancellation checks and regressions in their four existing files. SA1/SA2 have exclusive disjoint write ownership; only the lead integrates/commits/pushes. Five assigned subagent roles are scheduled within the session's three-subagent concurrency capacity. SA3–SA5 inspect and return proposal findings only.

The same addendum authorizes preparation of one consolidated lifecycle/Quiz decision and Apply packet in `lifecycle-quiz-scope.md`; it does not authorize lifecycle business source, external service edits or success-capable queue coverage. That packet is prepared concurrently with the corrections, using M1-07/M1-08 identities. Counts remain unavailable. Existing wire approvals, member ownership and all resource/activation exclusions remain binding.

Owner: Codex3, sole active Problem/Quiz implementation session. Existing worktree: `/home/vantien/Projects/go/astracode-problem-review-digest`; branch `feature/add-community-submission-lifecycle`; base `93dd209ebc9eef85680711887c3d43d8b678e8b8`. This is M1-07's existing delivery-plan identity; M1-08 remains `add-quizzes`. No duplicate Notification change, shared ledger or implementation assignment is created.

## Decision requested

Approve bounded Apply of tasks 1.1–4.2 in [tasks.md](tasks.md), limited to the paths and behavior below, including ordinary in-scope corrections and hosted verification. This does not request reapproval of the accepted counts-r2 wire/semantics and does not grant the full M1-07/M1-08 roadmap.

The assignment directs obtaining approval for uncovered source. Repository AGENTS.md limits work to the current approved tasks; workflow Gate 1 precedes Apply. The actual [PR104 owner approval](https://github.com/nvawntien/astracode/pull/104#issuecomment-7511844810) says “No server implementation”; [Notification standing member authority](https://github.com/nvawntien/astracode/pull/95#issuecomment-7519537848) covers Notification's three already-reviewed children, not this owning server. Before the decision recorded above, no applicable server Apply grant was found in refreshed coordination records.

## Authorized source proposed

| Slice | Exact boundary |
| --- | --- |
| Domain | New `services/problem/internal/domain/reviewdigest/*.go`: canonical nonzero UUID/native time values, recovery-window policy, immutable binding/evidence, count bounds, explicit eligibility/coverage values and tests |
| Application | New `services/problem/internal/application/usecase/reviewdigest/*.go` and `services/problem/internal/application/port/outbound/review_digest.go`: injected clock, real use case, owning queue/snapshot ports, stable replay/recovery and tests |
| Persistence | New `services/problem/internal/adapter/outbound/persistence/postgres/review_digest*.go`: durable request binding, transaction/row locking, immutable snapshot/time/count storage, global request tombstones, sanitized unavailable baseline coverage, SQLmock and real PostgreSQL test implementations |
| Candidates | `openspec/changes/add-community-submission-lifecycle/contracts/00003_review_digest.sql` and prerequisite model documentation: candidate immutable request/snapshot/tombstone schema only; no active version reservation or execution |
| Private adapter | New `services/problem/internal/adapter/inbound/grpc/review_digest*.go`: generated interface implementation; verified TLS client chain and exact Notification workload URI/method ACL; finite admission; two-second maximum context; cancellation; sanitized statuses; unit and separate private-server conformance tests |
| Frozen native adoption | Only `proto/problem/v1/review_digest.proto`, `pkg/pb/problem/v1/review_digest.pb.go`, `pkg/pb/problem/v1/review_digest_grpc.pb.go`, copied byte-for-byte from `a6f50dc24622d594d88d6e888241de7d50aa265f`, with Codex4 coordination and local provenance. **NON-BREAKING**; hashes in design.md |
| Test dependency | `services/problem/go.mod` and `go.sum` only if a missing SQLmock test dependency is necessary; no unrelated upgrade |
| Evidence | This change folder's design/tasks/progress, source inventory, hashes, test results and handoff; draft PR and Issue94/PR100 coordination |

## Authoritative moderation/Quiz boundary

The first source slice must fail closed on the actual baseline because no authoritative lifecycle/Quiz persistence exists. It must not equate hidden drafts with Pending or absent Quiz support with zero. Snapshot and adapter implementation can proceed independently while real queue coverage is unavailable.

The minimum future authority prerequisite is concrete:

1. Both content kinds persisted in `problem_db`, with owning identity, mandatory track, deletion and current review cycle.
2. Explicit Draft/precheck/Pending/claimed-undecided/final-decision lifecycle and stable review/decision identity, with successful precheck and actual Pending time.
3. Verified-account/five-distinct-accepted-problems eligibility, three-pending-item admission limit, track access and atomic admission/claim/decision/deletion/current-cycle changes.
4. One consistent SQL observation over both kinds, excluding deleted, Draft, failed-precheck, decided, superseded and ineligible rows. A completeness flag alone cannot replace implementation/backfill proof.
5. M1-04 entitlement prerequisites and M1-03 transitional DSA containment preserved. No premium authoring/read bypass, sandbox weakening or inferred pre-check success.

This request permits domain predicates, port definitions and candidate model documentation for those obligations. It **does not** authorize public business transitions, a synthetic production queue, new Quiz product features or a success-capable authoritative query before the actual schema/transition scope is accepted. That business gate is reported separately from source completion. No claim of a functioning counts dependency is permitted while either kind is incomplete.

## Persistence and security acceptance boundaries

Global request identity survives date changes and evidence eviction. Bind caller/due/purpose before observation; lock/reconcile the same primary request after uncertainty; never replace committed evidence. Persist native seconds/nanoseconds exactly. Counts and server-time evidence come from one database observation and remain immutable. Retention/capacity promotion remains gated; no reserved runtime capacity is claimed.

The adapter remains unregistered. Trusted private transport, actual workload SAN/trust/hostname/rotation policy, independent pool/capacity and remote security acceptance are later owning/Platform gates. Arbitrary metadata does not authenticate. Consumer retry budgets remain Notification-owned.

## Tests and permitted verification

Prepare all 15 executable groups mapped in [verification.md](verification.md), including real PostgreSQL atomicity/concurrency/recovery test implementations and separate private-server conformance. Run lightweight OpenSpec, hashes, diff/scope checks and applicable hosted module tests/race/vet and permanent contracts. Record exact tested head and merge, workflow URLs, test names/outcomes and intentional skips.

No shared-host Go build/heavy test, Docker/PostgreSQL/Kafka/SMTP/browser/benchmark/cloud execution, fixture invocation or runner change. No transfer or reuse of any other workstream's source/resource grant. Actual SQL and remote/private security acceptance remain unverified until their own execution authority and evidence.

## Explicit exclusions

- No changes to released Problem migrations 00001/00002, active expected versions, schema runner/catalog, startup DDL or migration execution/promotion.
- No edits to `openspec/specs/*`, accepted ADRs, shared contracts/registries/ledgers or approved proto comments; no whole PR104/112/Foundation import or incompatible regeneration.
- No existing listener registration, gateway route, public endpoint, runtime config, certificate provisioning, private networking, activation, merge, tag, deployment, staging or production change.
- No Notification consumer/retry/Inbox/UI implementation, PR99 evidence, Member3 B04/B05 completion, Member4 A04 work or other member task records.
- No P1 event producer/relay work or historical-detail implementation. Existing M1-06 `content-review` and Codex2 M1-13 relay are future inputs; historical detail requires explicit acceptance of its existing proposed contract.

## Required decision record

Coordinator/Orchestrator should reference **P0-COUNTS-01**, this committed packet's head and any exact scope corrections. Approval is source Apply authority only; independent source review, hosted acceptance, actual integration and lifecycle completion stay distinct. Once approved, Codex3 proceeds directly within this boundary without recurring ordinary-operation approval requests.
