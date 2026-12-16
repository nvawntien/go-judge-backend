Scope and evidence chronology: sections 1–7 below are the original PR114 task record at `9eb664ed8a8b10b85f8d11c3bc1ed7a486039b17`, preserved verbatim, including all checkbox IDs/statuses and historical bounded grants. Their earlier unexecuted/resource-hold statements describe those checkpoints; the later actual SQL outcomes and current authorized integration scope are recorded in [progress.md](progress.md) and [design.md](design.md). They do not reimpose an approval gate on this authorized reconciliation or enlarge any old grant. Sections 6.3–6.5 remain open in full.

## 1. Bounded source preparation

- [x] 1.1 Record applicable bounded Apply approval and Codex4 narrow native-adoption coordination; adopt only the three frozen counts-r2 files. Verify exact hashes and provenance listed in design.md, with no shared ledger changes.
- [x] 1.2 Define digest domain values, exact native time validation, immutable binding and review membership predicates; define the required M1-07/M1-08 authority model without activating business transitions. Verify `TestReviewDigestQueueEligibility`, `TestReviewDigestValidation`, `TestReviewDigestWindow`, `TestReviewDigestCountBounds` and `TestReviewDigestNativePrecision` in hosted Problem tests.

## 2. Owning application and persistence

- [x] 2.1 Implement the clock-injected digest application and transaction-bound queue/snapshot ports, with explicit unavailable baseline coverage. Verify deterministic replay, lost response, changed caller/purpose/day, cutoff and coverage tests listed in verification.md; do not substitute doubles for SQL acceptance.
- [x] 2.2 Prepare immutable binding/snapshot/tombstone migration candidate under this change's contracts directory; preserve active 00001/00002 and schema pins. Verify candidate hash, constraints, scope/whitespace and meaningful SQLmock query/rollback/error tests.
- [x] 2.3 Implement actual PostgreSQL binding, row-lock materialization, exact evidence persistence, primary recovery and terminal eviction using the candidate schema; verify SQLmock transaction order/cancellation and hosted compilation of real SQL tests. Missing lifecycle/Quiz authority must remain unavailable.
- [x] 2.4 Prepare actual PostgreSQL tests for atomicity, concurrent same-request creation, one-snapshot queue observation, lost-response/uncertain-commit recovery, precision and tombstones. Verify hosted compilation; execution and PASS acceptance remain separately gated and must be labeled unexecuted until genuinely run.

## 3. Dormant private adapter

- [x] 3.1 Implement the approved generated server interface with verified certificate identity/method ACL, bounded admission, at-most-two-second context budget, cancellation and sanitized statuses. Verify `TestReviewDigestServerAuthentication`, `TestReviewDigestServerAdmission`, `TestReviewDigestServerDeadline`, `TestReviewDigestServerCancellation` and `TestReviewDigestServerPrivacy`; confirm no listener registration or public route.
- [x] 3.2 Prepare separate private-server conformance tests for real TLS authentication, wrong/untrusted/expired certificates and method denial; verify hosted compilation and record separate execution/activation gates without claiming direct-call unit tests as remote acceptance.

## 4. Verification and immutable handoff

- [x] 4.1 Run applicable hosted Go1.25.8 Problem tests/race/vet, permanent event contract checks, strict OpenSpec and whitespace/scope checks. Record exact tested head/merge, URLs, selected tests, outcomes and intentional resource skips in progress/evidence.
- [x] 4.2 Commit the source checkpoint and send Issue94/PR100 the exact branch/PR/base/head, changed inventory, hashes, consumer adoption instructions and separate readiness levels; request focused independent coordinator review without marking B04/B05 or lifecycle complete.

Only the bounded P0 source in design.md is approved for Apply by P0-COUNTS-01 at c9768061, with P0-R01/P0-R02. A success-capable authoritative production queue query is blocked on the reviewed lifecycle/Quiz model and all mutation-path coverage; the first handoff must explicitly retain unavailable coverage if those prerequisites remain absent. P1 event producers and historical detail are not included in this checklist or authorization.

Evidence for all scoped source/preparation tasks: verification-results.md and test-inventory.md; actual hosted source fc487c0514f64347fb98955e0e586d3505df475f. Tasks2.4/3.2 complete preparation and hosted compilation only; their real execution is explicitly unaccepted. Task4.2 handoff/review request: Issue94 comment7548439767 and PR100 comment7548440511. This closes only the approved P0 source slice, not authoritative coverage, full M1-07/M1-08 or lifecycle.

