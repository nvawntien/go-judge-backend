## Context
Read docs/codebase/ARCHITECTURE.md, FLOWS.md, DATA.md and DEVELOPMENT.md; ADR-0005 and ADR-0007 govern contracts and containment. Community lifecycle values are dormant, not publication authority. No architecture files outside this change are edited.

## Decisions
Reuse all domain/reviewlifecycle files byte-for-byte from origin/feature/add-community-submission-lifecycle at 79fe83b9d0e9e98f3723ed37821dca16e3476081. Reuse all pkg/contenttrack files byte-for-byte from PR125 source d57c90bc3e79fae6e110356296f9e53b9139b0ed. A separate reuse commit contains only those files; provenance is in reuse.md.

Read uses an owning authoritative snapshot with publication and classification. Evaluation runs under an owning transaction, locks publication/revision against hide/delete/replacement, and serializes globally unique attempt IDs across all actors/Quizzes. TrackAccess is reevaluated inside the transaction callback. A new answer must match the current revision. A replay must match the saved binding and validate its authoritative historical immutable revision, while checking current publication/access; a newer published revision does not change the saved outcome. Reads use explicit DTOs; post-answer results explicitly project correctness, correct_option and explanation from the exact graded immutable revision only after confirmed commit/replay. No domain objects are serialized.

The port's transaction returns success only after commit; InsertAttemptAndEnqueue MUST atomically persist the result and enqueue the existing event through the owner's existing Outbox. No new event, relay, ledger framework or Outbox is implemented. An ambiguous commit returns unavailable; only the same attempt may resolve it on the primary. All internal errors map to fixed safe sentinels.

## NON-BREAKING early client contract
See api-contract.md: additive candidate endpoints and JSON shapes for Codex4. No route is registered. No event schema, gateway, proto or existing business-code changes.

## Pending owning decisions and activation blockers
1. Community/Problem owner must define the authoritative Quiz publication pointer and deleted/hidden checks, including serialization with hide/delete/replacement. Existing coding-Problem visibility cannot be assumed to authorize Quizzes; approved review is not publication.
2. The existing public/internal identity association is recorded below; the owner must implement its authoritative read together with immutable revision persistence, classification and historical revision retention. The application requires these facts but does not invent author/moderator publication policies.
3. Persistence owner must provide primary-backed atomic attempt/result + existing Outbox intent, unique attempt identity, ambiguous-commit recovery and restart/concurrency evidence under the existing event runtime. This checkout supplies no such Quiz adapter.
4. Trusted authentication and premium middleware readiness remain external prerequisites. DSA-only checks remain active regardless of TrackAccess's staff or entitlement result.

## Risks / Trade-offs
Offline doubles establish application behavior only. They cannot prove transaction locking, durability, event delivery or runtime access enforcement. Runtime remains disabled with no composition root or router edits.

## Doc impact and migration
All documentation for this bounded increment stays in this change (api-contract.md, reuse.md and progress.md). No migration/deployment. Before runtime activation the owning changes must update architecture/data/contract indexes and verify router/gateway parity and database acceptance; these are explicitly outside this increment.

## Authorized parent-owned UI scope
The parent alone may add initial UI source/tests in `website/src/features/quizzes/**` and `website/tests/quiz-practice.test.ts`. Use the actual shared API client and amended contract. Retain one attempt ID and selection across uncertain retries; expose correct_option/explanation only after confirmed answer success. No route, flag, env or mock activation. Quiz backend agent does not edit these paths. Task 3.0 stays unchecked until parent supplies focused frontend tests/typecheck evidence. Combined full make test waits for explicit parent UI-ready to prevent overlapping .next/test runs. This authorization extends the bounded change documentation scope only as stated.

