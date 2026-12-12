# progress.md — add-contest-reminder-client

## Verified state
- Branch feature/add-contest-reminder-client; 0/6 tasks, every checkbox unchanged. Proposal Gate1 PASS30a47883; bounded E02/E03/E04/E05 and E01 source authority only. Full Apply/lifecycle remains gated.
- Accepted E02/E05 runtime d07bf16d (REM-R01 PASS), E03/E04/E05 f2437072 (independent PR1107548834793), later6b6f286c/CI48494863267 (21successes/3conditional skips) and concurrence f2436c5f preserved.
- Exact r2 candidate/promoted proto08309cdfcc07e4959ccb30bda488a685155a23143a4a947029f096047c23a383 has Codex5 concurrence7592072500 and actual Orchestrator protocol/security-design plus bounded source approval7593192769. Historical5c1cf02c and shared interfaces unchanged;64 static vectors retained.
- Generated-only source0ffc3519 contains two Go files matching original hosted artifact16428273026 byte-for-byte: b7f0876487be26adc5ac24b9905e68134b75d81f07d544652bc75ed9082cb0b4 and40f04516d5be352a3aecff626bb99bd9dcdfaa64d8a5ad75f7a06143cd454a9c.

## Codex13 native client
- Added the single Notification private Contest adapter against the pinned r2 clients already retained at ca48fc68. The adapter validates exact binding, grant and independent outcome authority after a bounded verified-TLS call. E02 accepts all five r2 deferred categories without treating a hint as a grant.
- Go 1.25.8 Notification full module race and vet passed. New cases exercise exact nanosecond binding and cutoff, Observe and Seal intent, durable outcome echo, cancellation and safe status handling. The real Contest listener, durable in-app commit/fence, and end-to-end evidence remain open.
- Integration should selectively use these commits and the retained r2 generation handoff. No generated files, shared contract bytes, migrations or E01–E06 receipts changed.

## Last session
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
- E01 still needs designated review, current-develop generated source integration, owning server conformance and private runtime acceptance. Local adapter tests do not establish server readiness.
- E03 requires reviewed same-transaction ReminderID/source/event/schedule alias binding, atomic fact/both-channel obligations/aliases/disposition and precision preservation despite pgx microsecond truncation; Kafka topic/partition/generation validation and cancellation/join plus registered authorized SQL/Kafka tests remain.
- Event ordering does not supply current Contest revision; ReminderAuthority owns obsolete-revision rejection. No event authorizes a channel.
- E04 requires locked immutable delivery/attempt binding and owner/generation CAS, atomic unique inbox plus winning EFFECT_COMMITTED, and actual commit cutoff/skew/cancellation proof. DeadlineBarrier.Admit supplies a duration only.
- RecoverPrimary requires same-fence owning-primary resolution and proven old-writer exclusion before EFFECT_NOT_COMMITTED. Lost COMMIT/stale fence/lock-cutoff/rollback PostgreSQL fixtures require separate registration/authority.
- Reserved00004 shared recovery migration still requires actual Codex1/Codex9 field/port reconciliation (Issue94 comments7592589550/7592641038); no authoring/promotion here. Foundation F-READY/full Apply, Contest/security, actual SQL/clock/fencing/joint acceptance remain; email separately requires SMTP Archived.

## Next action
- Root integrates the immutable evidence-only correction, checks actual combined hosted CI and requests QA6 in PR110. No repeated generation or accepted-source review required solely for missing metadata.
- Continue bounded E01 adapters only with exact source authority and coordinated native/shared adoption; E02–E05 owning persistence/fence/deadline and joint Contest recovery acceptance remain open. No quick/full under shared-host hold; no task completion inferred from skipped tests.
- E06 draft handoff.md preserves exact sources/CI, bounded Contest SQL evidence, joint checklist and owner decisions; E06 and prerequisites remain pending. No merge/staging/archive/activation claimed.
