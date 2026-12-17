# ADR-0017 — S2 on demand and application GitOps

| Field | Value |
| --- | --- |
| Status | Proposed |
| Date | 2026-12-11 |
| Direction | Explicit owner final-sprint directive and mandatory S2 policy update; technical implementation and review remain open |
| Supersedes | All S2 time restrictions in ADR-0004, ADR-0013 and subsequent related decisions, including ADR-0016's final S2 startup prerequisite |

## Context

Time windows and custom delivery ceremonies delay a usable staging environment during the final sprint. The owner requires on-demand S2 and a simple separation of CI, application CD and VM operations.

## Decision

Authorized operators may start and deallocate the existing S2 App and Judge VMs through Azure Portal at any time. S2 has **no fixed operating hours, minimum VM off-time, mandatory scheduled shutdown, maximum session duration, session-specific startup authorization or mandatory emergency timer for ordinary operations**. S2 may run continuously, 24/7, subject to available Azure credits and budget. Disable both S2 automatic shutdown schedules and remove conflicting time gates from Terraform, guest services, deployment workflows and operating instructions. Expired session grants are irrelevant to ordinary S2 operations. No replacement session-approval framework applies.

Budget alerts, cost monitoring, Azure RBAC, infrastructure security, manual emergency shutdown and data protection remain mandatory. Retain Entra-only state access, disabled Shared Key and anonymous access, scoped RBAC, native state locking and lineage, persistent disks/databases, secrets, gateway authentication, judge sandbox isolation and resource limits. Ordinary restart must reconcile verified retained state without a release-recovery ceremony; an actual uncertain migration still requires diagnosis.

The owner additionally authorizes inbound TCP443 from `0.0.0.0/0` on **S2 App only**, using `staging.astracode.app` and its existing TLS certificate. No team source-IP maintenance, VPN or session tester lease applies to public HTTPS. Serve Argo at `/argocd` with strong authentication, appropriate RBAC, anonymous access disabled and secured administrator credentials. Normal application authorization remains at the gateway/services. Keep SSH, Kubernetes API, databases, brokers, internal ports and Judge infrastructure private. Preserve the NSG and firewall and unrelated environments' restrictions. This narrowly supersedes conflicting S2 source-IP, tester-session and mandatory client-certificate ingress clauses in prior decisions; it does not relax backend or sandbox isolation.

GitHub Actions retains CI and immutable image publication. Argo CD handles application CD: `astracode-staging` tracks `develop` automatically; `astracode-production` tracks `main` with manual Sync. Preserve feature branch → PR to develop → CI → develop → staging → release tag → main → production. Production reuses the exact staging-tested image digests. Use the existing infrastructure, registry and manifests; keep automatic pruning disabled initially. Git revert and Sync provide compatible rollback without database downgrade. Retire direct application deployment only after the replacement works; never run competing controllers.

S3 dedicated Azure Testing is **Deferred** until all features are completed, production is successfully deployed and benchmark/evaluation begins. Do not start or provision S3 or make its acceptance a deployment prerequisite. Preserve its definitions and historical evidence. Ordinary software tests continue.

## Scope and verification

This decision supersedes only conflicting S2 timing/CD clauses and S3 activation prerequisites. Other decisions and historical evidence remain unchanged. Source configuration, live installation and verified operation are distinct: schedule readback, Argo health and a real website smoke check establish their respective outcomes. Protected branch/security rules still apply. This ADR creates no new approval gates and does not authorize an unfinished production release.
