# progress.md — add-notification-email-delivery

## Verified state

- Shared SMTP #102 and Email #108 are merged. The isolated sender is packaged by #203, and the accepted #196 ESRCH process-observation correction is on develop. The recorded schema3 candidate SQL and private Auth evidence stay tied to their historical sources.
- Codex13 reproduced the r2 compatibility defect with TestEmailR2DeferredDecisionsRemainAdvisory. The validator now accepts all five approved deferred categories, keeps them ineligible for launch, and rejects retry hints at or after the immutable contest start.
- Focused Email, PostgreSQL adapter, mail adapter and private gRPC race checks and Notification module vet passed. The initial quick run rejected a change to the frozen entity interface file. The additive categories moved into their own domain file, preserving the exact original interface bytes and contract pins. Full Go 1.25.8 make test then passed, including 915 frontend tests, the production build, Compose, and strict OpenSpec 40/40.

## Last session

- Reused the existing durable delivery controller, EmailDeliveryCandidate, authenticated recipient adapter, and pkg/mailtransport. Current develop still ends at Notification schema 00003. No Email worker is registered in the normal runtime.
- Independent staging composition and dependency handoff is in Issue #107 comment 7654685512. The Contest r2 client and ownership handoff are in Issue #109 comment 7654917079.
- Existing ESRCH evidence remains in the original program history and PR #196. No new process-observation or fixture changes are needed for the r2 validator correction.

## Broken or unverified

- Delivery 00005, owning startup/ACL and bound worker tests, authoritative Contest grants, and private Auth runtime activation remain open. Keep external Email disabled until recipient authorization and actual staged delivery prerequisites are met.
- Durable relay acceptance continues to be distinct from mailbox receipt. The r2 validation correction supplies no external send or physical fencing evidence.

## Operational completion candidate
- Based on develop 7f703c21. Adopted ca78cf02 as eb5ab44e. Continued in codex9/email-operational.
- Delivery 00005 adds the existing exact-evidence table with guarded transitions, immutable native start precision and a retained-data downgrade guard. Codex1 owns Coordination 00004 adoption, owner.sql, version/catalog and managed rollout. The standalone branch must not be released as a complete migration prefix.
- Schema-5 worker composition uses the existing bounded SMTP controller and recipient/Contest ports. The store selects due hints, claims through the existing CAS, restores the exact binding and only unlocks transient retry after the committed report acknowledgement. No addresses or message content enter persistence.
- Focused race tests passed for Email, PostgreSQL adapter, private recipient client, local SMTP fixture and container. Vet and strict Email OpenSpec passed. First SMTP test failed while building the helper due to /tmp quota. Disk-backed scratch resolved it. The new local attempt regressions cover durable accepted replay and unresolved intent fencing.
- Pending: authorized official-prefix SQL campaign, owning atomic intake and supervising runtime integration, durable restart selection, managed private Auth/Contest endpoints and controlled SMTP recipient/configuration. Delivery has not been enabled or deployed.

## Executable composition

- The candidate reuses Codex9's synchronous Email scheduling loop, the approved Reminder r2 client and its same-attempt recovery, and the narrow Auth EmailRecipient client. The executable cancels and joins the worker before releasing its private clients. Safe logs expose only a generic category.
- Server and healthcheck enforce one exact schema version selected by `NOTIFICATION_SCHEMA_VERSION`, with schema 4 as the default and schema 5 required by `NOTIFICATION_ENABLE_EMAIL=true`. This worker also requires the existing Inbox/Realtime feature selection. Activation uses separate verified private authority targets and CA inputs, an authorized workload identity, and the existing bounded SMTP configuration.
- All Notification race tests passed, including explicit schema selection and worker shutdown. Schema-5 release readers and the read-only health snapshot now bind the exact version and include the Email state count and fingerprint only on schema 5. Both release suites, protected snapshot/restart tests, Go healthcheck and server race tests, vet and strict OpenSpec passed. Managed grants, live authorities and controlled delivery remain outstanding.

## Shared Delivery intake verification

- The authorized replacement fixture passed at `9f9a50c035cc2103c142ba741f914d22387bdceb` using PostgreSQL 15.6 and official Goose migrations 00001–00005. Both owning tests passed without skips. `TestReminderIntakeExactAliasesSQL` checked exact nanosecond aliases, idempotent replay and rollback on conflicting evidence. `TestOfficialEmailDeliverySQL` checked Email restart and recovery through the same writer. The catalog check confirmed 21 public tables excluding Goose. Elapsed time was 16.023960 seconds. Independent checks confirmed container removal.
- The first invocation stopped during Goose preparation because the local temporary filesystem reached its user quota. No container was created and no SQL ran. Its evidence is preserved separately from the replacement and Codex9's original writer verification. See [Issue #107](https://github.com/nvawntien/astracode/issues/107#issuecomment-7656484869).
- The integration candidate layers the existing schema-4 fixture compatibility adjustment and column-scoped managed grants on the merged Coordination baseline. Schema 5 still requires compatible executable startup and release readers, managed grant verification, and actual supervised worker and private native bindings before activation.

