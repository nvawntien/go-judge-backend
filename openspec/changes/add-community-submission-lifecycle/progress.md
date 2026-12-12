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