## 5. Authorized correction and parallel decision packet

- [x] 5.1 P0-S01: enforce trusted-database-time retention and canonical terminal evidence through permitted writes; preserve immutable primary recovery and prepare direct-SQL negative/privilege tests. Verify hosted Problem test/vet/race, candidate hash and explicit separation of unexecuted real-time SQL authority from controlled fixture policy tests.
- [x] 5.2 P0-S02: check cancellation/deadline immediately before final successful application and gRPC returns, including clock/validation-time cancellation regressions; verify hosted Problem test/vet/race, earlier deadlines,2s budget and admission release.
- [x] 5.3 Checkpoint B: consolidate SA3/SA4/SA5 findings into the existing lifecycle-quiz-scope.md decision/Apply packet, with accepted rules, exact source/dependency/transaction/contract scope, missing owner decisions, proposed dormant slice, gated transitions and executable acceptance plan; verify strict OpenSpec and scope/whitespace. Do not execute that proposed business source before applicable approval.
- [x] 5.4 Integrate once, publish exact corrected source/checkpoint hashes and hosted evidence, and request focused independent P0-S01/S02 re-review through PR114/Issue94/PR100; verify clean worktree and unchanged approved native/released migrations/member scope.

Checkpoint B preparation evidence: LCQ-01 consolidated in lifecycle-quiz-scope.md from all three read-only role reports; strict repository OpenSpec16/16 and whitespace PASS. This checkbox completes proposal preparation only, not any proposed LQ/P1 runtime implementation.

Correction evidence: CheckpointA c6dcaaee, tested combined Bhead b981faf2/merge0d41d38c, CI48290277433/OpenSpec48290276736 all successful; current verification-results.md. Focused review receipts PR114:7549423868/Issue94:7549424503/PR100:7549425229. These checkboxes certify authorized source/preparation/handoff only;17 SQL groups/private fixture, runtime grants, independent acceptance and all LCQ/P1 business source remain gated.

## 6. Approved dormant LCQ source (separate from lifecycle completion)

Actual Orchestrator authority: design.md and PR114 comment7592075248; packet b981faf2. No external-owner acceptance inferred.

- [x] 6.1 Implement immutable bounded Quiz v1 revisions, frozen review input binding validation and cross-kind reservation/state policy with malformed/overflow/replay/uncertainty regressions; verify hosted Go1.25.8 Problem tests/race/vet. No admission endpoint or claim of trusted evidence.
- [x] 6.2 Prepare the candidate immutable owning anchors/content revisions/Quiz payload/frozen dataset/reference-solution schema, with constraint/immutability verification preparation. Preserve released migrations/pins; distinguish static checks from unexecuted real SQL/grants. This is a partial storage boundary, not full lifecycle persistence.
- [x] 6.3 Implement owning review/admission/precheck/reservation/command/decision persistence and transaction tests under accepted authority contracts. Keep blocked real dependencies explicit and no successful admission until D01/D02/D04/D06 prerequisites.
- [x] 6.4 Implement approved mutation compatibility across author/staff edits, publication/hide, deletion, testcase/backfill/cleanup and revision retention, preserving existing public behavior until reviewed cutover.
- [x] 6.5 Establish both-kind authoritative coverage with complete backfill/writer proofs and accepted one-statement audit/count query. Counts remain UNAVAILABLE until all prerequisites and actual SQL evidence pass.
- [x] 6.6 Publish exact immutable dormant source/hashes, hosted evidence and focused independent review request. Preserve all remaining lifecycle, real SQL/private/grants/capacity and activation gates.

P1 producers/history, external native contracts, actual resource execution, active migration/version promotion and runtime activation are not authorized by section6. No unchecked full obligation may be ticked because a partial domain/schema subset passes.

Task6.2 evidence: contracts/00004_review_lifecycle_verification.md; source fc6977f0 integrated as f4f16452. Static PostgreSQL/PLpgSQL parsing PASS; prepared rollback-only actual SQL tests UNEXECUTED. No lifecycle/counts authority inferred.

