# progress.md — add-community-submission-lifecycle

## Verified state
- Existing178 handler/provider/routes and170 admission evidence are merged. Current162 continuation normally merged develop74fc5daa and141280be319, preserving exact canonical lookup source/tests and original contributor ancestry.
- Current-develop and integrated162 baseline Go1.25.8 make test-quick PASS39strict; quiz-product-baseline.log and quiz-composition-resume-baseline.log under /home/vantien/.cache/astracode-codex7.
- Final NODE_OPTIONS=--no-experimental-webstorage GOTOOLCHAIN=go1.25.8 make test PASS915frontend/48files/build, Go/vet/race, Compose and39strict; quiz-community-product-full.log.
- Focused container/HTTP/community/quiz/postgres race and vet PASS; strict both changes and own whitespace PASS. New nil-pool, guest/no-query, missing canonical review and unavailable-primary/no-private-feedback cases PASS. These are composition/SQLmock checks, not new database acceptance.
- Canonical141 lookup,144 Quiz adapter/event source,162 Quiz provider/routes and shared pkg/outbox3ce3892b remain byte-identical. Original owner PG evidence retained; no unchanged SQL campaign rerun.

## Last session
-12.1: ProvidePrimaryCommunityModerationHandler obtains owning GORM SQL pool once and constructs actual canonical lookup/UoW/publication writer on it, reusing existing ProvideCommunityModerationHandler. No second transaction/repository/grader or active Wire/gateway change.
-12.2: verification above complete; publication/focused material-delta review handoff follows source commit. Existing reviewed1624b24e747 source unchanged.
- New owning handoffs now include precheck9727d587, recovery195bafa2d29 and draft/admission198/quiz-admission. Consume actual callables next; prior missing-writer status is superseded by these source handoffs, not runtime acceptance.

## Broken or unverified
- New provider SOURCE READY only, not MERGED/STAGED/DEMO VERIFIED. PR162 inherited shared Outbox/lifecycle and141 adoption remain independently accepted central dependencies; no broadened144 verdict.
- Codex1 owns official schema/grants/native/Wire/relay adoption; Code2 rollout. Actual Auth/Submission observations and registration still required for admission; five-second lifetime/two-second RPC policy unchanged.
- Task8.4/8.5 and Quiz7.2 remain open. Coding Problem approval guard unchanged. Root/page/API returned503 at initial observation, sent94/7650156577; no current rollout state inferred.

## Next action
- Publish source/review delta and exact constructor handoff, then connect actual owning draft/admission/precheck callables through application boundaries. Do not wait for unrelated Email/Directory.

## Notes for the reviewer
- New consuming source only community_primary.go/test; no owning persistence edits, migration/env/event/CI/Platform changes. Typed claims and no-store/error privacy remain existing handler behavior.


## Codex4 upstream producer composition — 2026-12-12

