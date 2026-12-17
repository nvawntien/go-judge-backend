# M0-14 Task 5.1 — incomplete implementation checkpoint

**Status: BLOCKED; Task 5.1 remains unchecked. Overall progress is 5/8.**
This is preserved work in draft PR #84, not Gate 2 readiness or deployment acceptance. The consolidated owner instruction authorizes offline implementation only. All previous reviews and M0-13 failed/deferred obligations remain intact.

## Completed checkpoints in this session

| Checkpoint | Exact revision | Result |
|---|---|---|
| T2-02 | `db6dce9c3045bafec543d5cbf44426384dde3068` | Authoritative RPC status survives cancellation races; Task 2.2 retained. |
| Task 3.1 | `96b979cc0ece68769ef349922638fedead047a1d` | Durable correlation and truthful events; actual owning PostgreSQL/Kafka integration. |
| Task 3.1 evidence | `e8807f690d92c4c218699f028125b9e7a1e68a25` | Evidence retained; hosted 19 success/3 intentional skips. |
| Task 4.1 | `76d83322aebe6cb6312653f9e96ccfcba6cc95a8` | Private metrics/read-only observers; hosted 19 success/3 intentional skips confirmed. |

Task 3.1 uses actual durable adapters and dependencies with synthetic Problem/executor RPC peers. Task 4.1's 84-series test-process scrape, 82.8 MiB process RSS and 0.41 cumulative CPU seconds are not component/Pod/VM capacity measurements. The initial calculated metric budget is 5860 within the unchanged 6000 ceiling. See the separate [Task 3.1](m0-14-task-3-1.md) and [Task 4.1](m0-14-task-4-1.md) evidence.

## Partial Task 5.1 implementation

- Four App-only, single-instance workloads, private Services, static Retain PVs, dedicated service accounts, exactly two Alloy namespace Roles, restrictive NetworkPolicies, closed approved templates and exactly two provisioned dashboards. The committed defaults retain zero replicas, a documentation-only operator source address and empty credential placeholders.
- Locked baked Grafana image preparation and local OCI export; explicit v1/v2 publisher/envelope/reader dispatch and exact inventories; v2 host capability refusal. Strict v1 receipt bytes and inventories remain unchanged. The hash-bound host installer and protected-main maintenance package are **not implemented/prepared**.
- Dedicated operator certificate/session checks, separate grant, boot/release/window binding, verified Traefik peer observation, Grafana authentication configuration and full-resource route. Unit checks are not native Traefik or browser acceptance.
- Independent telemetry activation/permit handling, root-owned retained filesystem setup, short-lived mount attestations, fixed volume paths and no parent/local-path fallback. Safe coordinated telemetry shutdown/unmount still needs implementation and verification; telemetry flush must never gate core clean drain.

The unchanged aggregate requests are 350m CPU/576 MiB RAM; limits are 2 CPU/1920 MiB. The shared hard filesystem capacity remains 4 GiB, with at least 8 GiB parent reserve. Individual PVC capacities are nominal allocations, not filesystem quotas. The complete signed plugin occupies 237,485,520 bytes (226.5 MiB); its retained copy consumes the shared overhead reserve in addition to the nominal 128 MiB Grafana/SQLite allowance. This footprint still requires the full resource/storage acceptance fixture. No plugin files were pruned and no component/plugin lock or resource budget changed.

## Concrete verification

The [verification record](m0-14-task-5-1-incomplete/verification.json) and retained command outputs distinguish test classes and limitations.

| Check | Observed result |
|---|---|
| `GOTOOLCHAIN=go1.25.8 make test` | PASS, including module tests/vet/race, website and configuration checks. |
| Lifecycle discovery, `test_*.py` | 74 PASS, including nine new contract regressions; actual Ed25519 signing, synthetic journal/clock/CRI peers where stated. |
| Release discovery, `test_*.py` | 40 PASS, including seven new production reader/envelope compatibility tests against frozen actual historical policy/host-reader source. |
| Native ext4/loop storage | 21 PASS: actual missing/wrong mounts, identity/loop/symlink rejection, interrupted setup, retained bytes, expiry, ENOSPC and continued parent writes. Not application/Kubernetes readiness proof. |
| Locked local Grafana build | Exact base/archive/recipe verification and local OCI export; [manifest/config identities](m0-14-task-5-1-incomplete/grafana-identity.json). No publication. |
| Strict Kustomize/schema checks | S3 and S2: 175 resources, 17 pinned container identities each. Schema/render evidence does not prove native enforcement. |
| Locked Alloy configuration parser | PASS for the final label mapping. Final centralized mapping rerun remains blocked. |
| Mocked Terraform | 11 PASS; no Azure provider operation. App/Judge cloud-init schema and existing native host checks PASS; 11 host unit checks PASS. |
| Frozen contracts/wire fixtures | Nine model tests and actual legacy wire fixtures PASS; models do not replace production compatibility tests. |
| OpenSpec / diff | Change strict validation PASS; all-spec strict validation 12/12; artifact state ready, tasks 5/8; diff PASS. Existing advisory warnings preserved. |

