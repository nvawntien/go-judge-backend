# M0-13 Kubernetes platform templates

> Current S2 policy is [ADR-0017](../../docs/architecture/adr/0017-s2-on-demand-and-application-gitops.md): on-demand Portal operations, public App HTTPS without IP/session/mTLS ingress gates, Argo application CD. The legacy session supervisors below are being retired. Native on-demand templates retain exact image/template admission, Recreate, database startup checks and judge isolation. Dedicated S3 remains Deferred; its existing fixtures are preserved. See [current status](../../docs/architecture/s2-operations.md).

Build the offline environments with `kustomize build infra/kubernetes/overlays/testing` and `kustomize build infra/kubernetes/overlays/staging`. Both use Kustomize v5.7.1. The .invalid hostnames and application image repositories are deliberate offline fixtures. Application digests come from local OCI descriptors. Authorized activation requires the selected bundle and independently approved template parameters.

The infrastructure operator owns namespace policies, RBAC, reference PodTemplates and admission bindings. Install platform objects and verify the API rejects negative fixtures before admitting workloads. The poller can modify named application Deployments and submit a bounded migration Job. It can read only the named `node-observation` ConfigMap in each workload namespace for drain evidence; it cannot mutate observations, read other ConfigMaps or Secrets, or list/watch ConfigMaps. It cannot modify the reference PodTemplates. Subject the trusted references and workload manifests to the same config and digest substitutions. The initial application replicas are zero and application admission parameters are closed. Backing stores can start for recovery. Kubernetes admission validates registered templates. The host launch supervisor checks each actual process start against its current permit.

Worker and the trusted executor share a Judge Pod, a bounded ephemeral testcase cache and a loopback gRPC endpoint. Only the executor container has elevated privileges and its cache mount is read-only. Only the Worker port is a Service. Recreating the Pod invalidates this derived cache. Guard binaries and per-workload permit directories are installed by the platform. The hosts and privileged daemon are trusted. Keep the ingress session authorizer closed until mTLS, current tester lease and release readiness succeed.

For offline verification run `tests/check-render.py KUBERNETES_OPENAPI TRAEFIK_CRDS TESTING_RENDER STAGING_RENDER` with Python, PyYAML and jsonschema. Use Kubernetes v1.35.10 api/openapi-spec/swagger.json (SHA-256 `483500149ee52ce5753d75f5639101d985bb4f5e902cc05b1ba7627465d62446`) and Traefik v3.7.15 docs/content/reference/dynamic-configuration/kubernetes-crd-definition-v1.yml (`ecbe44ea9b011cda1b562716175b882d59cf6561fe6d3e5832df7ee072687d17`). Run `bash tests/check-admission.sh TESTING_RENDER` with kube-apiserver and kubectl v1.35.10, etcd v3.6.5, openssl and Python on PATH. The script starts a temporary loopback API with its own CA and store. It exercises admission and authorization without scheduling Pods. S3 must verify actual sandbox execution, credentials, host networking and resource limits.

The Judge uses the bundled runc implementation with the containerd v3 drop-in from cloud-init. The drop-in disables implicit host device injection. Its OCI base comes from the pinned `k3s ctr oci spec` with a private cgroup namespace added. The Judge Pod also sets `hostUsers: false`. The daemon can delegate CPU, memory and process controllers within its own cgroup. On an authorized test Judge with a current running Pod, run `python3 tests/observe-executor.py astracode-judge "$POD_UID"` on the host to inspect the actual namespaces, device list and cgroup delegation. Verify enforcement for real official and interactive jobs during S3. The platform trusts the host and daemon under Accepted ADR-0012. [Accepted ADR-0012](../../docs/architecture/adr/0012-judge-executor-trust-boundary.md) · [Recorded results](../../docs/evidence/m0-13-phase-a.md#scenario-verification)

## Observability integration (M0-14)

`observability/` adds exactly four digest-pinned App monitoring workloads, private
Services, two namespace-scoped Alloy log-reader Roles, restricted service accounts/
NetworkPolicies, mounted configuration/provisioning and exactly two dashboards.
Metrics remain on fixed private listeners. Monitoring data binds only the four
static Retain PVs under the verified `/srv/astracode/telemetry` filesystem; absent
or mismatched mounts cannot fall back to local-path/parent/OS directories. Core
readiness and launch authority stay independent of monitoring health.

S2 operator HTTPS uses native Grafana login/roles at `/grafana/` through existing
Traefik and TLS, with no client certificate, IP allowlist or session grant. Keep
the eight-request concurrency limit, body bounds and upstream timeouts. The S2
HTTPS entrypoint advertises eight HTTP/2 streams per connection to queue browser
asset bursts; see the [retained-installation instructions](../../docs/architecture/s2-operations.md#state-and-access).
Install application changes through immutable publication and Argo Sync. The [baseline guide](../../docs/architecture/reliability-observability.md)
and [scenario matrix](../../docs/evidence/m0-14-scenario-matrix.md) distinguish
render/API checks, actual disposable runtime and pending canonical S2 evidence.
