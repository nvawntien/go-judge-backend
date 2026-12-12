## 1. Contract and reuse
- [x] 1.1 Record NON-BREAKING early API, pending owner decisions and doc impact; verify strict OpenSpec validation.
- [x] 1.2 Import exact reviewlifecycle and contenttrack bytes in separate reuse commit with provenance; verify blob equality and reused package tests.

## 2. Bounded application
- [x] 2.1 Implement safe published read and trusted actor/current TrackAccess checks with DSA containment; verify read/access/secrecy tests.
- [x] 2.2 Implement exact immutable revision evaluation and owning atomic attempt/result + existing event intent port; verify valid/stale/invalid input tests.
- [x] 2.3 Implement same-attempt durable replay contract, binding conflicts and sanitized failure behavior, cancellation guards and distinct public/internal identity association; verify replay/revision/restart-double/rollback tests.

## 3. Evidence and handoff
- [x] 3.3 Correct ChatGPT account-scope finding: bind QuizPractice to existing AuthProvider identity/loading scope, cancel stale work and clear attempts/results on account/session transition; verify one focused account-switch regression and existing frontend checks/CI.
- [x] 3.0 Parent-owned initial Quiz UI only in website/src/features/quizzes/** and website/tests/quiz-practice.test.ts: use actual shared API client and amended GET/POST contract, preserve attempt ID and selection across uncertain retries, show correct_option/explanation only after committed answer; no route/flag/env/mock activation. Verify parent-reported focused frontend tests/typecheck before ticking; agent waits for UI-ready before combined full make test.
- [x] 3.1 Cover all delta scenarios including expiry, publication loss, malformed IDs/options, secrecy, changed revision, replay/conflict and missing runtime; run Problem module tests/race/vet and shared tests.
- [x] 3.2 Run full make test and strict OpenSpec, record evidence/limitations in progress.md, commit authored work and leave clean tree; verify status and commit scopes.

## 4. Bounded dormant HTTP adapter
- [x] 4.1 Add unregistered concrete Gin detail/answer handlers in services/problem/internal/adapter/inbound/http/handler/quiz only, wrapping exact application Read/Evaluate methods; verified pkg/auth claims only, zero premium expiry, strict canonical IDs/three-field JSON with 1 KiB limit, fixed registry mappings, no-store and pre-success cancellation guard.
- [x] 4.2 Verify real-handler httptest coverage of identities/spoofing, strict input rejection before invocation, error privacy, output projection, same-actor binding and cancellation; run focused handler/service tests/race/vet and full make test; record actual evidence and commit source without runtime activation.

## 5. Practice page integration
- [x] 5.1 Mount the existing QuizPractice at /quizzes/[id] using AppShell and existing AuthProvider; add a sign-in return link and show honest API-unavailable states without mock content. Verify the real page through the shared API client with safe detail, committed feedback, guest and unavailable cases.
- [x] 5.2 Consume now-available typed verified Claims.PremiumUntil in the Quiz handler; test read/answer propagation and preserve raw-header rejection and DSA containment for premium users/staff.
- [x] 5.3 Run focused frontend/handler checks and full make test on current develop integration; record evidence and request focused exact-commit ChatGPT review. API registration and owning schema promotion remain Codex1-coordinated prerequisites.

## 6. Owning runtime composition
- [x] 6.1 Normally merge current develop/PR144, preserve exact owning adapter/source/provenance and reconcile only owned Quiz artifacts; verify integrated baseline and source equality.
- [x] 6.2 Add concrete Problem provider using owning GORM SQL pool→NewQuizEvaluation→quiz.New→quizhttp.New, and optional Router constructor/registration for exact GET/POST with existing verified auth/no-store. Keep default Wire provider and gateway unchanged until actual schema/publication readiness; verify real router/auth/HTTP service flow and disabled defaults.
- [ ] 6.3 Run relevant tests/race/vet/full root and applicable hosted CI, preserve unchanged144 PostgreSQL evidence, document precise owning activation steps and request focused material-delta review.

## 7. Producer-owned Quiz history (Issue135)
- [x] 7.1 Supply concrete NON-BREAKING original-byte/key/SHA256, stable-identity, commit-safe bounded recovery and explicit coverage contract to Codex4/8; preserve existing event and producer ownership. Verify against accepted144 event seam and Submission182 recovery.
- [ ] 7.2 Consume Codex8 owning capture/reader and Codex1 native/schema adoption; verify Quiz-to-Learning actual commit/recovery overlap and monotonic credit, without synthetic demo substitutes.
