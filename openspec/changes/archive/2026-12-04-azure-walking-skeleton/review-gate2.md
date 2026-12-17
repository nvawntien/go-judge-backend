---
change: azure-walking-skeleton
gate: 2
round: 2
max_rounds: 3
reviewed_commit: 256e41e4346d3be003cff2e14d7e535b390ab333
risk: high
verify: pass
status: approved
---

# Gate 2 - M0-13 Azure Walking Skeleton

## 1. Review scope and provenance

- Date: 2026-12-04 (Asia/Ho_Chi_Minh).
- Repository: `nvawntien/astracode`; [PR #80](https://github.com/nvawntien/astracode/pull/80).
- Implementation branch: `feature/m013-s2-acceptance`.
- Initial final-review head: `aa6f382f6b896aa29c27ccb43d5434250bd11a22`.
- Approved final head: `256e41e4346d3be003cff2e14d7e535b390ab333`.
- Base: `develop` at `28ff641164098d541ae5e4ea4619ebb9b0f06048`.
- Final merge: `492458ffe3999908988c80696284bcf57866211d`, merged 2026-12-03 18:00:54 UTC (2026-12-04 01:00:54 Vietnam). The PR is merged, not draft. Independent GitHub commit readback confirms both merge parents and that its tree is identical to the approved head (tree `9ccd45ca3fc1448e9c825075d670f0165a8df696`).
- Scope: final implementation, final drain correction, acceptance evidence and bounded dispositions for `environment-delivery` (ED-01 through ED-10). Review the 15-task OpenSpec change against its proposal, design, delta spec, progress, Gate 1 history, accepted ADRs and `docs/process/workflow.md` sections 4, 6 and 7; use the repository PR template for Gate 2.
- Addresses NFR-D01/D02/D04/D06/F03 and the supporting migration, rollback, isolation, recovery and FinOps requirements identified in the proposal. Follows ADR-0004, ADR-0006 as applicable, ADR-0011, ADR-0012 and ADR-0013. This is an infrastructure enabler, not a new business feature.
- This is a record of the independent ChatGPT technical review completed before the owner merge, plus subsequent merge verification. It is not a Codex self-review or a native GitHub review submission. No separate Claude Code review or independent human approval is evidenced; the native PR reviews endpoint returned no review rows. The project owner explicitly accepted ChatGPT technical review and authorized an M0-13-only owner merge/approval exception. Do not generalize that exception to later milestones or unrelated releases.

## 2. Acceptance decisions and sequencing

The previously accepted M0-13-specific sequencing allowed the separate main maintenance transition and protected canonical S2 acceptance before final implementation closure. PRs #73/#78/#79 and #81/#82 are recorded in the existing evidence register. The standing owner-only approval policy is narrowly bound to the reviewed M0-13 release contexts; actual owner approvals must never be described as independent human approvals.

The November 30 bounded S3 decisions and December 4 bounded final S2 decision are explicit owner-approved reductions of required milestone experiment coverage, not changes to general runtime safeguards. All 15 tasks are checked under the revised criteria. Original failed and deferred experiments remain failed or deferred. The December 4 decision accepts the verified historical canonical deployment and read-only promotion eligibility, plus the reviewed offline corrections; it does not require another canonical publication, VM startup or live deployment of the final correction merely to archive M0-13. This does not assert that the final merged tree itself has been published and tested in S2.

## 3. Final finding dispositions

| ID | Severity | Disposition | Evidence |
| --- | --- | --- | --- |
| G2-01 | P1 | Resolved | The review of `aa6f382` found that `infra/azure/lifecycle/drain_work.py` could attest clean drain when the journal had `in_flight=None` but App runtime observation contained an active `migrate` process. At `256e41e`, the code explicitly raises `RecoveryRequired("active migration prevents clean drain")` before retained-work probes or attestation. `CleanDrain.test_running_migration_with_no_in_flight_operation_never_attests` covers the mismatch and asserts neither probe nor activation call executes. The author reports red-before/green-after reproduction; reviewer inspected the actual delta and hosted execution of the corrected lifecycle suite. |
| G2-02 | Historical live failure | Offline correction verified; live proof deferred | On December 3 the valid `astra-poller` identity received HTTP 403 on GET `node-observation`. Each existing namespaced `release-rollout` Role now grants only `get` on that named ConfigMap. Producer/issuer privileges, admission protection against reserved ConfigMap creation, Secret isolation, and independent emergency cleanup remain unchanged. Closing observations are checked against both node epochs, kernel boots, freshness and process fields. Positive prior Submission exit and in-flight fencing remain required. The historical failed journal remains intact. No claim that the corrected source is deployed. S2-FU-01 remains open. |
| G2-03 | Review process | Accepted by explicit owner decision | Exact-head technical review precedes the actual owner merge. Record the M0-13-only exception; no native independent reviewer approval is claimed. |
| G2-04 | Operational evidence | Accepted within bounded milestone scope | The recorded real S3/S2 evidence and explicit failed/deferred dispositions satisfy the revised acceptance policy. Do not replace missing experiments with inferred passes. |

No remaining blocking finding in the reviewed scope. The final correction changes four files relative to `aa6f382`: `drain_work.py`, `test_rollout.py`, the existing evidence register and `progress.md`. No additional RBAC, release policy, infrastructure or business API change was introduced by that correction.

## 4. Implementation and scenario assessment

This is a requirements-to-evidence summary. The full criterion matrix and individual residual-risk procedures are in `docs/evidence/m0-13-phase-a.md` and the design's deferred acceptance registers. Historical cloud observations are taken from the committed sanitized evidence, not from a direct Azure session by the reviewer.

| Requirement / scenario family | Implementation and evidence | Disposition |
| --- | --- | --- |
| ED-01 reproducible environment, retained resources | Azure Terraform, retained App disk, k3s/cloud-init, recovery of retained identities; actual final cleanup preserved original lineage, 42 resource identities, serial 28 and no-change plan. | Verified observed subset; S3 recreation 27.812h versus 2h remains FAILED; destructive App replacement/further restart deferred. |
| ED-02 restricted ingress and execution | Pinned Kustomize configuration, trusted workload templates, sandbox and IMDS denial recorded in S3, scoped admission/RBAC, actual S2 HTTPS/mTLS and missing-client rejection; guarded executor binding and six smoke paths. | Verified observed isolation and functional paths; no broader production or high-concurrency security assurance claimed. |
| ED-03 release provenance and receipts | Immutable bundle and source binding, protected publication/reader paths, staged artifact, canonical receipt verification and exact executor binding. | Verified for the accepted release; no new publication authorized. |
| ED-04 protected deployment approval | Native delivery run 47125861058 and reviewed M0-13-only owner approval policy; actual owner requester/approver recorded. | Verified with owner self-approval, not independent native review. |
| ED-05 operating windows and off-time | Actual temporary native cutoff, independent early deallocation, measured historical 21h 7m 8.630s off-time; normal guest/native windows restored. | Verified historical observations; current interval at final readback had not yet elapsed 12h. Future startup still requires fresh authority and actual off-time verification. |
| ED-06 managed migration and activation gate | Reviewed guarded rollout, migration histories (versions 1/1/1), operation journal, recovery and runtime permits; successful actual S2 recovery. | Observed recovery verified; forced mid-DDL and additional controlled stale-work/interruption drills deferred. |
| ED-07 compatible rollback | Recorded S3 A/B rollback 110.8s, no schema downgrade; S2 lacks distinct previously verified canonical target. | S3 only verified; S2 15-minute rollback DEFERRED, NOT PASSED. |
| ED-08 drain and shutdown | Actual independent cleanup and Azure power observations; original automatic drain FAILED; narrow observation RBAC and fail-closed correction validated offline. | Historical failure preserved; live corrected drain, controlled partial shutdown and notification receipt deferred. |
| ED-09 promotion eligibility | Protected native run 47152720800 completed successfully after exact release and owner-approval evaluation. | Verified read-only eligibility; no production deployment or Git tag. |
| ED-10 acceptance, sizing, cost and alerts | Actual canonical/browser evidence, historical running-bin CPU and guest RAM/disk, budget and separately resolved credit-lot evidence. | Provisional Walking Skeleton sizing verified; detailed capacity, billing/session-cap reconciliation and notification delivery deferred. |

### Accepted exact release

- Source: `a72fb5ba40162e6bdba34276846125b90d73c131`.
- Bundle: `sha256:7c6b2602128242e68ab15f5e86e3017d5b1cf199090dcc5a5654e876cc612179`.
- Executor: `sha256:203df472ee2db09f46b1c8f90085e0bb52aa0c998565d7c84bb509c22d4f6f0e`.
- [S2 delivery 47125861058](https://github.com/nvawntien/astracode/actions/runs/47125861058): success, staged artifact and six smoke paths. Committed evidence records actual browser trusted HTTPS/mTLS, sign-in, catalogue, Run Code and submission #4 ACCEPTED.
- [Read-only eligibility 47152720800](https://github.com/nvawntien/astracode/actions/runs/47152720800): success, mapping `v0.0.0-m013-acceptance`, main revision `b58ebf4`, actual native owner approval; Azure login and evaluator succeeded. The earlier failed run 47147741726 remains historical FAILED.
- These runs validate the accepted canonical release, not the subsequent offline drain fix or final merged source. No production capacity/readiness claim.

## 5. Verification provenance

| Check | Result / provenance |
| --- | --- |
| Task checklist | 15/15 checked; inspected directly. Bounded criteria only. |
| [CI 47167500626](https://github.com/nvawntien/astracode/actions/runs/47167500626) | SUCCESS; GitHub synthetic merge candidate `6f9292d` includes exact corrected head and base. |
| [Strict OpenSpec 47167500799](https://github.com/nvawntien/astracode/actions/runs/47167500799) | SUCCESS; actual strict command and 11 passed / 0 failed in logs. |
| [Exact-source read-only rehearsal 47167501026](https://github.com/nvawntien/astracode/actions/runs/47167501026) | SUCCESS; logs confirm checkout of exact corrected head, 11 strict OpenSpec items and actual executed tests. No publication asserted. |
| Hosted check inventory | 38 success, 2 intentional skips, zero failures/cancellations. Skips: standalone CI release-evidence recorder without explicit source input; rehearsal image classification with explicit source. Image verification builds ran. |
| [Hosted deployment checks](https://github.com/nvawntien/astracode/actions/runs/47167500626/job/144471516307) and [exact-source checks](https://github.com/nvawntien/astracode/actions/runs/47167501026/job/144471515134) | Reviewer inspected actual logs; 65 lifecycle, 28 guarded-apply, 22 policy, 3 delivery, 8 receipt, 19 transition and 11 cloud-init tests reported passing in both jobs (65/28/22 independently rechecked in final round). |
| Local full `make test`, quick verifier, strict OpenSpec and diff check | PASS per author and committed evidence; not independently rerun on the full local checkout by reviewer. |
| Disposable Kubernetes native authorization, retained Role reconciliation, Kustomize/schema checks, Terraform environment/bootstrap tests, local credential scan | PASS per author and committed evidence; reviewer inspected relevant RBAC and test changes, not a direct rerun of the local disposable cluster or Terraform. |
| Historical live cloud exercises | Actual delivery and eligibility workflow outcomes independently verified. Other Azure observations, raw billing values and host journals are based on the sanitized evidence register; reviewer has no direct Azure or private operator-file access. |
| Post-merge develop checks | [OpenSpec 47168956828](https://github.com/nvawntien/astracode/actions/runs/47168956828) successful at merge revision. [Publish canonical container release 47168956732](https://github.com/nvawntien/astracode/actions/runs/47168956732) was in progress at review-record preparation. Its candidate verification is not evidence of publication. Recheck terminal result and actual publish job skip before formal closure. The main reusable workflow gates publish on `M013_PUBLICATION_ENABLED == 'true'`. Do not enable it to obtain a green publication result. |

## 6. Gate 2 PR checklist

| Checklist item | Result |
| --- | --- |
| CI green | PASS on approved head; post-merge verification is a separate final closure check. |
| Local verifier | PASS reported; see evidence and local verification provenance above. |
| Delta scenarios covered by test/manual evidence (NFR-D09) | Dispositions recorded for ED-01 through ED-10. Deferred live drills are accepted only by the explicit M0-13 bounded scenarios, not marked passed. |
| Cross-agent review / findings resolved | PASS under the owner-directed alternative ChatGPT technical review; G2-01 resolved. No separate Claude Code review is asserted. |
| Doc impact | PASS within bounded scope; see section 7. |
| Unfinished user-facing behavior behind a flag | No new unfinished business feature. Staging admission and publication/delivery are gated; both flags reported false at last readback. |
| Scope and debug leftovers | No new blocker in inspected diff. Final P1 correction limited to targeted implementation/test/evidence. Fixture diagnostics avoid response bodies and credentials. |
| Secrets/private data | No secret identified in reviewed changes; author reports changed-line credential scan. Not a comprehensive independent secret audit of repository history. |
| UI screenshots | N/A to source changes; actual browser acceptance separately recorded. |

Checks not run by reviewer: full local test suite, live Kubernetes/Azure, direct raw billing/credit/state access, new rollback/interrupt/restart/cutoff drills, notification delivery and production/contest load tests. These are either author-verified offline, historical evidence, or explicit deferred experiments. No waiver of general controls.

## 7. Documentation and compatibility

- Behavior: `environment-delivery` delta spec includes the explicit bounded S3 and S2 acceptance scenarios. Canonical specs must be generated by OpenSpec archive only.
- APIs/events/data: no new business interface or ownership change required by the final correction; existing contracts remain in force. Operational startup, migration readiness, scoped identities, protected deployment and retained-data requirements remain binding.
- Structure, deployment, security and paid resources: existing proposal/design, accepted ADR-0012/0013, Azure/lifecycle/Kubernetes/release runbooks, evidence register and delivery-plan checkpoint record the implementation and risk. The broader architecture document set belongs to M0-15; full observability belongs to M0-14. Do not invent these documents or reopen accepted ADRs solely for archive.
- Final source correction is not installed on S2. A future authorized operation must install the reviewed host package and scoped Roles, reconcile the existing recovery-required journal and verify live access/termination before relying on graceful drain. No migration kill, schema downgrade, state reset or broad privilege grant is approved.

## 8. Residual obligations and safe checkpoint

Preserve all nine S2 follow-ups exactly as documented in `design.md`, including owners, risks, mitigations, prerequisites, triggers and success criteria:

| ID | Outstanding proof |
| --- | --- |
| S2-FU-01 | Live corrected automatic drain and active-work cutoff. |
| S2-FU-02 | Distinct compatible canonical S2 rollback within 15 minutes. |
| S2-FU-03 | Controlled stale-work recovery. |
| S2-FU-04 | Controlled workflow interruption and partial shutdown. |
| S2-FU-05 | Further retained-data persistence after restart. |
| S2-FU-06 | Detailed workload and sustained capacity measurements. |
| S2-FU-07 | Detailed billing and per-session cap reconciliation. |
| S2-FU-08 | Actual native shutdown notification receipt. |
| S2-FU-09 | Actual Azure Budget notification delivery. |

Preserve the S3 27.812-hour failed recreation, forced mid-DDL and destructive App replacement deferrals, and all seven S3 operational follow-ups. Do not turn these into passing claims upon archive.

Provisional sizing remains B4s_v2 App / B2ls_v2 Judge, concurrency 1. Guest memory 2256/15982 MiB and 695/3905 MiB; running-minute CPU means 32.98% and 25.53%. These are historical observations, not a sustained load benchmark. Budget currentSpend USD 3.542937 and the USD 80 budget are not invoice or session-cap evidence. Separate S2-associated billing profile reports currentBalance 100, estimatedBalance 95.59 and pendingEligibleCharges -4.41 USD; credit-lot expiry 2027-11-26 is not verified subscription expiry. Detailed ActualCost returned 429. Estimates only: USD 0.26/pair-hour, USD 29.30/month retained and USD 60.50/month at four hours/day. Notification delivery remains unverified.

Last documented final independent Azure readback December 3 17:43:05 UTC: both VMs deallocated and provisioning succeeded. Normal native cutoffs 11:00 UTC, temporary Tester-HTTPS absent, both enable flags false. Last guarded cleanup records original lineage, 42 resource identities, serial 28 and no-drift plan. No new remote state pull or Azure operation was performed by the reviewer. The failed automatic-drain journal is not rewritten. Retained resources can still incur charges while off.

## 9. Final verdict and archive handoff

**APPROVED - Gate 2 technical review of `256e41e4346d3be003cff2e14d7e535b390ab333`; owner merge verified at `492458ffe3999908988c80696284bcf57866211d`.**

All 15 revised milestone tasks are satisfied under the explicit owner-approved bounded final acceptance. The P1 finding is resolved. No remaining blocking finding in reviewed scope. This approval does not certify unperformed cloud drills, production capacity, live installation of the drain fix, or publication of the final merged tree.

The change is eligible for the established archive follow-up under workflow section 4 step 9. Place this record at `openspec/changes/azure-walking-skeleton/review-gate2.md` before archiving, reconcile progress and review references with the actual merge, then run strict validation and `openspec archive azure-walking-skeleton --yes`. Confirm the generated `openspec/specs/environment-delivery/spec.md`, preserved archive artifacts and stable links to S2/S3 follow-ups. Do not edit canonical specs directly. Use the repository-protected follow-up commit/PR process on develop, verify actual required checks and integration, update the delivery plan/issue and close the issue only after verified archive integration. The historical canonical S2 evidence is accepted under the explicitly revised M0-13 boundary, not a substitute for future release acceptance.

Both flags must remain false. Recheck the post-merge candidate workflow to distinguish verification builds from publication and preserve the observed result. Do not start VMs, publish a successor solely for closure, deploy staging/production, alter infrastructure or begin M0-14. No independent human review, GitHub approval action, archive execution or issue closure is claimed by this document.
