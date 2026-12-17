# Planned acceptance map — Round 1 corrections

**All feature/runtime/disposable/live assertions below are NOT EXECUTED.** Named
future tests are acceptance targets, not claimed existing passing test functions.
Executed planning checks are baseline quick, strict OpenSpec, formal schema/shape
validation and scope/whitespace only. Historical real control-plane observations
stay in preflight.md; this correction performs no Azure or database operation.

## Phase boundary

- Pre-merge tasks 1.1–3.2: implementation, disposable/local tests, readiness packet
  and request for independent Gate 2. No publication/install/deployment needed to
  pass implementation review; do not mark post-merge operations complete.
- Post-merge tasks 4.1–4.3: authorized publication/install/S3/S2 and independent
  final acceptance. Each requires actual receipts, native/operator approvals and
  shutdown evidence. Seven pre-merge tasks and three operational tasks remain
  unchecked now. Staging is not a circular prerequisite for Gate 2.

## Exact delta scenario mapping (27 scenarios)

| Scenario | Planned acceptance target (NOT EXECUTED) |
|---|---|
| Quiescent compatible content inventory | Pre-merge: TestHeldInventoryGateCompatible; post-merge: real S3/S2 locked exports + new independent final approval |
| Imported or unknown historical association | Pre-merge disposable PostgreSQL incompatible history; live verify real absence/provenance only, no injection |
| Soft-deleted content lacks provenance | Disposable owning export negative; include actual deleted identities in operational audit |
| Missing or altered protection definitions | Disposable wrong DB/catalog/CHECK/validation and lock-set negatives; planned live readback |
| Stale or replayed inventory approval | TestApprovalBindingRejectsDifferentOperationSourceBootSnapshot; fresh challenge on recovery |
| Poller skips the content gate | TestDirectAdmitRejectsMissingOrCallerSuppliedPASS with real issuer dispatch |
| Approval expires during content review | Ten-minute fake-clock/lease/contest/session/epoch loss; verify NOLOGIN/fences persist |
| Identical bytes do not authorize a new challenge | TestPriorApprovalIdenticalManifestNewChallengeDenied, including same reference and recovery |
| Installer is not an independent reviewer | TestApprovalSourceDeniedInstallerRequesterUnknownEditedDeletedUnavailable with authenticated source doubles |
| A writer attempts mutation during review | Disposable actual SQL DML/import/bootstrap/competing migration blocked while locks/frozen roles/control sessions held; no file-hash substitute |
| Fence or control session is lost | Disposable keeper/control/lock connection loss, PID/backend restart and failed handoff: irreversible challenge invalidation, no auto-LOGIN restore |
| Existing authority cannot contain every write path | Negative preflight with insufficient existing bootstrap authority, unknown writer or unguarded helper: explicit STOP/escalation without grants |
| First activation has no compatible older release | Admission tests reject ProblemVersion 1 fallback; require exact reviewed C→C forward anchor; S3 version/package/map checks and verified A/B rollback separately |
| Final review cannot fit the activation deadline | TestCheckpointBudgetUses600SecondsNotSessionWindow; timeout retains state then requires separate exact recover/ForwardRequired deploy |
| Problem first and then Submission | Lifecycle sequence and direct issuer barriers; planned live process/permit readiness timestamps |
| Old or unsupported metadata response | Loopback old/new RPC, missing/unknown field 6; no operational old-server substitution |
| Premium or hidden learner metadata | Disposable non-owner User RPC negatives; live supplied-premium input denial and physical containment only |
| Problem proof becomes stale | TestSamePodContainerRestartPidReuseAndNamespaceChangeInvalidateProof plus image/config/node drift |
| Direct consumer authorization before readiness | Direct admit/refresh reject even after schema/inventory until current process metadata succeeds |
| Required fixture is absent | Disposable missing fixture STOP; operational absence never bootstrapped around gate |
| Verified runtime outlives its successful activation operation | Fake clock after original 600 seconds with journal verified/current process/valid session: continue existing bounded renewals, no activation extension |
| Expired activation or lost runtime session | Running activation expires; verified session/lease/observation loss revokes; replacement needs fresh checks under current authority |
| Approved v2 cache operation | Disposable active Redis + planned live exact-instance PING/v2 sentinel SET/GET/DEL, real DSA cache cold/warm |
| Legacy or unrelated Redis access | Active authenticated Redis NOPERM for v1/other namespaces/ACL/CONFIG; wrong credentials and timeouts cannot count as deny success |
| Configuration changed but old rules remain active | Real Redis old effective rules/new file negative, mounted Secret delay and wrong active process negative |
| Policy application or active verification fails | Failed Secret application/Recreate, missing allow or unexpected allow, wrong mount/credential -> STOP before completion |
| Cache reload preserves existing state | Disposable retained AOF/orderly restart and owner sentinel/credential continuity; planned live unchanged PVC and active allow/deny; process replacement invalidates attestation |

## Finding-specific release gates

G1-01: the reviewer approves the final current tuple, not a reusable manifest
reference. Formal examples include missing independent input/source and seven
schema-valid contextual vectors; runtime denial/equality checks are still future.

G1-02: prove actual existing bootstrap authority and every writer path before
unsafe implementation. Retain coordinator sessions and old-writer sealing,
durable service NOLOGIN, actual table locks and live keeper status across exports,
review and first signed process permit. Invalidations must retain failure fences;
files alone do not prove database state. Unknown privileged writers, missing
permission or inability to guard a helper means STOP/escalation, not a new grant.

G1-03: distinguish process-scoped activation from verified-session runtime. Test
same-Pod replacement, container/main-process start and namespace; healthy verified
runtime after activation deadline must continue only under the existing session.

G1-04: exact C→C forward-anchor selection needs independent existing-policy
approval and actual source/digest/version/experiment/package checks. It is not
rollback evidence. A later S3 A/B drill needs two actually reviewed compatible
receipts and verified A; a live S2 two-version rollback remains unexecuted until
a compatible canonical target exists. Final nonce approval must fit original
600 seconds; the two-hour window provides no extension. Prepare source audit,
backups, images, reviewer availability and active Redis before operation admission.

G1-05: controlled persistent-data-preserving Redis application is not complete
until the running instance passes authenticated allow/deny under unchanged
credentials and its bound process/volume/ACL is verified. No runtime ACL admin,
real session inspection, flush or special broad key selector is allowed.

M1-03 A01–A24 staging map: execute live DSA public/own/staff catalog, filter
intersection/count/page/order, authoring/update conflict, package permissions,
HTTP/business errors, Run/Submit, histories/detail, SSE, rejudge/profile stats,
RPC/cache and session/role checks against the observed canonical source. Exercise
supplied premium/unknown/malformed input denials without storing premium. Stored
premium owner/non-owner/Hidden/Published, cache corruption and imported-history
injection remain disposable-only evidence from M1-03 and this follow-up; never
inject them into operational databases. Record each inapplicable/unexecuted live
case with its exact disposable evidence rather than marking all live cases PASS.

Retain independent approvals, actual guest platform/probe hashes, immutable
source/bundle/images/config, database target/version/CHECK fingerprints, current
operation/epoch/boot bindings, reviewed snapshot/provenance hashes, sanitized API
status/business codes and no-effect counters, recovery receipts, logs/metrics and
both final deallocated states. No source, token, PII, signed URL or private
inventory payload enters committed evidence. Final review is independent and
neither OpenSpec change is archived by this authorization.
