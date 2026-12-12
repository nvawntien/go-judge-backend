## Context

Current develop is9b3c1f7c. S2 has two retained, deallocated VMs and session-bound host activation. PR118 contains retained-B recovery preparation, PR122 narrow diagnostics, PR123 the owner-approved Entra-only public state policy. Reuse relevant source selectively; preserve all original branches and evidence. Architecture references: docs/codebase/{ARCHITECTURE,FLOWS,DATA}.md, ADR-0004/0013/0016 and new ADR-0017.

## Decisions

Use existing K3s, GHCR, Kustomize overlays and native Argo Applications. No new GitOps repository or controller. Disable S2 schedules in place and permit unrestricted S2 operating times while preserving S3 definitions. Retain Azure Portal RBAC power operations and budget monitoring. Entra state access, locking, lineage and retained resources cannot change.

Use one Argo instance only if actual cluster topology supports separate production safely. The first native activation may restore the already published canonical A images/configuration when all three actual schemas and catalog fingerprints match its1/1/1 package; it is a restoration, not acceptance of later features. Establish actual retained journal, disk, schema and workloads before migration. Reconcile backing services before forward migration, verify schema before application activation and preserve single Submission/outbox replacement. Keep executor isolation and admission protections. Session expiry must not gate normal restart; uncertain migration outcomes still block unsafe activation.

Publish immutable image digests only after existing CI/OpenSpec succeeds. Version desired state through normal protected PRs if branch rules prohibit bot writes. Compare current branch/source before updating, never force-push, and exclude manifest-only publication changes from rebuild triggers. Production promotion copies staging-tested digests without rebuild. Tag identifies that exact version. Disable obsolete guest CD when Argo takes ownership.

Secure dashboard uses TLS and authenticated accounts/RBAC through existing ingress, preferably existing team identity. No public Kubernetes API. Logs/events/resource health available in dashboard. Rollback is Git revert/Sync subject to existing schema compatibility.

Owner follow-up authorizes only S2 App TCP443 from0.0.0.0/0, existing staging hostname/TLS and Argo /argocd. Remove S2 source-IP and session/client-certificate public ingress prerequisites; retain gateway auth, Argo authentication/RBAC, disabled anonymous access and private management/backends/Judge. Owner selects a dedicated GitHub App version writer and will configure its ruleset exception; no protected bypass is inferred before that configuration exists.

## Contracts and documentation

NON-BREAKING: application API/event/gateway contracts unchanged. Deployment operation changes only. Update deployment architecture, Azure/release runbooks, agent instructions and directly affected CI documentation. Provide suggested owner planning changes without editing owner-maintained plans. Preserve historical acceptance results.

NON-BREAKING S2 activation: after actual private Notification schema3/mTLS/Redis
readiness, select the accepted generator's five existing Inbox/ticket/SSE routes
in the staging overlay only. Keep the canonical default profile and S3 off.
Mount only the dedicated upstream CA and gateway client Secret read-only, preserve
exact approved PodTemplates and permit only Envoy-to-Notification TCP8084.
The publisher binds the selected profile's existing log identity like the default
profile; its immutable receipt remains the GitOps configuration authority. Native
Sync starts Notification before Envoy. Frontend opt-in is a later increment after
actual gateway readiness; no new API, producer, consumer, migration or auth contract.

## Risks

Existing manifests are inactive templates with guarded host launch and cannot simply be auto-synced. Complete and verify a safe cutover before enabling auto-sync. No live production release. Real smoke, subsequent update and rollback remain unchecked until executed.

For on-demand application Pods, native Kubernetes lifecycle replaces only session-bound launch wrappers and host permit volumes. Keep the exact approved PodTemplate/image/placement admission checks, Recreate with one Submission writer, app startup schema checks, secrets isolation, judge hostUsers:false, execution network isolation and all resource limits. Preserve the retained legacy journal as history and stop old managers before ownership changes. Schema-changing desired state must use an ordered native migration Job reusing the existing Goose/coordinator implementation before app activation; no unsupported schema update may auto-activate.
