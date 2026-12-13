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

- [ ] 8.1 Capture actual Argo operation/revision, resources/managed fields, migration Jobs, owning histories/fences and grant provenance before controlled intervention; terminate obsolete operations through Argo and hold only necessary reconciliation.
- [ ] 8.2 Migrate only verified changed owning schemas and quiesce only their real dependent workloads, preserving owner locks/fences/compatibility and leaving Website/Envoy up for optional Notification changes.
- [ ] 8.3 Use independently reconciled core/Notification Argo lifecycle boundaries and bounded operations, exact immutable publications and native admission; Notification startup/migration/grant failure cannot gate unrelated core routes.
- [ ] 8.4 Correct authoritative Notification managed grants without changing released migration bytes; verify schema3/4 repeated reconciliation against managed owner/runtime identities, owner-private effect/position guards and approved lock EXECUTE.
- [ ] 8.5 Restore actual deployer access through retained secure procedure and rotate compromised Notification runtime credential without exposing passwords, hashes, tokens or DSNs.
- [ ] 8.6 Run applicable source/security tests and CI, obtain genuine independent exact-head review, then publish/select corrected immutable release through canonical GitHub Actions→Argo path.
- [ ] 8.7 Verify actual Website200, problems200, anonymous me401, Ready Envoy/core, clear fences, retained schema/data, corrected desired state and automated/self-heal restored, including isolated Notification failure and repeated reconciliation.
- [ ] 8.8 Verify both retained S2 VMs restart and recover without manual SQL/replica correction. Preserve production/S3 and keep unaccepted workers off.