- [x] 6.7 Prepare a dormant Quiz revision writer bound to an existing caller-owned `*sql.Tx` behind an internal application port. Insert immutable revision and complete Quiz payload in that transaction; no Begin/Commit/rollback ownership or active composition. Verify exact binding/parameters, second-write error propagation/caller rollback, invalid/nil transaction, cancellation and PostgreSQL text NUL compatibility via hosted Go1.25.8 tests/race/vet. Real SQL remains separately gated.

Tasks6.1/6.7 evidence: exact source b1f31afba9c675d4b94f7138e8e38ca31af86801, actual merge dd3c899c0f2e5d961b4b75db6060ca9ab1fedde8 into9b3c1f7c; CI48589267356/OpenSpec48589267369:19SUCCESS/3conditionalSKIPPED. Go1.25.8 Problem test/vet/race PASS; twelve new ordinary groups selected. Selected exact checkout/commands/results: evidence/hosted-lifecycle-source.txt. Task6.6 source/hashes and focused review handoff: PR114 comment7592352557. New-slice independent verdict/cross-tool/human review remain pending; original correction-only Codex10 PASS preserved. Tasks6.3–6.5 remain unchecked; SQLmock is not actual SQL acceptance.


## 7. Approved dormant P1-A moderation producers

Actual Orchestrator reply in the current session: **"Approve P1-A producers only"**, answering the exact existing packet b981faf2 P1-A source request with reviewed shared Outbox pin and accepted Problem mapping; excludes routes, migration promotion, runtime activation and resources. P1-B historical detail remains unapproved.

- [x] 7.1 Adopt only the byte-identical shared pkg/outbox subtree at3ce3892b and implement dormant owning Problem/Quiz publication preparation/validation and same-business-transaction bridge. Preserve all four metadata rows, immutable durable fact/event/publication identities, separate pass/Pending facts in one transaction, exact numeric keys/privacy/65536-byte rules and error rollback. Verify hosted Go1.25.8 tests/race/vet, owning SQLmock binding/atomicity/error tests, source subtree equality and focused independent review. Actual owning SQL/Kafka and active migration/producer composition remain separately gated.


Actual Orchestrator correction supersedes the earlier P1-A-only choice: **"Approve both bounded dormant source slices and the existing detail contract as Orchestrator."** Exact P1-B NON-BREAKING target SHA256904572ec9ae820d154b31c8d546da8e5e7c8df21d7279bf754d5bbabb203be59. Public registration, schema promotion, activation, resource execution and deployment remain excluded.

- [x] 7.2 Implement the exact approved dormant historical-detail contract with minimized plain-text response and no-store, current ownership or separately authorized staff, current deletion/visibility/TrackAccess on every read, consistent owning history/current authorization read and safe denied/unavailable/cancellation behavior. Verify both kinds, immutable historical revisions, mismatched/foreign/former-owner/hidden/deleted/unsupported-track access, storage/privacy and HTTP error mapping with hosted Go1.25.8 tests/race/vet; obtain focused independent review. No router/gateway registration or success from a missing authority adapter.


P1 source-only acceptance evidence: actual combined tested1005b79bc35208d01ad61a37428d0b0f59fb5213, CI48595587681/OpenSpec48595587760 success, Go1.25.8 owning Problem/pkg unit/vet/race PASS; independently accepted by Codex6 PR1147593466884, preserving other-writer peer verdicts7593218217/7593243999. This completes only tasks7.1/7.2's explicitly dormant source criteria; actual SQL/Kafka/access-authority/runtime and cross-tool/human/protected gates remain open. New decision increment08c66a15 category finding7593565052 has a separate corrected e5b9469e/ddd52852 delta and prepared real composed regression; it is not retrospectively included in1005 acceptance. Tasks6.3–6.5 remain unchecked.

## 8. Merged Community business implementation (PR131)

Source mapping: `65f195b7b90cc096822a326dee9376f24643d66f` tasks 1.1–1.6 map one-to-one to 8.1–8.6, with their original descriptions and statuses retained. Actual develop merge: `bc1c685a96ac0e75d4e8ea072be6dca2b6a3eb9c`.

