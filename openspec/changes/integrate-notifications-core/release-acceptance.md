# Integration acceptance and release decisions

Checkpoint: 2026-12-10; I05–I07 coordination evidence, not task completion or an executable release receipt.
The [integration queue](https://github.com/nvawntien/astracode/issues/94#issuecomment-7592111900) tracks logical
owners without transferring member or human accountability. Source before this documentation increment is
`85619d3a764a550c97f0c3559fc8d43ef54a98aa`; reviewed UI source is assembled only as explicitly authorized disabled development composition, not protected release integration.

## December 11 ownership and preparation handoff

The [final-sprint handoff](https://github.com/nvawntien/astracode/issues/94#issuecomment-7623431927)
transfers Notification integration, contracts, migration coordination and common preparation to Codex1;
Codex2 owns Platform/CI/CD/deployment. Historical owner names below describe their original checkpoints.
Codex1 recovered existing preparation commits through `38461e5755ee184405349df7a5c95b07b6087098`
without changing frozen fixture inputs or replaying consumed operations. The three-profile workflow remains
unenrolled: its control and Email placeholders must bind actual reviewed inputs before any execution.
Offline regressions are source evidence only. Foundation F02 and integrated SQL/TLS acceptance remain open.
The [single deployment handoff](https://github.com/nvawntien/astracode/issues/94#issuecomment-7623657074)
records current configuration, migration order, activation dependencies and smoke scenario for Codex2.

## Minimum working backend source and actual SQL/TLS

Source dc421b26 selectively reuses the18 reviewed Inbox/Realtime files. Composition3b72a7e0
(adopted96d9e958) wires existing handlers, stores, hub, Redis session cutoffs, signing and
mandatory trusted gateway TLS. Active independent focused source review PASS; public
Envoy/upstream/probe configuration remains Codex2-owned and unfinished.
The existing joint SQL/TLS test passed at8f1f1d8f against promoted schema3:6.06s test,
12.867462s fixture, owning container removed/absence verified. It checks real SQL,
TLS gateway URI rejection, REST/read counts, signed-ticket SSE/reconnect and revocation;
gateway claims/revocations remain explicit doubles, not real Envoy/browser acceptance.
The only test correction matches successful SSE caching to the accepted RESTr1
no-cache,no-transform contract. Earlier failed/preflight-blocked invocations stay recorded.
Foundation00003/managed grants are independently SQL-verified; other capabilities remain
unregistered. The existing deployment handoff has actual migration, five route/TLS,
secret-variable, health-probe and frontend build-flag requirements for Codex2.

## Actual verification boundary

Accepted inert runtime `adbf4bba638d35bacb172f38667f3045c4fb24ec` retains the independent
[focused PASS](https://github.com/nvawntien/astracode/pull/112#issuecomment-7548835505).
[CI48304548451](https://github.com/nvawntien/astracode/actions/runs/48304548451) actually tested merge
`ea374e62fdb03ebaabebfd36c914c38df8187689` of f16a4526 into
`596f65f87255a6c98dd5faaa9c767a42d0668b3f`. Twenty CI successes plus the separate
[OpenSpec success](https://github.com/nvawntien/astracode/actions/runs/48304548361) are retained.
Three conditional release checks were skipped. This is neither current-develop acceptance nor combined child E2E.

| Task | Existing evidence | Missing acceptance |
|---|---|---|
| I01 | Inert bindings, typed-nil rejection, health-only/default-off tests | Reviewed feature handoffs and actual container/DI/config composition |
| I02 | Dormant Directory/email eligibility source and unit evidence | Owning SQL, approved migration/catalog/grants, private security and reserved capacity |
| I03 | Shared Auth/Core plus bounded disabled Header/AppShell/controller/ticket adapter source | Actual public routes and real browser/session acceptance; joint/default-adapter/AuthProvider tests are synthetic |
| I04 | Deterministic transaction/frontier/Actor/ticket compatibility | Combined SQL/Kafka/SMTP/Auth/frontend concurrency, recovery and replica/session acceptance |
| I05 | Owner-specific immutable source and dependency queue | Actual producer/server, security, deadline and capacity evidence |
| I06 | Sole REST draft and approved pre-merge accounting | Composed API/examples/errors/authorization evidence and reviewed publication/runbook package |
| I07 | Existing technical reviews and development CI | I01–I06 acceptance, final combined-source independent review and Gate2 packet |

Vitest is not real browser acceptance. Generic PostgreSQL CI is not owning feature/candidate SQL acceptance.
The current tree has no real browser harness. No local quick/full, Go build, Docker/lock/capacity preflight,
SQL/Kafka/SMTP or browser resource run occurred in this checkpoint under the shared-host hold.

## Dependency decisions

The [Contest technical decision](https://github.com/nvawntien/astracode/issues/94#issuecomment-7592166999)
accepts only `pkg/outbox/` at `3ce3892b413344bd6d76ca0122c281afe1d70165`, subtree
`478e59e24495a9045f227c9cb617f534cebc4768`, after Codex5 owning-bridge concurrence. Registry
`contest-notification-v1`, producer/kind `contest`, source `astracode/contest-service`, destination
`astracode.contest.events`, lane `contest-lifecycle.v1` and UUID contest key preserve the accepted cohort.
All four lifecycle metadata rows share the lane; this adds no authority for additional transitions.
Caller-owned same-transaction enqueue, rollback on every error, stable recovery identity and business-before-stream
lock order remain mandatory. Transaction-local 2s lock/3s statement limits require owning compatibility tests.
Fixture SQL is not a migration. Bounded producer Apply, owning allocation and actual bridge tests remain open.

Notification active schema remains2. Actual independent ChatGPT P2 at Foundation49c51028 reopens F02:
later INSERTs can create an ambiguous effect target. Source-only candidatee9e6dab6/PR95 head9b433730 adds
reverse INSERT checks and a private MVCC guard plus three unexecuted SQL groups; old Foundation/V3 receipts
are preserved as historical evidence. Actual Orchestrator decision on [PR95](https://github.com/nvawntien/astracode/pull/95#issuecomment-7594474350)
allocates additive repair00003, shifting ONLY unpromoted Coordination reservation→00004 and Delivery→00005.
Focused review precedes source/catalog/pin preparation; no active version or execution grant follows from allocation.
Frozen00001/00002 and existing candidate/fixture Git objects remain unchanged; new successors must bind the
reviewed migration order, guard ACL/catalog/startup and recovery boundaries. Auth Directory candidate numbering
is not an active Auth allocation. No fingerprint or old-source acceptance is fabricated for the new schema.

## Controlled SQL decision

The [actual hosted replacement decision](https://github.com/nvawntien/astracode/pull/104#issuecomment-7592073514)
supersedes both old local grants; do not execute either local route. It binds original coordination source
`ad1259589eebe443fd6405c6d4d68b44ffafaae5` and Directory source
`aae00850ccc897f1bd4e698d7bfc9d21af62826e` to the specified hosted environment and limits.
QA-CAMPAIGN-01/02 are corrected in source ba4b7ea773fd274c1dcec041e4fcef0572a346b2, independently
[accepted by Codex10](https://github.com/nvawntien/astracode/pull/121#issuecomment-7592595117) and narrowly
adopted as a47bdc7f. Workflow hash is fc830699904774899be949acf1f06ac7e8d14a3982c4cd11af23f65a0e06b3ab.
Twenty actual mocked cleanup/approval tests pass. A later minimal download correction be512626 follows bounded
HTTPS redirects and enforces final status/size before the unchanged checksum. Its workflow SHA256 is
c0e3af4313939086edb0efdf56b41d7b2443cafc6afd520b173819430cb9607b;23 actual offline guards pass.
Actual user binding is PR1047593056549, incremental review PASS7593064315 and adopted-head
CI48594029166/OpenSpec48594029114 PASS. Sole Codex7 Coordination execution handoff is
[recorded](https://github.com/nvawntien/astracode/pull/104#issuecomment-7593125795); Directory remains held. Frozen fixture/supervisor bytes and input manifests remain unchanged.

The sole Coordination run [48595705202](https://github.com/nvawntien/astracode/actions/runs/48595705202)
actually FAILED prefetch after Goose HTTP200/43765920bytes/one HTTPS redirect/official digest verification.
All five SQL groups are UNEXECUTED; independent postflight cleanup evidence is absent. The grant is consumed,
not reusable. The metadata-only campaign commit3a0d665f retains parentbe512626 and frozen fixturead125958;
actual trailer7593056549 and later same-grant canonical binding7593135772 are both preserved honestly.
No definitive later silent gate is inferred from timing. Directory remains HOLD and unconsumed, requiring actual
successful Coordination/complete independent cleanup and promotion/handoff decision before a fresh eligible invocation.

Email run48596951705 also failed prefetch after Goose: actual containerd Id=index differs from assumed config Id.
The pinned public index→platform manifest→config/ordered RootFS proof is preserved, never a fabricated config Id.
Codex9 now owns the ONE shared image verifier/complete preparation correction, superseding the unavailable
Codex7 allocation; original dirty work is preserved at /tmp/notification-prefetch-handoff-57f8c969 with manifest
a6ff4be16960fa25ff67081dcd33c895864df68f9517ab3064684769e7a11a0b. No competing supervisor/verifier.
Reviewed complete-path preflight and NEW actual source/environment-bound authority precede any new SQL attempt.
Neither source PASS nor eventual SQL PASS promotes migrations, starts listeners or completes member tasks.

## Staging, archive and production decisions

The [2026-12-13 S2 results](progress.md#s2-acceptance-on-2026-12-13) cover the minimal Quiz profile.
Retain authenticated Kafka during recovery. The verified recovery baseline is GitOps
`7af6ab7c947d0daea27332d7198ec66527c6fb04` with Submission from #248.
The earlier plaintext transport is no longer a rollback option.

- NC-02. Chromium verified the owner’s unread increment, one Read transition,
  denial for the other account and the original Read timestamp after reload.
  PostgreSQL confirmed one Inbox effect. Retain #99 for concurrent retries
  and #238 for asymmetric credential marker failure.
- NTF-RT01–03. Chromium observed the authenticated stream and the matching
  invalidation, followed by cross-tab logout, stream closure and HTTP 401.
  Retain #101, #228 and #242 for bounded resources, reconnect and replica
  switching. The managed deployment remained at one replica.
- NC-01/06/09. The Quiz decision traversed the real producer, authenticated
  broker, Notification and website. Moderation settled at offset four.
  Digest, Email and Contest Reminder retain local coverage only.
  Shared SMTP still requires controlled verification and password reset before
  integration staging can be recorded for publication.

### Historical decision before Foundation acceptance

At that point the release was **not ready for staging execution or production activation**. Foundation V3/Platform acceptance
and F-READY remain open; SMTP retains its independent lifecycle. Actual bounded I03 source approval is
[recorded](https://github.com/nvawntien/astracode/pull/112#issuecomment-7592455012); this permits frontend
source/tests behind disabled defaults, not full Apply, task acceptance or gateway/server activation. Foundation
ownership is now Codex2 under the final M1-10 allocation; preserved Codex1/Codex4 source/receipts and closed verdicts remain intact. Necessary M0-14b92548f3 has focused Codex6 PASS7593857508; actual recovery operation55da224d-4e09-405c-953d-ffecd3a407b3 still requires its scoped operational authority. No resource grant transfers.

GOV-01 permits reviewed disabled child merges before archives and one approved immutable staged assembly with
evidence separately mapped to actual child scenarios. Foundation/SMTP independent staging, resource authorization,
protected review and feature security remain mandatory. The eventual operator packet must pin final combined source,
tested merge/base, image digests, owning migration targets/catalogs, flags, actual scenario selectors, resource bounds,
cleanup checks and a reviewed recovery release. Do not fabricate hashes or reuse evidence for changed boundaries.

After genuine staged acceptance, publish the single reviewed canonical REST revision before official archive.
Archive children in dependency order with mapped receipts and verify each canonical delta/postmerge result.
Request production execution separately against the accepted immutable release, exact migration/activation operations,
operator identity/window and reviewed recovery plan. Unproven capabilities stay disabled. No deployment, tag,
production configuration, protected merge, staging, archive or activation is authorized or executed by this document.
All seven I task checkboxes remain unchecked.

## Bounded frontend assembly

Reviewed UI6c718693/implementation660164c0 is adopted through separate provenance-preserving commits
2b373172,9bc3c1e9,e8c39365; accepted Core blobs already match. New runtime/controller/stream source is
d1b119ae, shell/runtime regression source ab77ccdf, and central shared-shell/view composition44caa90f.
AppShell defaults off; enabling it is an explicit injected composition choice. Header and InboxView consume one
controller; the standalone Inbox wrapper remains available. The view is a section so the Header dialog contains
no nested main landmark. Stream reconnects acquire fresh tickets, respect at least3000ms retry, reject malformed
metadata and close on scope retirement without self-aborting admitted Auth refresh. Historical be9c29c1/be512626741-test checks and Codex10 PASS7592897811 remain preserved.
New owning-view/default-adapter source57f8c969 has [CI48595992360](https://github.com/nvawntien/astracode/actions/runs/48595992360)
SUCCESS,744tests/build, tested merge129e7adf7736f90ebc7b020f66a61e4ec19124d2 into9b3c1f7c.
Actual AuthProvider composition source85619d3a adds six cases using the real opaque credential source/default
adapters and explicit WebLocks/storage/HTTP/EventSource doubles. [CI48597628536](https://github.com/nvawntien/astracode/actions/runs/48597628536)
and [strict48597629201](https://github.com/nvawntien/astracode/actions/runs/48597629201) SUCCESS:
21successful checks/3conditional skips,35files/750tests/typecheck/lint/format/build23pages. Cases include same-user
login retirement, stale responses/events, anonymous,401/403, disabled defaults and unavailable historical detail.
Real browser/SQL/SSE acceptance remains outstanding; no local frontend tests/build were run. No new route, environment enable flag or backend is introduced.

## InApp report recovery and rollback

This section supersedes the earlier unexecuted status only for the local
[checks in progress](progress.md). It does not select an environment.

Keep NOTIFICATION_ENABLE_INAPP_REPORTS unset or false unless separately
authorized. Before selecting it, verify the authenticated Inbox/Realtime
profile, schema 5 on the writable Notification primary and runtime UPDATE
access to the four acknowledgement columns of attempt_evidence. Confirm
Contest accepts the Notification workload on its private endpoint. Bind
NOTIFICATION_INAPP_CONTEST_TARGET to the approved DNS name and port,
NOTIFICATION_INAPP_CONTEST_CA_FILE to the server trust root and
NOTIFICATION_INAPP_TLS_CERT_FILE and NOTIFICATION_INAPP_TLS_KEY_FILE to
the workload certificate and private key. Never use an SMTP credential.

Check the count and oldest age of pending terminal InApp outcomes without
logging identifiers, tickets or payloads. A failed report is retried on its
original evidence after a ten-second reservation. If the backlog persists,
check primary status, mTLS identity and Contest availability. Conflicting
evidence needs owning-service reconciliation. Never reset report flags,
advance an outcome revision manually or authorize a replacement.

To stop recovery, revert the selector through the approved delivery process.
Verify worker shutdown before releasing the database pool. Leave the pending
rows intact for the next approved restart. This selector does not start Kafka,
SMTP or the InApp executor. Schema-six promotion, database grants, trusted clock
health and an independent operational activation decision remain separate.

## Integrated startup and publication preparation

Keep optional workers unselected until the applicable operational decision.
During startup Kafka may join its groups before HTTP is ready. Check listener
bind and TLS setup before diagnosing a lack of new business records. A stopped
claim must leave its offsets untouched. On failure restore the previous approved
profile, verify shutdown and reconcile existing offsets and pending evidence
before any retry. No direct write, offset reset or compensating delivery.

The reviewed [registry](../../../docs/architecture/contracts/notification/rest-contracts.json)
pins notification-rest-r1 at SHA-256
`84ee04e2ae59453a812d07790d13dc55fb8aa18552fc03c37c6899c5cc1f8340`.
Keep the five operations at that revision during verification. Compare the
staged API against the examples and error and authorization cases before
publication. Any changed metadata or behavior needs a reviewed successor hash.
Only after Staged, move the sole artifact to the registered canonical path,
update the contract index, registry, service manifest, live references and
publication evidence together, and preserve historical Git pins. Run the
router and Inbox conformance tests, Envoy Notification profile tests, permanent
contract and lifecycle validators, strict OpenSpec and full checks. A simulated
move verifies the reader only and cannot authorize publication.

## Quiz moderation release preparation on schema five

### Single handoff for the minimal staging profile

Run `python3 -B scripts/release/quiz_candidate.py` from a clean checkout with
the repository release dependencies and Kustomize v5.7.1. It exports HEAD to
a temporary directory, generates the gateway, binds the source revision,
renders and splits the candidate, and checks the scoped authorities and approved
templates. Offline images are placeholders. This does not attest to live readiness.
The [Quiz wrapper](../../../infra/kubernetes/components/quiz-staging/kustomization.yaml)
narrows the [shared moderation component](../../../infra/kubernetes/components/notification-moderation/kustomization.yaml).
Use only this wrapper after on-demand. Keep one managed Notification replica.

1. **Release owner.** The reviewed candidate adds exactly one optional source
   input, `infra/kubernetes/components/quiz-staging/quiz-envoy.prod.yaml`.
   It is absent by default. Only under separate approval for the coordinated
   release, generate it outside the checkout with
   `python3 envoy/generate.py --notifications --membership --quiz-moderation --output-dir "$candidate"`.
   Use the generated production file byte-for-byte at that input path in the
   reviewed activation source. The canonical publisher checks the pinned digest,
   sets both `NEXT_PUBLIC_NOTIFICATIONS_ENABLED` and
   `NEXT_PUBLIC_NOTIFICATION_REVIEW_DETAILS` on the website and binds the S2
   bootstrap before packaging. Verify the source, CI, image digests, bound
   gateway, current/rollback revisions and Argo hold before permitting any sync.
   The GitOps updater runs automatically after publication. Do not merge the
   optional input ahead of the authorized maintenance barrier. Rehearsal and
   S3 retain their original configurations.
2. **Database owners.** Verify the retained cluster identity and empty fences.
   Use the existing protected bootstrap path with `bootstrap-host.py --review-only`
   for Auth and separately `--submission-private` for Submission with the
   protected system ID and credential directory. Use distinct credentials for
   `auth-review-account` and `submission-review-solve`. Do not rotate existing
   working credentials merely to run checks. Verify the installed owning
   `astra_control.allow_runtime()` matches the reviewed `owner.sql` before
   reconciliation. If stale, the database owner must restore that exact function
   under the migration lock and check owner and ACL. Login provisioning alone
   grants no table access. Use the native coordinator with the verified package
   and matching catalog prefixes to reconcile grants, including unchanged
   schemas. Required Goose heads are Auth 3, Problem 8, Submission 1 and
   Notification 5. Never select the draft sixth migration.
3. **Read-only preflight.** In each protected owning operator session run
   [quiz-readiness.sql](../../../infra/postgres/managed/quiz-readiness.sql) with
   `psql -X`, setting `owner` to the service slug and `expected_system_id` to
   the approved identifier. Require all four results. The checks cover primary,
   fence, complete Goose sequence, key effective grants, exact private read
   columns and Problem/Quiz anchor coverage. Missing anchors require the
   Problem owner to verify the canonical author and track and reconcile only
   proven identities before retry. Never infer owner or review history.
   Retain the actual service startup checks under restricted application roles.
4. **Authority owners.** Use `runtime_secrets.py --auth-review` only with the
   scoped `auth-private-runtime` input. It needs the review DSN, Problem SPIFFE
   URI, TLS certificate/key and client CA. A broader existing binding stops
   this operation. Preserve that binding and reconcile it with Auth before
   proceeding. Use `--submission-review` separately and prepare the
   [Problem client and Submission bindings](../../../infra/kubernetes/components/submission-review-solve/README.md).
   Verify DNS, expiry, client identity, method denials, distinct login capacity,
   protected Notification gateway credentials, Redis cutoff and ticket key.
   Only Problem calls Auth review-account and Submission review solves.
   No directory, email-recipient, Digest, SMTP or Reminder worker is selected
   by this profile.
5. **Platform.** Follow the [retained Kafka procedure](../../../infra/kubernetes/components/kafka-authenticated/README.md)
   for PVC identity, capacity, six TLS Secrets, Judge drain, broker, ACLs,
   topic-init and rollback. Keep the maintenance hold during the ordered sync.
   Check private authorities before Problem traffic, then the Notification
   listener, group, retained offsets and route protections before website
   admission. Never sync the entire candidate over an active plaintext broker.
6. **Acceptance and rollback.** With approved separate accounts verify one
   Quiz decision, one Inbox item, SSE, private feedback, persistent Read and
   cross-tab retirement. On failure stop new admissions, preserve outbox rows
   and offsets and follow the authenticated-write branch of the Kafka runbook
   when applicable. Restore compatible pinned gateway, website and workload
   versions together. Verify health, Inbox, SSE and pending work before resuming
   automation. No offset resets, schema reversal or compensating decisions.

### Integrated API and feature checks before publication

Use the reviewed [API cases](../../../docs/architecture/contracts/notification/api-cases.json)
with the revision above. `TestBusinessRouterMatchesReviewedOpenAPI` checks the
composed route inventory and `TestInboxFrozenRESTConformance` checks Inbox
responses. Retain the following behavior checks when verifying the staged build.

- API-01–05 and API-11–12 use `TestHandlersAuthVisibilityAndStrictParsing`,
  `TestInboxSnapshotConsistency` and `TestMarkReadOwnedIdempotentRetryAndInterveningMutation`
  with the accepted Inbox SQL cases for role filtering, races and ownership.
- API-06–09 use `TestIssueTicketHTTPRejectsCallerOverridesAndUnsafeSessions`,
  `TestStreamRejectsInvalidAdmission`, `TestStreamSlowClientGetsLatestPendingVersionOnly`,
  `TestStreamCapacityRejectsBeforeSnapshot` and the local replica switch.
- API-10 and API-13–14 use `TestGatewayExpiryAndProvenance`, strict Inbox
  parsing and response conformance, `TestTicketIssuePreservesOriginalSessionAndExpiry`,
  `TestTicketTokenRoleAndOwnerRemainBound` and the Auth writer denial and
  stale-session tests from #238. Verify the real gateway and revocation store
  separately from tests with synthetic headers.
- Retain the genuine Quiz decision from #233–234 and the separate Digest
  recipient and restart checks from #236. The local SMTP relay from #235
  cannot establish external delivery. The Contest recovery and admission
  checks from #237–240 do not select schema six. Keep physical workers off
  pending trusted clock health, managed grants, capacity and activation decisions.
