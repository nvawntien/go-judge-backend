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