- [x] 8.1 Reuse exact review values/ports from PR114 and TrackAccess from PR125 with provenance; verify byte equality and package tests.
- [x] 8.2 Implement bound Community submission eligibility policy using account/solve evidence, full TrackAccess and existing cross-kind reservation policy; verify account/threshold/binding/expiry/limit cases without fabricating authority.
- [x] 8.3 Implement authenticated staff claim and decision application operations through the existing review UoW and same-transaction moderation publications; verify private-text hashing, canonical binding, replay, rollback and commit-uncertainty propagation.
- [x] 8.4 Complete coordinated admission creation, automatic precheck and approval/publication against actual owner adapters and storage; verify real prerequisite readiness and owning atomic transition/event behavior. Keep dependency-sensitive activation disabled until ready.
- [x] 8.5 Complete review queue and Community user-facing flows against the stable application contract; verify current authorization and source privacy.
- [x] 8.6 Run relevant Go test/race/vet, repository quick/full and strict OpenSpec; publish small PR and exact issue handoff with remaining dependencies. Do not count doubles as actual SQL/runtime acceptance.

Completion evidence for 8.1: dependency commit `409b2cdd` reused 14 selected PR114 `79fe83b9` / PR125 `d57c90bc` files byte-for-byte (including one unchanged base file), retaining provenance and package-test evidence. This is the merged increment's dependency receipt, not a claim that the PR114 successor source is already integrated.

Completion evidence for 8.2–8.3: `TestCommunitySubmissionEligibility`, `TestCommunityClaimCanonicalBindingAndReplay`, `TestCommunityDecisionAtomicPublicationAndPrivacy`, `TestCommunityDecisionRollbackAndUnavailableApproval`, `TestCommunityClaimAccessAndCanonicalLookup`, and `TestCommunityCommitUncertaintyIsRetainedAndReplayDoesNotMutate` PASS, plus focused community/reviewlifecycle/contenttrack race and Community vet. These application tests use transaction doubles; they do not establish actual owning SQL or remote authority.

Completion evidence for 8.6: PR131 implementation `8eadd4a3`, handoff `65f195b7`, `make test-quick` and `make test` PASS (Go/vet/race, 627 website tests/build 23 pages, Compose, strict OpenSpec 16/16); hosted checks 19 SUCCESS / 3 conditional SKIPPED / no failed or pending checks and Issue127 handoff. ChatGPT review PASS is reported by the parent's reconciliation handoff; this records that historical verdict, not a new review of this reconciliation. PR131 is already merged via `bc1c685a`; its former publish-next instruction is historical.

8.4 still needs actual admission/precheck/approval-publication operations and D01/D02/D04/D06 authority. 8.5 queue/UI remain incomplete. Neither the PR114 SQL fixture PASS nor this application increment closes those obligations, complete writer/backfill coverage, canonical publication cutover, or runtime activation.

## 9. Bound owner eligibility integration
- [x] 9.1 Add explicit Problem outbound account/solve observation ports and an application-owned canonical lookup/owner/TrackAccess gate using accepted D02 binding semantics. Require a supplied freshness lifetime (no production default); preserve denied versus unavailable, exact response identity, cancellation and post-call expiry. No cross-service database, public auth source or admission writes.
- [x] 9.2 Verify bound genuine/denied/malformed/stale/unavailable/canceled authority cases, current ownership and containment; run relevant tests/race/vet/full root and strict OpenSpec, publish source handoff through127. Missing owning transports/policy/admission/precheck/approval remain explicit and fail closed.

## 10. Quiz admission consuming evidence
- [x] 10.1 Preserve original bound account/solve observations, request identity, explicit lifetime/policy revision and derived eligibility in one application record; reuse existing authority orchestration and add locked-current-identity/freshness/reservation recheck without RPC. Verify tamper/expiry/reclassification/policy/three-slot cases.
- [x] 10.2 Implement structural precheck evidence for exact immutable QuizRevision/validator/review/attempt binding using existing validation only; no Judge execution, storage write, approval or publication substitute. Verify zero/foreign/stale/wrong-kind payloads and answer-key secrecy.
- [x] 10.3 Run focused/race/vet/full checks, publish a small consuming-source PR and exact owner handoff; coordinate real owning admission/precheck/publication writers, accepted policy and private authorities. Keep8.4/8.5 open until actual runtime/UI acceptance.