## Existing public/internal identity association and cancellation
Snapshot carries public QuizID (`quizzes.id` / `review_contents.quiz_id`) and internal ContentID (`review_contents.id`) separately. The requested public ID must match Snapshot.QuizID; current and retained historical QuizRevision.ContentID must match Snapshot.ContentID. These IDs need not equal. No schema change. Entry, storage/callback and pre-success cancellation guards suppress output even for adapters which ignore cancellation; an ambiguous/canceled commit retries the same attempt identity on the primary and never discloses feedback until a confirmed retry succeeds.

## ChatGPT account/session correction
QuizPractice reads the existing AuthProvider user/loading scope. Auth reconciliation unmounts the previous practice state; account ID + Quiz ID key the authenticated practice session. Layout-effect cleanup cancels reads/submissions on retirement before the new account can paint. Unknown attempts/results and selection are never reused across accounts or same-account sign-in transitions. Guests may read published DSA detail but do not submit answers through this component. Server authentication/TrackAccess remains independently authoritative. One focused account-switch regression covers in-flight abort, stale feedback suppression, fresh attempt identity, and cleared feedback through authentication reconciliation. No AuthProvider, session framework, API contract or backend port change.

## Authorized bounded HTTP source increment (NON-BREAKING)
Add only unregistered Gin handlers and tests under `services/problem/internal/adapter/inbound/http/handler/quiz/`, plus this change's tasks/design/progress. A narrow interface matches the existing application Service Read/Evaluate methods exactly; no grading, persistence or Outbox is duplicated. `api-contract.md` remains authoritative. Responses use existing application DTO projections and pkg/response codes/envelope; all paths set Cache-Control: no-store. A canceled request cannot emit successful content/feedback even if the application double ignores cancellation.

Actor identity comes exclusively from pkg/auth.GetClaims(c); guest GET uses the zero actor, POST requires valid canonical nonzero UserID and supported role before reading its body. Raw headers, cookies and body identity never authenticate. Claims currently has no PremiumUntil: pass zero expiry and preserve application's DSA-only containment. Future verified entitlement propagation belongs to Codex4; shared claims are unchanged.

NON-BREAKING request hardening: POST accepts at most 1024 bytes including whitespace, only one JSON object with exactly quiz_attempt_id, revision_id and selected_option. Token parsing rejects duplicate/unknown keys, null/missing values, noncanonical/zero UUIDs, noninteger/out-of-range options and trailing bodies before application invocation. Oversize and malformed requests map to existing 40001, never a new code. Path quiz_id is canonical/nonzero too. POST authentication precedes parsing. No router, composition, gateway, proto, migration, platform, frontend or shared-auth changes; source tests do not establish live routing or owning SQL acceptance.

## Practice page integration (NON-BREAKING)
The final-sprint continuation authorizes website/src/app/quizzes/[id]/page.tsx, existing QuizPractice and a focused page test. Follow existing AppShell/useParams conventions. The page calls the existing shared API client and offers the existing /login?next= return flow; missing API deployment displays an unavailable state without synthetic questions or grades. This frontend route does not activate a Problem API route, database migration or gateway mapping. Historical bounded-increment exclusions above remain descriptions of those earlier increments.

Current develop now carries Codex4 verified Claims.PremiumUntil. The handler passes that typed value unchanged alongside verified identity/role for both operations; it still never reads entitlement headers. This is propagation only: the application retains server-side TrackAccess and temporary DSA containment for every role. HTTP registration, migration allocation/promotion and public gateway compatibility remain coordinated with Codex1/Codex8, not inferred from a page build.

## Historical practice recovery (NON-BREAKING)
Owner-authorized Issue135 extension: quiz-practice-recovery.md specifies bounded recovery on the existing QuizEvaluation, preserving original event bytes and AttemptID Kafka key/subject. A commit-held counter/reference in the existing answer transaction prevents late-commit cursor loss. No current visibility join or regrading can revoke earned correct DSA credit. Codex8 owns capture/storage/reader, Codex1 schema/native registration, Codex4 existing decoder/projection. Capture cutover coverage is explicit; this contract does not activate or implement those owner dependencies.
