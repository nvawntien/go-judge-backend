# progress.md — integrate-notifications-core
## S2 acceptance on 2026-12-13

Independent ChatGPT final review accepted I05 and I07 for this source and GitOps revision.
All 38 implementation tasks are complete. Managed acceptance covers Inbox, Realtime and Quiz moderation only.

[I05 and integrated browser results](https://github.com/nvawntien/astracode/pull/248#issuecomment-7675422295)
cover Inbox, Realtime and Quiz moderation on [the canonical release](https://github.com/nvawntien/astracode/actions/runs/49127387614)
from `e8eb99cec10b30274e683c93e5cec0f6ae8b0de9`, GitOps `7af6ab7c947d0daea27332d7198ec66527c6fb04`.
The owner authorized the S2 cutover and authenticated recovery within 14:50–16:50 UTC.

- I05. Four owning databases passed readiness checks after the Problem grant correction. Nine scoped bindings use
  separate private API and Kafka trust roots. Both private listeners rejected missing certificates.
  The Contributor qualified with five real solves. Problem accepted the review through the account and solve authorities.
- Drained clients before the broker wave. Verified retained volume and cluster, 12 unchanged Judge offsets,
  authenticated quorum, 19 literal ACLs, group denial for topic-init and seven-day moderation retention.
  The malformed synthetic result blocked partition 5. After #248 the consumer redelivered without another injection.
  Readback verified the original bytes and coordinates in exactly one new DLT record and zero lag before reopening.
  A real submission then passed Judge. Preserve mTLS and fix forward on failure. Never reset offsets or revert to plaintext.
- Chromium passed 5/5 with no skips. One changes-requested decision produced one durable Quiz item and matching effect.
  The stream updated the unread count. Cross-account access failed. Read survived reload, private feedback opened for
  the author, and logout from another tab retired the stream and returned 401 for Inbox. Moderation stayed at 4/4.
- Startup restarts occurred on Submission, Auth, Problem and Notification. Both Argo applications were Synced and Healthy
  after automation resumed at 15:54 UTC. One managed Notification replica, schema five. No managed Digest, Reminder,
  Email, production, multi-replica or external SMTP acceptance. Shared SMTP remains open for controlled Auth verification
  and password reset. Canonical REST publication still requires the integrated staging prerequisite.

## Integrated acceptance after #243

- I04 complete for the owned stack. #162 exercised the real decision/outbox,
  broker denial and replay path. #233–234 delivered one real Quiz decision
  through Kafka to the browser, including feedback, durable Read and logout.
  #238 resolved asymmetric credential coordination. The separate #242 run
  covered two local replicas, 40 browser observations and revocation. #235
  exercised Auth lookup, the loopback SMTP relay and uncertain launch recovery.
  #236 covered Digest recipient recovery. #237–241 covered original-fence
  recovery, admission, delayed visibility and report reconciliation. These
  accepted executions cover NC-01, NC-06 and NC-09 locally. Synthetic histories,
  relay responses and identities retain their original limits. Managed capacity,
  real mail delivery and multi-replica operation are outside this result.
- I06 complete for pre-publication verification. #241 checked both registered
  layouts and rejected drift. #242–243 reviewed the [API and child mapping](release-acceptance.md#integrated-api-and-feature-checks-before-publication)
  and [publication sequence](release-acceptance.md#integrated-startup-and-publication-preparation).
  The validators cover 40 examples, 14 API cases and 50 lifecycle scenarios.
  The only r1 draft retains SHA-256
  `84ee04e2ae59453a812d07790d13dc55fb8aa18552fc03c37c6899c5cc1f8340`.
  Actual publication follows staging. No canonical artifact changed.
- The existing loader could not deliver binary PKCS#12 or address Judge.
  `test_quiz_delivery`, `test_submission_private` and `test_notification_gateway`
  passed all 19 cases, including binary roundtrip, namespace scoping,
  occupied targets, CAS rejection and readback. Use the temporary
  [operator roles](../../../infra/azure/lifecycle/quiz-delivery-rbac.yaml)
  only during protected delivery. Remove them after checking all nine targets.


## Current source integration
- I02 uses the approved Auth contracts and directory SQL coverage from issue 97, comment 7655962701. Eleven private transport tests passed under race detection, including TestPrivateServerDirectoryLoopbackMTLS and TestPrivateAdmissionBoundsConcurrencyAndDeadline. I03 uses the reviewed gateway, scoped shell and historical detail integration through PR225 with five gateway and 974 website tests. I01 combines reviewed feature merges through PR227 at d7d2276b. The merged tree matches the tested preview 077ed106 with race coverage for composition, intake, persistence, Digest and Reminder. Runtime switches remain unchanged. I04–I07 require integrated acceptance, publication and review.

## I04 partial integration

- PR #239 merged at 2f57d230 after scoped independent source acceptance of E04–E06, full verification and required CI. The schema-six candidate remains unselected. The local SyncRep test delayed synchronous acknowledgement. It did not emulate disk failure.
- At 43fce10a a temporary TestI04Browser overlay rendered the website Inbox in two Chromium contexts against two independent HTTP, pool and SSE hub instances in one process. PostgreSQL 15.6 schema 5, mTLS, signed tickets and REST were real. Gateway claims, credential source, revocation cutoff and 20 inserted moderation facts were synthetic. After two setup failures before credential initialization, the harness called Auth beforeReconcile. Across 40 visible unread-count samples nearest-rank p95 was 2313 ms, measured from immediately before each local insert transaction through two animation frames after the expected count appeared. Both streams reconnected to opposite replicas after reload. Mark Read persisted across the other replica and reload. Revocation returned 401 and retired both streams. All three temporary databases and sockets were removed. This excludes broker lag, actual logout and managed capacity. Keep the earlier Quiz journey and backend C06 measurement separate.
- At e1e76c95 the registered email-delivery selector passed TestReminderIntakeExactAliasesSQL including reserve_report_once, TestOfficialEmailDeliverySQL and TestManagedDeliveryRoleSQL. Cleanup verified in 19.75 seconds. Two competitors reserved the same pending evidence once, preserving the exact native start and durable retry delay. A separate TestDurablePair/TestRecoveredClient overlay used real Contest and Notification mTLS with separate databases and a synthetic committed schema-five winner. RecoverNextReport made one report and two OBSERVEs including recovery after a lost response. A new client made zero calls after acknowledgement. Cleanup verified. Focused server, container, reminder and persistence race tests and Notification vet passed.
- I04 remains open for integrated acceptance. I05–I07 retain their joint readiness, publication and review criteria. No managed operation, external delivery or activation is inferred.

### Earlier integrated checkpoints
- #235–237 merged. The local three-service Email and Digest journeys used isolated PostgreSQL databases and mTLS. Digest used a controlled clock. Email used a non-forwarding relay. Contest report recovery used synthetic committed history. Reuse the accepted two-replica backend results from #228 separately from the local Quiz browser checks. These do not measure two-replica browser latency or prove managed capacity.
- The integrated Auth boundary now rejects credential mutation on failed publication. The prior Quiz run used five synthetic Accepted prerequisites, not five newly judged solutions. Preserve the separate cross-tab security regression. Keep E04–E06, managed feature selection and external delivery gated.
- TestDurablePair and TestRecoveredClient at a9c5e450 passed over loopback mTLS with separate Contest 1 and Notification 5 databases. The disposable test binaries decoded the scheduled Contest outbox publication directly. Dropping the successful authorization reply caused one OBSERVE. Reopening the server and client caused zero new authorizations and one OBSERVE of the same attempt and grant. No Inbox effect or outcome was written. Three setup attempts stopped before testing (temporary server, migration permissions, missing fixture marker). The corrected run cleaned up in 5.07 s. This covers local recovery only, without a broker or physical execution.
- Four offline tests in website/tests/e2e/notification-moderation.mjs passed. A local Chromium page with a synthetic stream also confirmed that the observer detected closure after a second tab changed storage. The opt-in Quiz journey now checks that logout in another tab removes visible feedback and unread state, closes the original stream without replacement during observation and denies Inbox reads. The subsequent local execution is described below. Keep I04 open for remaining integrated acceptance.

## Local Quiz journey
- At PR233 merge 9a5da119, Chromium used the actual Next.js build and Envoy, with Auth, Problem, Submission and Notification on separate owning databases, Redis, MinIO and Kafka 4 mTLS. The temporary launcher supplied HTTPS localhost instead of HTTP, a trusted test CA and an explicit Problem YAML broker. No external delivery. The empty contributor history first received 403 with zero reviews. Five synthetic distinct Accepted prerequisites in the disposable Submission database allowed the real eligibility observations.
- One Quiz decision produced four published lifecycle events. The consumer reached offset 4 of 4 with zero lag. One unread changes-requested item reached the matching SSE version. The moderator received 404 on the read attempt. The contributor received 200, the same read timestamp after reload and the authorized historical feedback. Cross-tab logout closed the stream, removed the private UI and returned Inbox 401. All five tests passed. Cleanup verified at 327 seconds. No staging or managed acceptance.
- I04 follow-up fixes the environment-only broker address omitted by the loader, supplies the two addresses in the unselected TLS component and makes the tested local HTTPS origin explicit. TestLoadKafkaBrokersWithoutKafkaSection reproduced the omission before the fix. Configuration race tests and both Kafka GitOps render tests passed. No second business decision or activation.

## Retained integration evidence
- Codex5 is owner-appointed successor Integration/Release Lead; original Codex2 dirty worktrees and all prior accepted source/receipts are preserved. Actual upstream204 MERGEDc722cb1d29fa538b44179c8c2389536129a66a4f after designated exact4b079c4a PASS,17required green checks and no unresolved threads; verdict204/7656948625.
- Retained exact C4 Problem-prefix PASS111/7656701003: three stages,zero skips,7.827450s; receipt e3656763694882f97d1e770d26c4235ea59ef287bd0ae6b5432e828ee7bf94a9, independent cleanup ddbefcc7d8262e93464e39bf11d2c1a2ea05c5d0983d4a01c6e2eb1862ba5838. No rerun or expansion to new scope.
- Reused Codex2's uncommitted paired draft (preserved patch SHAa84ba13601f128ef658f3ea30a567a53894bfd9902c74fdcdf3c24f8672b431e) in isolated codex5/notification-combined-supervisor, based162eeac3c0a. No new fixture framework or resource invocation.
- Existing supervisor now registers/dispatches fixed Problem producer then Notification durable-replay selectors over the same authenticated broker and marked owning databases. Exact source/tree/global-clean/offline Go1.25.8 and artifact checks precede resources; pinned images cannot pull. Same existing lock/deadline, two bounded ephemeral containers, no host ports or persistent volumes.
- Verified read-only binary/event/cert/witness mounts, canonical single-event witness, both named PASS/no skips, actual resource/asset hash observations, no manufactured moderation event, and independent immutable-container-ID/source/owner cleanup with per-resource budgets and final census. Actual paired execution remains pending.
- Adopted C6 EXACT reconciled e3caa0b7 (byte-identical5b582737) by fast-forward: optional Auth protected bootstrap/loader only. Existing guards4+8 PASS; not evidence of live role/Secret/private endpoint operation. Consumed Auth five-group/mTLS fixture97/7655962701 retained, not rerun.
- Nonresource supervisor61tests PASS (all46 old cases retained), mocked Kafka initializer, shell syntax, diff checks PASS. Worker shell source25d3714c, parent witness-permission/cap proof fixes and tests1c524176/5371b2a2/842457af integrated with attribution.
- Current candidate make test-quick and full make test PASS: Go1.25.8 unit/race/vet,921frontend tests/48files,production build,contracts/Compose,strict40/40. Logs in private codex5-release-recovery/{paired-quick,paired-full,paired-safety-final}.log. No SQL/Kafka resources started by these tests.
- Offline static Go1.25.8/CGO0/-trimpath/-buildvcs=false workspace binaries built and exact selectors listed. Problemtest08408e014660ee948f900dcf8eae9fb4f02634f7d0269ff10fcb51fa79a4df32; Notificationtesteaf03caf2a8c375656428fd11ad2414843950eefa288639e523c69ab9dc81b25; Problemservice99c1c0ca982cea7bd09c518bf9901b2cd6b32d16d983b110f8e42b5e872c8ef7. Module/workspace metadata unchanged.

## Last session
- Source inspection caught and fixed the recovered draft's unreachable selector, TCP auth/rename/history errors, wrong TLS paths, unavailable event assets and unsafe cleanup budget/creation boundary. No failing actual paired run was consumed.
- Initial offline build exposed host Go1.27 auto-toolchain checksum refusal and module-only missing sqlstruct sum. Resolved by existing prefetched native1.25.8/local-toolchain/workspace convention, not dependency changes, downloads or checksum bypass. Initial evidence retained privately.
- Retained original177 scoped consumer and SQL/Kafka receipts, merged126 Digest adapter/Coordination source, and #212/#213/#214 actual HTTP/UI evidence in their existing PR/issues. I01–I07 stay open; source tests do not prove complete product.

## Earlier integration blockers (historical)
- New integrated162 exact-head technical review and required hostedCI needed. The old766bba60 combined grant is unspent and does not automatically authorize this materially changed seal; C4 remains requested sole operator of one replacement paired invocation.
- Protected Auth operation111/7656711137 still needs selected immutable release/image/target/private references and explicit Codex6 authority, including dated09:00–09:15 Directory/restart witness. No private data/credentials enter shared evidence.
- Same-PVC Kafka maintenance/ACL/rollback plan remains unchanged and needs its applicable new operator/release authorization. No Azure, managed SQL, Secret, Kubernetes selection, offset reset or external send performed here.
- Reviewed Delivery53f5595d adoption/schema5 readers is separately prepared in retained110. Existing Contest producer/private authority is a narrow delegated dependency; genuine Quiz read/UI remains C8/C3-owned. No worker/native/genuine staging acceptance inferred.

## Earlier handoff
- Consume latest develop preserving accepted blobs, finish integrated verification and publish existing162 successor; request designated exact-head review plus the applicable C4 replacement source-bound fixture authority. No repeat of prefix/Auth receipts.
- After accepted protected integration/publication, bind actual images/schemas/grants/target and seek the existing operation packets' owner authority before staging work. Deliver Management/Quiz/Inbox/Reminder/Email using genuine owning dependencies, not mocks.

## PR162 paired run
- Sole operator consumed the owner's one-run local authorization at 19523260312b09821e76219eab94237e62cb142a, tree 2d3f546a5c27280a0eccf5dcd175d45254094c1d. All three offline Go 1.25.8 binary hashes matched the recorded seal. Docker PostgreSQL and Kafka only, total 2 CPUs and 1 GiB, 300 seconds including cleanup.
- FAILED after 7.203325s. The Kafka resource inspector rejected runtime settings before producer and consumer execution. The launcher omitted the required PID limit. Actual per-field inspect values were not retained. Verified both containers removed, final absence independently checked, temporary Kafka material cleaned. No paired acceptance or retry.
- Enforce PID 128 and shared memory 64 MiB at launch, retaining the original inspector. test_combined_kafka_launch_enforces_observed_limits failed before correction and passed afterward. All 64 fixture safety tests and bash syntax passed. No application or contract changes.
- Next obtain focused independent review, hosted checks and a new exact-source paired invocation decision. Preserve the previous grant as consumed. Keep live selection, maintenance, private authorities and I01–I07 gated.
- At 95429570 full make test and 17 required hosted checks passed. The separately authorized corrected paired run passed resource inspection but FAILED after 9.648153s before either selector. All 556 SHA-256 access denials were for ignored checks/node_modules files. Both containers were independently confirmed absent and temporary Kafka cleanup passed. The second single-use grant is consumed.
- Stage only regular event assets listed by the exact source tree. Verify each Git blob ID and the mounted SHA-256 manifest. Keep the checkout permissions and read-only mounts unchanged. Local inventory matched all 32 tracked files. All 65 offline supervisor tests passed including altered bytes, ignored dependency and symlink cases. No further invocation inferred.
- At 496503b8 the authorized local run reached the authenticated topic and ACL checks, actual Problem decision replay and committed witness. Notification refused fixture enrollment. The supervisor supplied the bare SHA where invariantPool requires the disposable Notification prefix plus SHA. FAILED after 60.020669s. Both containers and temporary files removed, independently verified. Grant consumed.
- Reuse the ordinary fixture marker format through psql -v and keep credentials environment-only. Existing invariantPool checks unchanged. The marker regression failed on 496503b8 and all 65 supervisor tests passed after correction. All three sealed binaries unchanged.
- At 64197205 full make test passed. The authorized run passed enrollment, broker, ACL and producer checks. FAILED after 78.941903s when the test wrapper required the decision witness on the earlier selected pre-check. Both containers and temporary files cleaned and absence verified. Grant consumed.
- Test-only correction commits the matching preceding no-effect pre-check through the real store, requires one receipt and zero effects, then verifies decision identity, recipient, kind, digest, offset and replay. TestCommittedBrokerPrecheckBoundary passed under race. New Notification binary SHA256 60454cc2df334f72f0f1996651c8c17e97651a3a9d08f909440c6b75164a1f4a. Both Problem seals unchanged. No retry or acceptance inferred.

## Integrated startup and REST checks

- #240 merged at a78c7236 with independent technical acceptance of local report recovery and browser results. I04–I07 stay open. No environment was selected.
- At e66f3cb4 the composed server defers business work until HTTP listener and TLS setup succeed. TestIntegratedWorkersWaitForBoundListener and TestClaimsWaitAndRespectRebalanceBeforeServing cover failed bind, rejected composition, TLS failure, serving and revoked claims. The first implementation skipped an independently started Email callback during cancellation. The fix preserves the original unbound worker lifecycle. Ten race runs of the new and existing shutdown cases passed, followed by Notification HTTP, Kafka, container, server, testkit race suites and vet.
- The local TestDurablePair/TestRecoveredClient overlay used the actual NewRuntime, schema-five PostgreSQL, ephemeral TLS and Contest mTLS. A synthetic pending outcome remained unreserved across a polling interval before ServeTLS. After listener startup it acquired a durable acknowledgement. Reopening the runtime, rejecting duplicate registration and joining before pool release passed. Container and socket removal verified. The test used synthetic revocation and direct outbox input, without broker or SMTP.
- TestBusinessRouterMatchesReviewedOpenAPI previously failed in an isolated layout with only the publication path. Router and TestInboxFrozenRESTConformance now follow one registry and enforce the registered SHA-256. Both passed in the current layout and a temporary publication simulation with unchanged r1 bytes. TestRESTPublicationSelectsOnlyRegisteredBytes rejects missing, ambiguous, changed and unknown-state inputs. The repository keeps its sole reviewed draft. No publication or archive occurred.

## I04–I06 integrated moderation candidate

- At #241 merge `503174c75183b0514ae8beb22f7f605216153863`, temporary race-enabled
  TestI04Browser passed in 46.62 seconds. A Sarama producer using the Problem
  TLS identity sent 20 synthetic Quiz changes-requested facts to Kafka 4.0.0.
  One real Notification consumer committed through schema five on PostgreSQL
  15.6. Group offset 20, end 20, lag zero. Two runtime instances in one process
  had distinct pools and SSE hubs. Two Chromium contexts switched streams after
  ten facts. All 40 visible unread samples passed, p95 2313 ms, maximum 2314 ms
  from before publish through two animation frames after the count appeared.
  Read persisted across reload, revocation returned 401 and both streams closed.
  The initial certificate setup failed before publication. Both runs cleaned up.
  Gateway claims, credentials, cutoff and incoming facts were synthetic. The
  prior real Problem decision remains separate. No managed replica claim.
- On develop `ff90ee81` the canonical #241 bundle matched the staging index.
  Offline rehearsal split 217 objects with no duplicate ownership. The current
  signed bootstrap excludes Quiz. The temporary prepublication build included
  all seven routes and the standalone website built 32 pages with both flags.
  Seven release tests and five gateway tests passed. Contracts checked 40
  examples and 14 API cases. Lifecycle checked 50 scenarios. See the
  [selection and rollback procedure](release-acceptance.md#quiz-moderation-release-preparation-on-schema-five).
  I04–I07 remain open pending integrated review and outstanding readiness checks.

## Minimal Quiz release candidate

- #242 merged at 17d9c857 with 17 required checks and independent PASS.
  [One staging handoff](release-acceptance.md#single-handoff-for-the-minimal-staging-profile)
  covers the remaining release, owner, authority and broker work. The selected
  source input remains absent. I04–I07 are open.
- The temporary canonical assembly used synthetic CI and placeholder images,
  real V3 migration files and catalogs from the 503174c7 release, exact
  source comparison and the GitOps split in a disposable repository. The
  first package test used an offline Grafana name rejected by policy. The
  corrected test uses a synthetic derived image under the required registry.
  Production checks are unchanged. Eight release gateway and six private
  provisioning tests passed. Disposable Kubernetes API admission was skipped
  without FIXTURE_KUBECONFIG.
- On isolated PostgreSQL 15.6 the owning bootstrap, Goose 3/8/1/5 and
  allow_runtime grants passed quiz-readiness.sql with only the two review
  logins added to the service roles. The checks rejected pre-grant state,
  excess Auth email access, missing Submission status, missing Problem decision
  INSERT and missing Notification report_pending UPDATE. Containers removed.
  No retained target was queried. No publication, migration promotion or
  activation was executed by the rehearsal.