## Official prefix and restart integration
- Reconciled with #126 candidate 816869f13b9f1ad4af81b7fd639d177afdaea458. Verified no diff in 00001–00004. Retained exact Reminder planning and attempt recovery source from fd60c50f.
- Email intake reuses Store.ApplyFactOnce. The typed Reminder writer commits native submicrosecond precision, per-channel obligations and aliases with the existing receipt and disposition. It does not execute an in-app effect. Restart selection uses the original persisted fence and can resume an unlaunched live claim, a durable pending report, or an acknowledged transient outcome awaiting retry. An unresolved launch stays fenced.
- The existing supervisor now has the exact-source email-delivery selector with official Goose 00001–00005, 21-table catalog check, existing image verification and narrow fixture-only grants. TestOfficialEmailDeliverySQL exercises atomic intake, duplicate delivery suppression, exact binding after restart, a single launch, lost-outcome fencing, durable result reporting and acknowledgement before retry. Codex9 ran this test at c7523764 against official schema 5 with the original writer. The receipt remains bound to that source.
- Controlled staging acceptance is pending. Use the committed Reminder producer and existing Email worker under verified private Auth and Contest identities with an explicitly authorized test recipient. Run one ordinary acceptance, then a controlled final-DATA 451 followed by one fresh authorized attempt, and verify independent committed report revisions. Restart after durable outcome/before acknowledgement, replay the input, and compare actual relay handoffs and receipts. Test cancellation/boundary expiry with zero handoffs and lost final reply with no retry. Keep provider observations sanitized. No staging send performed.
- Actual official 00001–00005 SQL PASS (authorized once, Codex9) at c7523764cac0ec4278ae4c0bffaa17779000d15a, #97/7656358429. TestOfficialEmailDeliverySQL passed 0.06s, zero skips, version 5 and 21 public tables. Supervisor elapsed 5.842243s and independent exact-container absence verified. Receipt SHA-256 b03aa041d3ef0a01c1e7a543cc9b74a92cca8cb220d24a3822c402f70e34d627. Evidence #97/7656381567. No re-execution.
- Full verification found the older Coordination selector rejected the presence of the new 00005 file. The compatibility correction pins existing schema-4 selectors to Goose 00004 and excludes 00005 from their artifact inventory. The Delivery selector still requires and applies exactly 00001–00005. All 46 fixture safety unit tests passed. Managed and external acceptance remain pending.

## Steady-state worker
- `(*container.EmailWorker).Run(ctx, report)` is the blocking entry point for the existing supervisor. It immediately polls original-fence recovery and due work, caps each query and batch, and waits two seconds between passes. Each attempt runs synchronously with a deadline. Cancel and join before closing SMTP or private clients. A shutdown timeout is a supervisor failure, not permission to close dependencies under an active worker.
- Retry scheduling requires successful durable acknowledgement of an exactly bound transient rejection. The first and second backoffs are jittered under 1s and 5s, with the exclusive start and existing CAS/budget checks retained. Pending reports never become new claims. Unresolved launches stay fenced.
- Focused race tests cover immediate startup recovery and subsequent polling, repeat hints, original-fence report recovery, acknowledgement-before-retry, cancellation/join and exclusive start. Scoped Email/Reminder/PostgreSQL adapter/SMTP/container race tests, vet and strict OpenSpec passed. No real SQL fixture repeated. Original c7523764 receipt remains bound to the original writer, and 9f9a50c0 is Codex1's separately verified shared intake. The earlier full repository website build timed out fetching fonts; this worker delta uses scoped local checks and the existing hosted integration path.

## Committed Reminder intake
- Recovered the unfinished successor over `53aa038f` without changing the original checkout. The fixed `astracode.contest.events` subscription uses verified Kafka transport and the `notification-reminder-v1` group. Record acknowledgement follows the existing owning receipt, alias, disposition and channel-obligation commit. Intake is explicit, default-off and joined by the executable before its pool closes.
- Notification, shared Kafka and configuration race tests passed. The focused Reminder tests cover failed commit/replay, foreign topic rejection, explicit schema/TLS selection and App cancellation/join. The original executable and schema-5 SQL evidence retain their original scopes.
- In-app execution remains gated under ADR-0014 pending a physical COMMIT bound and same-primary old-writer exclusion. No Kafka/managed SQL execution or staging delivery is implied.

- Kept the initial delivery attempt budget in the Reminder application and wired the live intake directly to the use case with the existing Postgres unit of work. The accepted SQL writer body and migrations are unchanged. Focused Reminder lifecycle, projection, commit-before-offset and logical plan race checks passed.
