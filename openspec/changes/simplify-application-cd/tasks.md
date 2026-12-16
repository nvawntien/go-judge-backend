## Implementation

- [x] 1. Preserve Notification work and deliver Codex1 handoff; inspect PR118/122/123 and current S2 state/budget. Verify coordination link and retained-state readback.
- [x] 2. Implement ADR-0017 S2 on-demand policy in Terraform and live schedules; preserve state security/lineage and resource identities. Verify focused Terraform tests, schedule readback and replacement-free plan.
- [x] 3. Start S2 and inspect retained storage, K3s, operation journal and schema before changing workloads. Verify actual node and data state; no S3 operations.
- [x] 4. Install minimal authenticated TLS Argo dashboard and staging Application; adapt existing migration/dependency/activation safely. Verify Argo health and actual website endpoint.
- [x] 5. Connect passing image publication to digest-pinned desired-state updates with loop/stale-build protection. Verify CI and an actual subsequent staging deployment.

Owner-directed continuation of4/5: consume accepted feature runtime source in
independent S2 increments through the same publication/Argo path. Notification
backend TLS/Redis/probe readiness precedes gateway forwarding and frontend build
opt-in. Keep unavailable consumers off; no new migration or feature acceptance
is inferred from deployment configuration.
- [ ] 6. Configure manual production GitOps and exact staging-artifact tag/promotion without production release. Verify digest equality and staging Git-revert rollback.
- [ ] 7. Retire obsolete guest CD after cutover and reconcile runbooks, agent instructions, acceptance and owner planning suggestions. Verify no competing controllers, make test, strict OpenSpec and final diff.

## 8. Owner-authorized emergency failure isolation

- [x] 8.1 Capture actual Argo operation/revision, resources/managed fields, migration Jobs, owning histories/fences and grant provenance before controlled intervention; terminate obsolete operations through Argo and hold only necessary reconciliation.
- [x] 8.2 Migrate only verified changed owning schemas and quiesce only their real dependent workloads, preserving owner locks/fences/compatibility and leaving Website/Envoy up for optional Notification changes.
- [x] 8.3 Use independently reconciled core/Notification Argo lifecycle boundaries and bounded operations, exact immutable publications and native admission; Notification startup/migration/grant failure cannot gate unrelated core routes.
- [x] 8.4 Correct authoritative Notification managed grants without changing released migration bytes; verify schema3/4 repeated reconciliation against managed owner/runtime identities, owner-private effect/position guards and approved lock EXECUTE.
- [x] 8.5 Restore actual deployer access through retained secure procedure and rotate compromised Notification runtime credential without exposing passwords, hashes, tokens or DSNs.
- [x] 8.6 Run applicable source/security tests and CI, obtain genuine independent exact-head review, then publish/select corrected immutable release through canonical GitHub Actions→Argo path.
- [x] 8.7 Verify actual Website200, problems200, anonymous me401, Ready Envoy/core, clear fences, retained schema/data, corrected desired state and automated/self-heal restored, including isolated Notification failure and repeated reconciliation.
- [x] 8.8 Verify both retained S2 VMs restart and recover without manual SQL/replica correction. Preserve production/S3 and keep unaccepted workers off.

## Production preparation under tasks 6 and 7

- [x] Demonstrate isolated S1 placement with mocked Terraform plans, disabled shutdown schedules, separate Entra backend checks and launch ingress closed.
- [x] Exercise the protected v14 migration image and SQL on disposable PostgreSQL with the candidate coordinator, including post-Goose interruption, scoped recovery and repeat reconciliation.
- [x] Render the F-18 selection as an offline portability probe and check all image identities, Kubernetes schemas and native admission. This older selection cannot be promoted.
- [ ] Verify first-boot control, grants, S1 destination and renewable TLS against the approved independent environment.
- [ ] Verify S4 restore and compatible rollback, then bind the final accepted staging release to the protected promotion workflow. Keep publication and activation distinct.
- [x] Rehearse a fresh operator login bundle, retained partial installation, restoration into a separate pristine data directory and verified first install. Verify an isolated database-only restore and encrypted synthetic recovery set.
- [x] Exercise tag mismatch, changed selection, extra resources and re-adoption of an existing receipt with a pinned v14 render and mocked remote services.