The native storage fixture verified a fully allocated 4,294,967,296-byte child filesystem. It hit real ENOSPC after 4,126,146,560 pressure bytes; a separate 1 MiB parent write succeeded, leaving 12,417,064,960 parent bytes free. Its duration was 16.588 seconds; this is a storage failure fixture, not the required 30-minute resource fixture. The initial implementation exposed `mkfs.ext4` discarding preallocated blocks; formatting only newly created images with `nodiscard` corrected that failure. Retained setup did not reformat or alter existing image bytes.

## Native failure and transparent corrections

The diagnostic guest used K3s v1.35.10+k3s1, kernel 7.2.3-arch1-3 and a temporary Ubuntu/Python/util-linux tool image. Its local image was `sha256:176cdd7b0d7ca08f1787d75853b32540e3650802a0336e7c1274d5490962955c`. Nodes ran only on the local default Docker engine; no ports were published. Synthetic source Pods were created before production namespace admission and are explicitly not approved application templates or proof of the real durable business chain.

Bounded startup diagnosis corrected missing test-image applets/paths and used the Rancher image's direct CRI applet as the real transport into the production permit installer. Initial calibration/startup restarts occurred. Native admission also exposed missing explicit App tolerations; all four corrected, closed monitoring Deployment templates subsequently passed native server-side dry run. A fractional timestamp conversion could round a telemetry permit beyond its mount attestation: a conservative 1 ms shortening and an actual signed-envelope regression cover that correction.

The four monitoring Deployments became Ready. However, this was **not acceptance**:

1. The Service-IP-only Alloy API egress rule was insufficient after kube-router DNAT. A temporary, local-only exact App endpoint rule changed an actual Alloy-network/Alloy-token API request from connection refusal to HTTP 200. The offline bootstrap draft now derives the exact post-DNAT App:6443 destination from existing protected network inputs. The existing host firewall still requires the original API Service:443 tuple and denies direct host management. This combined enforcement has **not** passed the required native firewall/network negative fixture.
2. The actual centralized [before-correction row](m0-14-task-5-1-incomplete/query-before-label-correction.jsonl) displays the correct application message but contains duplicate `service` stream entries. The final Alloy draft drops duplicate environment/service transport labels and keeps one fixed `collector=alloy` transport label; VictoriaLogs still selects only environment/service as stream dimensions. Parsing passes, but the final end-to-end frame/row assertion has **not passed**. The earlier T1-01 finding and evidence remain preserved.
3. An immutable Alloy ConfigMap and matching approved template/Deployment update were accepted by the API, but the Deployment stayed at generation 2 / observedGeneration 1 with its old Pod. Meanwhile, the disposable nodes reported orphaned-cgroup cleanup failures. [Observed state](m0-14-task-5-1-incomplete/native-blocker.json) and [bounded diagnostic](m0-14-task-5-1-incomplete/native-cgroup-diagnostic.txt) are retained. Shared host cgroups are a fixture-isolation concern; the causal explanation for the stalled reconciliation is **unresolved**.

The resource attempt was interrupted and both disposable nodes/network were removed. No accepted 30-minute resource result, peak-memory acceptance, query p95 or capacity claim is recorded. Local owned loop devices were absent after cleanup; owned unmounted temporary image/archive files were removed. The diagnostic harness now requires explicit `M014_NATIVE_DIAGNOSTIC=1` and requests private cgroups; that changed harness has **not been rerun or accepted**. Repair/validate fixture isolation and reconciliation before resuming acceptance; do not bypass the launch guard, admission, fixed versions or resource thresholds to get a pass.

The pinned default local kubelet exposed 10 MiB/five retained log files, a 10-second monitor interval and one rotation worker. The diagnostic run explicitly requested 5 MiB/two files; rotation overshoot and effective native enforcement were not measured. These are local observations, not observations of Azure guests. Actual host settings must be inspected under separate operational authority before any protected host setting change. No live configuration or enable flag changed.

## Outstanding work and protected gates

Task 5.1 still requires the complete native RBAC/admission/network negative suite, final mapping/timestamp/field assertions, collector reconnect/rotation/backpressure, sample-limit/staleness checks, operator mTLS/session denial matrix, minimum-role authenticated browser Dashboard/Explore checks, v1 rollback lifecycle evidence, hash-bound installer/interruption/capability tests, the exact separately reviewed protected-main maintenance package and the accepted 30-minute resource/query run. No CPU/RAM increase or relaxed acceptance threshold is proposed.

Protected `main` was read at `b58ebf414dcf399957d6abd69062488ea418393b`; no maintenance PR was created or merged. Offline completion must precede its independent maintenance review/approval, protected-main compatibility merge, independent Gate 2 approval, implementation merge, canonical v2 publication, separately authorized host installation/window, exact deployment and live operator access. Task 6.1 and its 43-scenario matrix/Gate 2 handoff have not started. Task 6.2 and its exact operational runbook are still pending; no Azure action is authorized. Ordinary independent review remains mandatory; no M0-13 owner-only exception transfers.

The Apply skill requires pausing on an unresolved error/blocker. This checkpoint stops at the native failure instead of expanding into an open-ended infrastructure retry loop. Tasks 5.1, 6.1 and 6.2 remain unchecked.