- Write allocation: Codex11 Issue94/7654618433, limited to Problem composition/provider paths and their tests. Existing PR162 is the intended placement; no new PR, migration promotion, authority transfer or activation is implied. Digest producer paths remain Codex6-owned; Notification consumer remains Codex13-owned.
- Baseline: develop d0bd9de1913b472dbd0b5c20038f27ec70bf17fd; retained local dependency merge of PR1627367594568cb673799b3a26832acf4aeccc4dd27, then current develop ea9faef301d3a2c3cfd6d4524b3284d1055e0fee. Dependency source/review scopes and contributor ancestry are preserved. This is not blanket acceptance of inherited PR114/141/144/162/181 implementations.
- Implemented: ProvidePrimaryCommunityProducer composes the existing same-primary canonical lookup/UoW/publications, problem-notification-v1 registry, shared PostgreSQL Outbox store and shared Runner. App.RegisterCommunityProducer explicitly registers the accepted authenticated routes before Run. Default Wire remains unchanged. The caller supplies the existing supervised sender and approved broker authority; no competing relay, transport, event or permissive fallback is added.
- Lifecycle: relay begins after HTTP server/listener readiness, avoiding early-failure shutdown races. HTTP startup failure cancels the readiness wait. Fatal relay exit initiates service shutdown; every application exit cancels and joins the relay. Existing unrelated gRPC lifecycle behavior is not claimed corrected.
- Initial actual verification: root make test-quick PASS40 strict; inherited container/community/producer baseline PASS; focused container/HTTP/community/producer race PASS. Eight synthetic producer-to-consumer byte roundtrips and fourteen producer transaction/protocol race groups PASS. SQLmock and contract roundtrips are component evidence, not PostgreSQL/Kafka/business/staging acceptance. Final integrated checks are recorded below after execution.
- Real journey remains unverified: genuine DSA Quiz draft/admission/successful precheck must precede moderator claim plus changes_requested/rejected. Ordinary catalog publication is not Community approval. Current official schema/grants, native account/solve authority and reviewed owner writers must be adopted by their owners. Kafka topic/authorizer readback and actual authorized delivery are tracked in Issue111/7654965381 with Codex15/Codex2; no resource or deployment grant inferred from historical fixture evidence.
- Producer/consumer reconciliation: Issue94/7655049315; composition handoff Issue111/7655018501. Task12.2 remains unchecked pending designated exact-head review and complete acceptance. Tasks8.4/8.5 and runtime/business acceptance remain open.

- Final executed verification on committed source6a4cd9bc240f67a607d9da53f394449654149e2d: `NODE_OPTIONS=--no-experimental-webstorage GOTOOLCHAIN=go1.25.8 make test` exit0; all owning Go tests/race/vet, shared contracts/tooling, 915 frontend tests in48files, production build, Compose and strict OpenSpec40/40 PASS (`/tmp/c4-upstream-composition-final-full.log`). Final focused `go -C services/problem test -race ./internal/container ./internal/application/usecase/community ./internal/adapter/inbound/http/... ./internal/adapter/outbound/outbox` PASS; selected owning transaction/protocol race PASS; container/community/producer vet PASS; strict lifecycle change and whitespace PASS. No special lifecycle PostgreSQL fixture launched: its historical bounded resource grant is not transferred to this assignment.
- Published candidate/source-review request: PR162 comment7655118163. No new PR, designated PASS, hosted CI, merge or deployment is claimed. Actual one-time anonymous staging `POST /api/v1/content-reviews/a1000000-0000-4000-8000-000000000001/claim` with `{}` returned HTTP404; this establishes neither authenticated access nor a business event. Native Problem authenticated supervised-sender/helper binding remains missing; reuse pkg/outbox ProcessSender/ServeSender after Codex11/15 supply the approved broker profile.

- PRODUCER-R01 correction `421118b194475e0c7016c67004327d18d11ad0c1` on develop `fed95329`: active-RPC regression failed before the fix (`/tmp/c4-r01-before.log`), then passed with independent HTTP/gRPC drain, bounded force, both-listener readiness, and relay cancellation/join. Final `make test-quick` (OpenSpec 40/40), focused container/Gin/gRPC race, and shared Outbox subprocess race tests passed. The preceding shutdown revision passed full `make test` (915 website tests and production build). Review and adoption are tracked in PR162 comment7655273845 and Issues94/111 comments7655266796/7655266357.
- Existing real PostgreSQL producer receipt for PR114 `9eb664ed` (PR114 comment7624361117), Quiz writer receipt (Issue127 comment7650322705), and real-broker consumer receipt for PR177 `67aab4dc` (PR177 comment7655031764) remain scoped to their original fixtures. The correction has no fresh combined producer-to-consumer or staging witness. Exact-source producer fixture re-enrollment, official Problem schema and restricted grants, accepted #204/D01/D02 native contributor composition, and approved authenticated Kafka profile remain open.
