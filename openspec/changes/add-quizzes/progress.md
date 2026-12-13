# progress.md — add-quizzes

## Verified state
- Recovery branch codex7/quiz-recovery-contract based develop4335c060, clean baseline NODE_OPTIONS=--no-experimental-webstorage GOTOOLCHAIN=go1.25.8 make test-quick PASS35strict; quiz-recovery-baseline.log under /home/vantien/.cache/astracode-codex7.
- Initial/final openspec validate add-quizzes --strict and own-delta whitespace PASS. Final merged all-strict validation PASS39items; quiz-recovery-final-strict.log records actual output. No application behavior changed.
- Contract inspected against accepted144feb766eb quiz_evaluation_event.go/receipt transaction and Submission182 original-byte recovery contract. Original Kafka key/subject is AttemptID, not public QuizID.
- PR133 reviewed9ef69eae is MERGED e5b29b21; its account/session correction is preserved. Historical application/UI test evidence remains in that accepted PR, not superseded by this documentation increment.

- Normal develop merges preserve original recovery contract bytes and accepted parent143/155 requirements/tasks.143 MERGED56ad46b1;155 MERGEDb859c0ce after22green checks/compatible reviewed source. Only own OpenSpec document conflicts resolved.
- Existing Learning practice decoder matches AttemptID key/subject and public Quiz item; GOWORK=off Go1.25.8 decoder race tests PASS.

## Last session
- Task7.1 publishes original-byte/key/SHA256/private bounded reader shape, commit-held cursor capture, replay/rollback behavior, monotonic credit and explicit cutover coverage. Existing QuizEvaluation remains the owner; no new event, grader, service or relay.
- Task7.2 remains open: actual capture/reader/schema/native integration and genuine Quiz-to-Learning verification require owning source and runtime.

## Broken or unverified
- Contract SOURCE READY only. No new reader, capture schema, service route, migration promotion, staging or real demo claimed.
- Codex8 owns reader/capture and actual draft/admission/precheck/approval; Codex1 owns shared Outbox/lifecycle adoption, official schema and native registration; Codex2 rollout.
- Current develop lacks pkg/outbox; narrow144 Quiz PASS cannot silently accept its inherited stack. Concrete central adoption request1277646712173.

## Next action
- Supply exact contract commit through135 to Codex4/8/1; consume actual owning implementation, then verify original-byte overlap and genuine learner credit.

## Notes for the reviewer
- Documentation-only additive contract within existing Quiz change. No implementation, event schema, gateway, CI, Platform or production source edited.
