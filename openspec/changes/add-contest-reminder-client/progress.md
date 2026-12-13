# progress.md — add-contest-reminder-client

## Current implementation
- E01 passed in [PR #110](https://github.com/nvawntien/astracode/pull/110). Pinned generation, complete native binding, same-attempt recovery and paired loopback mTLS are recorded below.
- E03 uses the schema 5 alias writer tested by TestReminderIntakeExactAliasesSQL at 5644c8c6 in [PR #217](https://github.com/nvawntien/astracode/pull/217). [PR #227](https://github.com/nvawntien/astracode/pull/227) adds default-off intake and TestReminderClaimRebalanceAfterCommitReplaysWithoutDuplicateChannels. Live intake remains unverified.
- E02 now includes first-attempt admission before authorization. Only the transaction that created the fence initiates Authorize. Restart observes the original undecided binding. TestBeginInAppObservesOriginalAttemptAfterRestart, TestBeginInAppRejectsUncertainOrUnboundAdmission and TestFirstInAppUncertainCommitReturnsNoFence passed under race detection. The corrected official Delivery fixture at 63abd3a8 passed all three PostgreSQL groups including competing aliases, lease expiry and no effects. The preceding 8b852584 run passed admission but exposed a due Email sibling in the following group. Both runs cleaned up. E04 primary recovery checks the existing grant, alias and Inbox winner in TestInAppPrimaryReaderRecoversOnlyLinkedWinner with a transaction double. Actual SQL fencing, rollback evidence and strict commit bounds remain open. E05 and E06 await that verification. Physical execution stays disabled.

## Decision recovery
- TestRecoverInAppSealAndLostReply and TestInAppDecisionProjectionCAS passed under race detection. The adapter checks the exact existing fence before explicit seal, allows only higher revisions over deferral and stores no decision for UNKNOWN. The schema-five projection does not reconstruct native category, retry hint or observation time. Full recovery still depends on Contest. The official schema-five fixture at 3f6393cc passed all three groups including replay of a committed seal, rejection of a conflicting grant and preservation of the original fence. Cleanup took 18.36 s. Keep E02 open for full durable and joint recovery. No physical launch or replacement is enabled.

## Deferred reevaluation and reporting
- TestReevaluationRequiresObservedDeferredDecisionAndOriginalWorker and TestReportAndAcknowledgeRecoversLostLocalCommit passed with race detection. The first run exposed a retry deadline being collapsed into unavailable. The caller now preserves that safe local result. The SQL case uses synthetic existing outcome history. It does not test physical execution, the E04 deadline barrier or a remote Contest server.

- At f138120f all three PostgreSQL groups passed, including deferred_to_grant_and_durable_report. The owner accepted this scope in PR #231. A real paired recovery remains open.

## E04 atomic effect and primary recovery
- TestReminderCommitRequiresAcknowledgedRollbackAndFreshFence passed nine race-tested cases with transaction doubles. The schema-five fixture helper stages all four writes, rolls back the Inbox effect and checks fenced abort closure. It has not run on PostgreSQL in this change. No positive commit path is exposed. [Proposed deadline semantics](design.md#proposed-adr-0014-amendment-for-owner-review) require an explicit decision. The strict ADR-0014 rule remains in force.

- TestDeadlineHeadroom and TestDeadlineProbeRefusesUnboundedOrCancelledCall passed under race detection. TestInAppExecutionDisabledEvenWithPositiveBarrier still rejects execution. The SQL probe cases require the isolated schema-five fixture. No measured commit or cancellation guarantee exists yet. E02 and E04–E06 remain open.

## Historical source checkpoints
- Accepted E02/E05 runtime d07bf16d (REM-R01 PASS), E03/E04/E05 f2437072 (independent PR1107548834793), later6b6f286c/CI48494863267 (21successes/3conditional skips) and concurrence f2436c5f preserved.
- Exact r2 candidate/promoted proto08309cdfcc07e4959ccb30bda488a685155a23143a4a947029f096047c23a383 has Codex5 concurrence7592072500 and actual Orchestrator protocol/security-design plus bounded source approval7593192769. Historical5c1cf02c and shared interfaces unchanged;64 static vectors retained.
- Generated-only source0ffc3519 contains two Go files matching original hosted artifact16428273026 byte-for-byte: b7f0876487be26adc5ac24b9905e68134b75d81f07d544652bc75ed9082cb0b4 and40f04516d5be352a3aecff626bb99bd9dcdfaa64d8a5ad75f7a06143cd454a9c.

## Generation evidence
- Reproduced the required contract baseline failure: ValueError missing evidence: None for contest-reminder generation_evidence. QA6 finding PR1107593690140 accepted; validator enforcement preserved.
- Inspected actual initial generation48596605413/job149330877433 (head76cbbab9, checkout5e57dc81) and successor48598079417/job149336232078 (head0ffc3519, checkout2c38b71e). Both passed pinned Go1.25.8/protoc36.1/plugins1.36.11+1.6.2, repeated byte equality and generated Go compile. Successor also compared committed bytes.
- Downloaded actual original artifact ZIP read-only; SHA2561ac1c4fc309c9b776671c33a49d1e87712f5ac6ce629523fcdcea0089bbad6d7 matches hosted metadata. Both archived Go files equal committed outputs. Added only namespaced reminder.native-r2-generation receipt and its contract-set reference, plus this progress correction.
- Permanent validate-contracts.py PASS after correction. Initial validate-lifecycle.py then exposed this existing progress exceeding40lines; condensed it while preserving acceptance/evidence and pending gates. Final permanent contracts/lifecycle,75validator tests, strict child OpenSpec and git diff --check PASS; no runtime acceptance inferred.
- No generated/proto/runtime/migration/validator/task changes, local generation/Go/build/resource execution or activation. Original dirty E01 worktree preserved. New hosted combined checks and independent QA remain required.

## Earlier accepted evidence
- E02 lost seal reply: one same-binding OBSERVE, existing2s/call and5s/operation bounds; conflicting/denied/stale fences stop.20focused tests/146passes/no skips, package race/vet, contracts/lifecycle59, strict OpenSpec23/23 PASS; old-source regression reproduced.
- E02/E05 correction rejects UNKNOWN with observed-at authority and validates UTC native timestamp bounds, including offsets/nanoseconds. Sourcea046ffbc/CI48590526772:21successes/3skips; tested merge571e2197 into9b3c1f7c; Notification unit/race/vet,75validator tests, strict child/gofmt/whitespace PASS. Focused review7592494581 retained as pending.
- E03 projects decoded fact plus producer ReminderID into logical plans; normal/catch-up targets shared per channel, revisions distinct, expired replay has zero obligations.11tests/22passes/no skips, Kafka/base/reminder unit/race/vet, contracts/lifecycle59, events/archive206/1, strict23/23 PASS; offset-overflow regression reproduced and frontier cancellation/revocation/replay tested.
- E04 earlier caller/cutoff admission,2s calls, exclusive equality and read-only primary recovery preserve old evidence.11tests/26passes/no skips; Notification unit/race/vet PASS with four SQL skips; contracts/lifecycle59, events/archive206/1, strict23/23 PASS; both regressions reproduced. ExecuteInApp disabled.
- E05 nonterminal SEAL_NO_GRANT rejected; lost seal OBSERVE may remain unresolved.36Attempt/InApp tests/196passes/no skips, Notification unit/race/vet (four SQL skips), contracts/lifecycle59, strict23/23/gofmt/whitespace PASS; old-source regression reproduced. Covers retry hints, report conflicts, late cancellation and terminal report replay.
- Hosted474e4aff Notification unit/race/vet CI48283980468 and strict OpenSpec48283980464 PASS; these are separate from SQL/physical/runtime acceptance. Initial missing jsonschema was resolved with isolated temporary venv.

## Broken or unverified
- E01 mapping/client/server adapter/private conformance and independent QA6 remain pending. Native generation proof does not complete E01 or establish protocol/private transport/runtime readiness.
- E03 requires reviewed same-transaction ReminderID/source/event/schedule alias binding, atomic fact/both-channel obligations/aliases/disposition and precision preservation despite pgx microsecond truncation; Kafka topic/partition/generation validation and cancellation/join plus registered authorized SQL/Kafka tests remain.
- Event ordering does not supply current Contest revision; ReminderAuthority owns obsolete-revision rejection. No event authorizes a channel.
- E04 requires locked immutable delivery/attempt binding and owner/generation CAS, atomic unique inbox plus winning EFFECT_COMMITTED, and actual commit cutoff/skew/cancellation proof. DeadlineBarrier.Admit supplies a duration only.
- RecoverPrimary requires same-fence owning-primary resolution and proven old-writer exclusion before EFFECT_NOT_COMMITTED. Lost COMMIT/stale fence/lock-cutoff/rollback PostgreSQL fixtures require separate registration/authority.
- Reserved00004 shared recovery migration still requires actual Codex1/Codex9 field/port reconciliation (Issue94 comments7592589550/7592641038); no authoring/promotion here. Foundation F-READY/full Apply, Contest/security, actual SQL/clock/fencing/joint acceptance remain; email separately requires SMTP Archived.

## Integration checkpoint
- Reconciled develop 182d4a4a with PR110. Preserved the frozen interfaces and native outputs. Restored the private client and recovery from fd60c50f at 5f5ac77d and Contest server from 47f85f29 at ed714a8d. Moved only the generation receipt position for sibling PR compatibility.
- Go 1.25.8 race passed for Notification reminder, outbound gRPC, inbound Kafka and domain entity. Contest requires GOWORK=off outside the root workspace. Its standalone readonly race suite and vet passed.
- Disposable TestPairedR2 / TestR2Client overlay crossed actual client and server binaries via loopback mTLS for both channels. Unknown, authorization, same-grant resolution, repeat NOT_STARTED report and evidence recovery passed with an in-memory transaction double.
- Full make test passed with 921 website tests and strict OpenSpec 40/40. Permanent contracts and lifecycle passed. No durable deployment, real clock bound, authorization to activate or E01–E06 completion inferred. Retain handoff.md and all disabled channels pending full prerequisites.

## E02 restart with a durable local outcome
- At 106c41eb the isolated TestDurablePair and TestRecoveredClient overlays used the real Contest authority and Notification report path over mTLS with separate PostgreSQL databases. One reply was discarded after Contest stored the result. One OBSERVE recovered that outcome. A restarted client reloaded its original binding and observed the stored result without another report. One attempt, one synthetic Inbox winner and one durable acknowledgement remained. Cleanup verified. The fixture reconstructed the binding explicitly and did not execute a physical effect.
- ResumeInAppReport now performs that restart lookup using the original fact and locked attempt, with no new authorization. TestResumeInAppReport passed twelve race-tested cases including conflicting history and uncertain acknowledgement. Abort recovery accepts only a recorded, linked negative outcome. E04 execution remains disabled.