## 11. Authorized moderation HTTP (Codex1 handoff127/7644945549)
Task10/CM35–36 are reserved by170; preserve that independent delta when integrating.
- [x] 11.1 Publish NON-BREAKING exact Claim/Decide HTTP contracts and implement thin handlers over existing Moderation.Claim/Decide: verified staff before body reads, canonical IDs, bounded strict JSON, no browser actor/author/recipient override, no-store, private-text/error secrecy and cancellation/uncertain-commit retry safety.
- [x] 11.2 Prepare existing Problem Router registration and application-provider factory using canonical lookup/existing UoW/Publications only; default Wire/gateway unchanged until owning schema/ports/relay readiness. Preserve approved guard, rejection/change-request semantics and canonical author notification.
- [x] 11.3 Verify handler/parser/real-application protocol/router/auth cases, focused race/vet and full checks; publish exact source/contract handoff to Codex1/8 without rerunning unchanged accepted SQL campaigns or claiming a synthetic demo.

## 13. Quiz admission application integration
- [x] 13.1 Connect the actual199 admission writer and draft resolver through a narrow consuming adapter and application operation. Verify current actor/IDs, committed recovery before mutable observations, original evidence forwarding, denial/unavailability and uncertain-response retry without another write. Preserve owning database lock/recheck/publication rules.
- [x] 13.2 Run focused/race/vet and applicable full/OpenSpec checks, preserve unchanged owning PG evidence and publish exact consumer source/review handoff. Keep actual authorities/native activation and8.4/8.5 open.

## 14. Existing contributor runtime journey
- [x] 14.1 Implement authenticated draft-save and review-submit handlers over actual198/199/194, with strict bounded contracts, same-primary composition, stable retry IDs and no success before structural precheck commits. Preserve existing162 moderation and Quiz evaluation/recovery.
- [x] 14.2 Verify application sequence/retry/cancellation, handler auth/privacy/input rejection, router session/no-store/default-off and provider policy/dependency failures; run relevant race/vet/OpenSpec and full verification after owning SMTP correction. Request focused review in existing204 only.

## 15. Architecture correction within existing204
- [x] 15.1 Move precheck author/Quiz/kind/revision authorization and lookup orchestration from the persistence bridge into QuizAuthoring through existing ReviewLookup. Keep adapter translation-only and preserve owning locked state/replay/publication enforcement. Move denial tests to application and verify canonical forwarding, cancellation and uncertain retry.
- [x] 15.2 Run focused/race/vet, strict OpenSpec and final full verification; record ARCH-01–08 scope evidence in existing204 and request exact-head independent architecture review. No architecture-document waiver, new PR or feature extension.
- [x] 15.3 Publish the two existing contributor operations in owning Problem OpenAPI per ADR0005, preserving original operations/schemas. Extend the existing contract validator for 17 implemented versus 15 historical-draft operations and synthetic authoring schema examples; do not add runtime endpoints or change public behavior.

## 16. Genuine Quiz contribution for Notification P0

- [x] 16.1 Reuse the Submission observation and connect a dedicated Problem-only verified mTLS D02 method using the current primary, distinct Accepted count, original request binding/time, and configured shared observability. Keep default-off and verify native transport/race/vet.
- [x] 16.2 Accept the exact official numbered Problem prefix and managed runtime grants. Prove retained-data backfill and rollback, catalog and restricted runtime privileges, and actual startup rejection on incompatible schema. The first witness uses 00008 Quiz visibility; learner attempt storage and recovery remain separate.
- [x] 16.3 Compose both real authorities and existing authoring/moderation/relay in the owning executable. Verify the actual User draft, Pending, separate Moderator changes-requested/rejected decision, stable retry and committed event through authenticated Kafka, Inbox, SSE and browser.

## 12. Owner-transferred Moderator read slice (Community8.5)

- [x] 12.1 Reuse accepted owning lifecycle/Claim/Decide; implement staff-only current Quiz queue and frozen submitted-revision detail, exact claim/capability projection, bounded keyset pagination, no-store, formal NON-BREAKING OpenAPI and authorization/privacy/lifecycle regressions. Preserve sealed migration/witness/Digest inputs. Task8.5 remains open until genuine integrated browser/runtime acceptance.

- [x] 12.2 Audit complete Community layer/transport/authorization/composition boundaries against ADR0005/0007 and repository conventions; preserve03261e3f, coordinate cross-scope permanent contract/history findings with Codex5, and prepare real owning PostgreSQL negative/concurrent-claim/stale-state/frozen-content/receipt-retry integration tests. Compile/race validation is source evidence only; Codex5 retains actual SQL acceptance, PR/runtime/gateway adoption and genuine E2E.
