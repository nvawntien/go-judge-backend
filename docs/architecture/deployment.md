# AstraCode staging delivery

> Current owner-directed policy: [ADR-0017](adr/0017-s2-on-demand-and-application-gitops.md) supersedes all S2 time-window, off-time, session-authorization and mandatory shutdown clauses below. S2 operates on demand through Azure Portal, including 24/7 within credits/budget. S3 is deferred until features and production are complete. GitHub Actions CI/publication → Argo CD application CD is being implemented; the historical path below does not establish a completed cutover. Use [current S2 operations](s2-operations.md).

## Azure topology

ADR-0004 defines separate App and Judge VMs for S2 Staging and temporary S3 Testing. Terraform state, release receipts and environment data have separate scopes. The S2/S3 candidate uses Korea Central and Ubuntu 24.04 x64. App runs the k3s control plane, ingress, application services and backing stores on `Standard_B4s_v2` with 4 vCPUs and 16 GiB RAM. Judge runs the k3s agent and judging workloads on `Standard_B2ls_v2` with 2 vCPUs and 4 GiB RAM. Each node has a 64 GiB Standard SSD LRS OS disk. App has a separate retained 64 GiB data disk. Korea Central is also the S4 storage candidate. [ADR-0004](adr/0004-azure-topology-and-subscription-layout.md) · [Preflight observations](../evidence/m0-13-phase-a.md#azure-preflight-observations)

Normal shutdown deallocates compute and retains managed infrastructure and App data. The candidate's reviewed replacement procedure preserves network identities and recreates one VM at a time. Workflow registration, Terraform operations and S3 drills have their own runbooks. [Terraform operations](../../infra/azure/README.md) · [S3 rollout and recovery](../../infra/azure/lifecycle/README.md#s3-pre-merge-rehearsal-and-cleanup)

## Release and operational lifecycle

Protected `develop` merges produce a canonical, write-once release receipt after exact-SHA CI. App pulls the approved immutable bundle through the protected deployment path. The separate `main` maintenance transition, legacy retirement and live workflow activation remain gated. S3 uses experiment-scoped artifacts with explicit cleanup deadlines. A production promotion may reference only the exact release accepted in S2. M0-13 exercises eligibility without deploying production. [Release publication and main transition](../../scripts/release/README.md)

Under Accepted ADR-0013, an infrastructure operator starts the pair manually in an owner-approved window. Azure-native daily auto-shutdown handles deallocation independently of GitHub. The operator checks actual power states and uses the emergency role if needed. Separate native GitHub Environment approval authorizes automatic deployment of the exact release. [Accepted ADR-0013](adr/0013-staging-lifecycle-control-plane-and-identity.md) · [Operator procedure](../../infra/azure/README.md#s2s3-vm-maintenance)

The App host records the approved deployment on its verified retained disk and uses both node observations, all three database histories and prior Submission termination to authorize workloads. Stale, expired and interrupted work remains fenced on restart. The cutoff closes tester and workload admission before scheduled deallocation. Compatible rollback retains schema versions. [Managed activation and rollback](../../infra/azure/lifecycle/README.md)

## Observability release transition (M0-14)

The implemented candidate adds one Alloy, VictoriaLogs, Prometheus and derived
Grafana image through an independently exact V2 inventory; historical V1 remains
strict. Compatible protected-main publishing/control-plane tooling must land
before canonical V2 publication, and the reviewed hash-bound App/Judge reader
package must be installed and verified before selecting V2 on hosts. Application
rollback retains compatible readers and original schema checks while retiring
monitoring/operator access. These are separate review/publication/maintenance/
deployment authorities, not consequences of a passing local fixture.
See [baseline operations](reliability-observability.md) and the
[canonical S2 sequence](../evidence/m0-14-s2-acceptance-plan.md).
