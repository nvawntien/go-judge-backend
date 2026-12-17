Addresses: NFR-D01, NFR-D02, NFR-D04, NFR-D06, NFR-F03 | Follows: ADR-0004, ADR-0006, ADR-0011

## Why

M0-13 needs a reproducible staging environment that runs the existing AstraCode stack and can demonstrate that an approved, immutable release works end to end. The current Compose and SSH workflows provide a runtime reference. The Azure topology and its delivery and staging controls need implementation and evidence.

## What Changes

- Provision isolated two-VM environments from one Terraform definition, with a separately managed App data disk, shared state in S4, scoped identities and budget alerts. Use k3s and Kustomize to deploy the existing application and its dependencies. Keep Compose for local development.
- Publish one immutable release per passing `develop` merge. Register the staging deployment workflow on protected `main` through a separate owner-authorized maintenance PR and retire the legacy tag-based delivery entry points. After separate startup and deployment approvals, deploy the exact published release to S2, run the reviewed migrations, verify readiness and smoke-test the stack. Define how a protected semantic tag will reference the staged release for future production promotion.
- Use owner-approved operating windows, manually start the VM pair, and schedule Azure-native daily deallocation independent of GitHub. Verify both actual VM states and the daily off-time floor while retaining persistent data. After an interrupted rollout or migration, gate application and judging processes on verified recovery before reopening staging.
- Split implementation into **Phase A**, which produces and verifies the infrastructure and delivery assets offline, and **Phase B**, which requires explicit project-owner authorization and real Azure preflight, S3 experiments, S2 deployment and acceptance evidence. [Preflight evidence](../../../../docs/evidence/m0-13-phase-a.md#azure-preflight-observations)
- The recorded M0-13 sequencing exception requires completed Phase A and authorized S3 evidence from the exact reviewed candidate SHA and isolated rehearsal artifacts before Gate 2. See the [Gate 1 Round 2 record](review-gate1-round2.md) and [recorded Phase A authorization](https://github.com/nvawntien/astracode/commit/aa4b7b9b09da9383085e0b9d774a2c647dd98e55). Post-merge S2 tasks stay open until the protected `develop` release passes approved deployment and acceptance. S3 rehearsal evidence is ineligible for production promotion. Failed S2 acceptance normally keeps the change open for a reviewed fix. The December 4 bounded final S2 decision below governs the remaining milestone evidence; archive still requires final technical review and owner merge, all fifteen revised tasks, real canonical S2 success and traceable deferred obligations. [Task boundaries](tasks.md)
- The explicit November 30 owner approvals bound Task 2.3 recovery acceptance to observed post-migration recovery, Judge recovery with preserved identities and App reboot persistence, and Task 2.4 to sufficient existing real-cloud inventory, metrics, cost and lifecycle evidence. Forced mid-DDL interruption, destructive App replacement and seven remaining S3 operational drills stay [DEFERRED, NOT PASSED](design.md#deferred-acceptance-follow-ups); the measured two-hour recreation target remains FAILED. The unused December 1–2 S3 sessions and spending authority are cancelled. These S3 evidence exceptions do not weaken implementation controls or themselves waive corresponding post-merge S2/final acceptance.


- On **December 4, 2026 (owner local date)** the owner explicitly authorized bounded final S2 acceptance for Tasks 3.3/3.4: reuse actual canonical deployment, six smoke paths, browser HTTPS/mTLS and ACCEPTED submission, eligibility, lifecycle and retained-resource evidence; correct the confirmed drain defect offline and pass security/regression checks. Remaining paid operational experiments, detailed workload metrics, unavailable cost reconciliation and notification receipt checks are **DEFERRED, NOT PASSED**, with individual future criteria in the [existing design register](design.md#bounded-final-s2-acceptance--december-4-2026). The December 3 automatic drain and S3 recreation timing remain FAILED. Fifteen completed tasks mean completion under these explicitly revised milestone criteria, not universal passage of the original drills, production readiness, installation of the new fix, merge or archive. General ED/NFR targets, runtime guards and future verification obligations remain intact. No live mutation, startup or spending is authorized by this final session.

## Capabilities

### New Capabilities

- `environment-delivery` — Recreate the staging environment, publish and verify immutable releases, enforce separate window and deployment approvals, and retain runtime and shutdown evidence.

### Modified Capabilities

## Impact

- Infrastructure, bootstrap, workload configuration, release publication, staging workflows and operator runbooks. Application APIs, Kafka and database ownership contracts remain in force. The managed deployment gate uses the existing `database-schema-migrations` requirements. The candidate executor follows Accepted [ADR-0012](../../../../docs/architecture/adr/0012-judge-executor-trust-boundary.md) and requires live S3 validation. The simplified staging operating model follows Accepted [ADR-0013](../../../../docs/architecture/adr/0013-staging-lifecycle-control-plane-and-identity.md).
- Scope excludes S1 activation or deployment, full observability (M0-14), the architecture document set (M0-15), Judge Worker scaling (M2-06), contest capacity tests (M2-07), full backup and disaster recovery (M2-08), continuous production operations (M3), new application features and unrelated refactors.
- M0-13 is a Gate 1 enabler dependent on M0-09. Supporting acceptance criteria cover compatible rollback (NFR-D03), reviewed migrations (NFR-D05), existing CI coverage (NFR-D07), scenario evidence (NFR-D09), sandboxing, secrets and private services (NFR-S05/S08/S09), and credits, budgets and staging off-time (NFR-F01–F03).
