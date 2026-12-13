Follows: ADR-0005, ADR-0007

## Why
Quiz clients need a stable safe contract while the owning Community lifecycle and persistence remain separate work. This authorized increment implements dormant application behavior, without claiming runtime readiness.

## What Changes
- NON-BREAKING proposed published Quiz read and authenticated single-answer contract.
- Reuse immutable four-option QuizRevision and shared TrackAccess exactly from recorded source commits.
- Add bounded application use cases with owning atomic attempt/result + existing event outbox port, and meaningful tests.
- Preserve DSA-only containment and fail closed with absent dependencies.

## Capabilities
### New Capabilities
- `quizzes`: safe published reads and revision-bound durable answer evaluation.
### Modified Capabilities
None.

## Impact
This change's artifacts, new Problem quiz use cases/tests, explicitly authorized byte-exact reuse files, and the parent-owned initial UI paths authorized in design.md/task 3.0. No other Community, Notification, platform, router, proto, migration, deployment or CI changes. No production activation or PR publication. Existing Quiz event schema is unchanged.

## Final-sprint continuation
The owner-authorized next increment mounts the existing practice UI at /quizzes/[id], adds the existing sign-in return flow, and passes the now-available typed verified entitlement expiry through the handler. Scope and verification are in tasks5/design; no API registration, gateway, shared navigation, schema promotion or other-owner source changes. Existing earlier-increment exclusions above describe the original bounded implementation.

## Authorized historical recovery extension
The final-sprint directive adds the producer-owned recovery contract in quiz-practice-recovery.md and task7. Preserve the existing Quiz event/Outbox and original immutable evidence; no new infrastructure, public operation or cross-service reader. Owning implementation and native activation remain separate dependencies.
