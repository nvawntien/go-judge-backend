# progress.md — add-community-submission-lifecycle

## Verified state
- Architecture audit actual developcff795df792ef5da509bf35c2fad01ccd2144cb0 normally merged as1cd48db4; existing204/162 preserved. Root AGENTS/ARCHITECTURE/ADR0005/0007/0011 and Auth/Problem/Submission/Judge references inspected; no module AGENTS found.
- Untouched baseline make test-quick PASS40strict; quiz-architecture-baseline.log under /home/vantien/.cache/astracode-codex7.
- Final Go1.25.8 NODE_OPTIONS=--no-experimental-webstorage make test PASS915frontend/48files/build, Go/race/vet/Compose/40strict; quiz-architecture-contract-final-full.log (final formal-contract tree). Relevant Community/HTTP/container/postgres race/vet and all-strict40/whitespace PASS.
- Existing author/revision denial cases now run at the application boundary; new wrong-kind/review, lookup error/cancellation, no-writer-call and canonical command recovery tests PASS. Original owning precheck/UoW/admission/approval SQL, public transport behavior and no-store/auth unchanged; formal OpenAPI now covers the existing wire operations.

## Concrete finding and correction
- P2 ARCH-03: persistence bridge previously performed current-review lookup plus author/public Quiz/kind/revision authorization. Production denied bad requests, but application mocks could bypass its policy.
- QuizAuthoring now receives existing ReviewLookup, resolves canonical metadata and makes those decisions before invoking precheck. The adapter only maps canonical application input to existing CompleteQuizPrecheck. Provider supplies the same owning primary lookup. No new abstraction, SQL or transaction.
- P2 ARCH-06: two existing authoring routes had only Markdown contracts. Added their owning OpenAPI paths/components, authenticated alternatives, reference-only responses and runtime constraints. Existing15 operations/schemas/security are structurally unchanged; pinned openapi-spec-validator0.7.2 and existing checker PASS17 implemented/15 historical operations plus79 synthetic assertions.
- Owning locked state/binding/replay/precheck/Pending/publication enforcement remains intact. Architecture docs/ADRs were not changed by this correction to waive the defect; inherited Contest architecture text belongs to baseline.

## ARCH scope evidence
-01/03: application policy and inward port dependency;02: named handlers/registration-only Gin router unchanged;04: existing response/metadata/logging/recovery preserved;05: lookup injected by existing primary provider;06: formal owning OpenAPI gap corrected; public behavior/events unchanged;07: Problem in go.work/root verify/CI;08: owning locks/Outbox/auth/migration guards unchanged. This is own-scope evidence, not repository-wide or designated acceptance.

## Remaining status
- Correction SOURCE READY pending exact-head independent architecture review/current CI; no new MERGED/STAGED/DEMO VERIFIED claim. Existing8.4/8.5/Quiz7.2 stay OPEN.
- New feature extension paused for the affected path until architecture correction acceptance. Codex1 D01 native handoffadd6f20a received; Codex9 owns its reported private Auth ARCH04 observability correction before native acceptance; official schema/private native/router/relay adoption remains Codex1/8-owned, not silently imported into this narrow correction.
- Verified normal sessions and five genuine Accepted Moderator Problems remain ready. Original SMTP failure log and subsequent diagnostic verification preserved; external Email disabled; AI deferred; frontend unchanged.

## Next action
- Publish narrow correction in existing204 with exact-head ARCH-01–08 review evidence; after acceptance resume owner-coordinated native integration and the real supported-API/browser journey. No new PR.
