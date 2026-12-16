# Deployment architecture

Use the [canvas](canvas.md) for scope and [S2 operations](s2-operations.md) for operator guidance. A rendered manifest describes desired state. Only a dated observation establishes what actually ran.

## Environments and isolation

| Environment | Placement and purpose | Evidence boundary |
|---|---|---|
| Local | [Compose](../../docker-compose.yml) starts the core dependencies, migration runner, services and executor. Next.js can run separately. Feature stacks have additional wiring such as the [Contest harness](../../scripts/contest-local.sh). | Development topology only. See [development](../codebase/DEVELOPMENT.md). |
| S1 Production | Independent App and Judge pair, separate credentials, data and cluster. [Production Applications](../../infra/kubernetes/argocd-production/applications/) select main with manual sync. | Provisioning work is separate. No production rollout, live capacity or recovery acceptance claimed. |
| S2 Staging | Retained Korea Central pair. Automatic application reconciliation from develop. Authorized operators control VM power through Azure Portal on demand, including continuous operation within available funds. | [Staging recovery and rollback](s2-operations.md) and [December 12 monitoring acceptance](../evidence/m0-14-native-gitops-acceptance.md) apply to their recorded versions. |
| S3 Testing | Temporary isolated [testing overlay](../../infra/kubernetes/overlays/testing/) and experiment resources. | Azure exercises deferred until features and production finish. Ordinary CI continues. |
| S4 Shared | [Bootstrap](../../infra/azure/bootstrap/) separates Blob state, receipts and backup scopes. No application VM. | Storage provisioning alone cannot demonstrate restore. S5 is the cold reserve in [ADR-0004](adr/0004-azure-topology-and-subscription-layout.md). |

## Azure topology

[Terraform](../../infra/azure/environment/) defines NICs, public IPs, subnet and network security rules, VM identities and disks. A public address does not open a service port. S2 exposes TCP 443 on App to all source addresses. Traefik terminates HTTPS and routes the site and API traffic to the website and Envoy respectively. Envoy enforces the [route policies](../../envoy/routes.json). Argo and Grafana require their own authenticated access. Management, cluster control, internal RPC, data stores and Judge stay private.

App runs the K3s server, application pods, monitoring and stateful dependencies. Judge joins as an agent and isolates compilation and execution from the data host. Placement, [network defaults](../../infra/kubernetes/base/network-defaults.yaml) and [admission](../../infra/kubernetes/base/admission.yaml) constrain workloads. The split reduces interference but leaves one failure domain per role. See [capacity](workload-capacity.md) and [security](security.md).

Use separate AzureRM state per environment. [ADR-0016](adr/0016-authenticated-public-state-endpoint.md) permits the state endpoint over public HTTPS with Entra authentication and container-scoped RBAC. Preserve Blob leases, lineage and reviewed plans across changes. Backup access remains restricted. Deallocation retains managed disks and network resources. A replacement must verify retained storage before allowing writes.

## Publication, activation and rollback

1. PR checks cover the merge candidate. [Canonical publication](../../.github/workflows/publish-canonical.yml) binds the validated develop commit to immutable GHCR image digests and a release receipt.
2. The [staging updater](../../.github/workflows/update-staging.yml) verifies the receipt and commits [desired state](../../infra/kubernetes/gitops/staging/). [Argo CD](../../infra/kubernetes/argocd/) tracks core and Notification separately with self-healing enabled and automatic pruning disabled. GitHub Actions publishes artifacts. Argo applies application changes.
3. Quiesce affected writers before migration hooks. Check owning Goose histories, dependency readiness, rollout health and business smoke before accepting the version. Keep optional consumers, mail and frontend gates separate from backend readiness. A Synced Application cannot establish end-to-end delivery.
4. Promote the staging-tested digests through a release tag on the canonical source and a reviewed PR to main to S1, preserving [eligibility evidence](../../.github/workflows/promotion-eligibility.yml) and [promotion checks](../../scripts/release/promote_gitops.py). Observe the [Contest freeze](s1-release.md) and halt promotion on mismatched receipts, incomplete migration or failed smoke. Production requires its own authorization and manual reconciliation.
5. For compatible rollback revert the complete desired-state snapshot in Git, preserve database histories and retained volumes, then check Argo health and critical paths again. Keep compatible monitoring storage helpers. For incompatible schemas hold writes and use a forward correction or verified [recovery](data.md). An image revert cannot undo data changes.

## Historical procedures

[ADR-0017](adr/0017-s2-on-demand-and-application-gitops.md) supersedes S2 windows, minimum off-time and mandatory shutdown. M0-13 tester leases, host activation and [legacy run records](../evidence/m0-13-phase-a.md) describe earlier delivery. The [retired SSH workflow](../../.github/workflows/deploy-production.yml) grants no release authority. M0-14 reader and observability transitions remain documented in [reliability](reliability-observability.md).
