# progress.md — add-notification-email-delivery

## Prior SMTP regression
- Separate worktree codex9-smtp-readiness / branch codex9/fix-smtp-paused-readiness from actual develop544521e8; scope limited to SMTP tests and this progress. Accepted SMTP102/Email108 and196 process-disappearance classifier remain unchanged.
- Issue107/7650473386 original consumer failure preserved verbatim in /home/vantien/.cache/astracode-codex9/smtp-readiness/original-quiz-submission-final-full.log. SHA256021807d7902fbadf5bcac0ada60b3f2a850b18cb38e3d8cc3262edf86c1cb905 matches original. It records data_deadline readiness failure after3s, without attempt return or relay failure evidence.
- Unmodified Go1.25.8 TestSMTPAdapter -count=1 PASS once,baseline-mail.log. This does not clear the original full-test failure or identify its trigger.

## Last session
- D03/D05 controlled regression: actual SendBounded missing-helper completion=ErrUnavailable; dispatch gated until its original2s context expires=ErrDeadline. Old readiness wait masks BOTH as child-never-reached-relay after3s. Both regressions FAILED against the extracted unchanged wait,controlled-old-wait.log.
- Test-only correction observes attempt completion and relay termination during the same3s readiness window. Sanitized category/caller state/elapsed time identifies early completion; relay diagnostics expose only failure boolean/command count,never raw error/commands/body. No deadline retiming or production code change.
- Go1.25.8 focused -race -count=1 PASS8.221s: TestSMTPPausedReadinessReportsEarlyReturn,TestSMTPPausedReadinessFailuresStayPrivate,TestSMTPAdapter(all actual child outcomes,paused greeting/data cancellation/deadline,parent_SIGKILL,controller,earlier bounds),TestSMTPProcessStatusGone. Log focused-correction.log in the same evidence directory; no new skips/retry-until-green.
- Owning mail go vet PASS; openspec validate add-notification-email-delivery --strict --no-interactive PASS; git diff --check PASS. Two-second deadline,one-second process observation,SIGSTOP/PID/kill/reap/orphan/socket assertions unchanged. Full root suite intentionally not rerun for this bounded diagnostic delta.

## Broken or unverified
- Original Codex7 underlying trigger remains UNPROVEN: no logged completion/relay result distinguishes expired dispatch from launch/protocol failure. Controlled expiry is a regression cause,not an attribution to the original run. This correction removes the diagnostic mask; it does not claim the startup flake is repaired.
- Need evidence from a failing run on instrumented source before any timing/startup redesign. No external ChatGPT PASS,hosted CI,root-full success,merge,staging or external SMTP activation claimed for this delta.
- Existing schema/private native/managed grant/helper packaging/SMTP secret and authorized-recipient prerequisites remain their owners'. External Email remains disabled; no task checkbox/receipt or runtime security change.

## Historical sidecar handoff
- Main coordinates source review/integration and one instrumented consumer verification; inspect the actual early completion category/relay report if failure recurs. Do not infer timeout or widen budgets from a passing focused run.
- Keep196 classifier and production runtime untouched. No GitHub message/PR/merge is authorized in this sidecar.

## Delivery integration
- Reconciled retained c1010385 with PR110 d459ee5f and develop 182d4a4a. Preserved the historical c7523764 delivery receipt (#97 comment 7656381567), 9f9a50c0 shared intake evidence, and existing managed guard checks. Earlier version evidence stays bound to its original source.
- Reuse the official 00005 migration, narrow grants, explicit schema pin, release validation, same-attempt recovery and opt-in worker. PR108 and PR102 are merged. This follow-up preserves the released migration prefix and disabled defaults. No credentials, deployment or external SMTP.
- At 668ef401 the Notification race suite, vet and disposable TestOfficialEmailDeliverySQL and TestReminderIntakeExactAliasesSQL passed. At 50a4e989 the additional managed test failed on the nominal grants. Reconciliation had removed SELECT on the evidence table. The supervisor verified cleanup.
- At 5644c8c6 explicit evidence SELECT restored managed readiness. Official PostgreSQL 15.6 migration prefix 00001–00005, both delivery tests and TestManagedDeliveryRoleSQL passed with zero skips and verified cleanup. The latter rejects missing read/report access, broad insert and mutable attempt ID. Previously released migration bytes are unchanged.
- The executable and probe default to schema 5 for new releases. Schema 4 remains an explicit compatibility selection. Email still requires explicit 5 plus Inbox/Realtime and opt-in. Release, lifecycle and fixture checks passed 89 tests after restoring the managed Python path and pinned Kustomize 5.7.1. Full make test passed at 5fe18690 including 921 website tests and strict OpenSpec 40/40.
- PR217 merged after PR110 with paired redaction and owner.sql hashing preserved. D01–D04 use the approved Auth generation, the SQL results above and TestAuthEmailRecipientMapping, TestSingleWinningLaunchAndRestartRecovery, TestSMTPAdapter and TestUnknownCommitRecoversSameEvidenceWithoutSend. D05–D06 remain open for combined physical fencing, privacy and managed capacity acceptance. External sends remain disabled.
