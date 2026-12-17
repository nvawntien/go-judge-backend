# Observability baseline operations

> Final-sprint S2 follows [ADR-0017](adr/0017-s2-on-demand-and-application-gitops.md). Native monitoring is operational and Task6.2 passed actual staging acceptance on December12: see [the measured result](../evidence/m0-14-native-gitops-acceptance.md). Historical operator windows, source-IP/client-certificate/session/launch grants and forced shutdown procedures below are superseded for ordinary S2 use. Open **https://staging.astracode.app/grafana/** with an assigned native Grafana account; roles and session revocation remain mandatory. No additional authentication service or public datasource port is used.

This guide covers the M0-14 baseline implemented in this change: safe structured
logs, diagnostic correlation, bounded private metrics, one Alloy/VictoriaLogs/
Prometheus/Grafana instance and exactly two dashboards. It does not claim full
tracing, alerting, high availability, production capacity or a DR platform.

## Implementation and evidence status

| State | Meaning and current evidence |
| --- | --- |
| Implemented | Application instrumentation and protected deployment/storage/operator controls exist in this change. This is not installed S2 evidence. |
| Validated | Tasks 1.1–4.1 have module and selected actual local integration evidence. The accepted five-mode runtime, accepted tag reconciliation and actual passing Auth/Prometheus pair establish focused Phase C behavior. |
| Native baseline validated | Task 5.1 essential revocation, core continuity, retained restart, normal resource observations and independent cleanup passed. The earlier failed resource snapshot remains recorded. |
| Accepted offline evidence | Tasks1.1–6.1 and the43-scenario matrix retain their accepted evidence; no historical campaign was repeated. |
| Actual S2 accepted | Task6.2 passed: four Ready retained monitors, central App/Judge chain, HTTP/RPC/Judge metrics, non-admin native browser/filters/revocation and overlapping15-minute resource/query observations. Production and dedicated S3 remain unaccepted/deferred. |

See the [43-scenario matrix](../evidence/m0-14-scenario-matrix.md),
[Phase C record](../evidence/m0-14-phase-c-pair-attempt.md) and
[Gate 2 handoff](../evidence/m0-14-gate2-handoff.md). Historical failures remain
failed. Missing or deferred observations are not measured zero or PASS.

## Follow an operation

Managed service output is structured stdout JSON through the existing Zap/DI
composition. Process-owned service/environment/build identity cannot be replaced
by request fields. HTTP completion records actual committed status, application
code, duration and bytes; the existing internal-code 50001 to HTTP 400 mapping is
preserved. SSE has connection lifecycle records; successful probes are suppressed
and probe/background failures are bounded. Records are capped at 16 KiB and omit
credentials, raw errors/panics, user source, private testcase data and outputs.

Use one canonical diagnostic `correlation_id` across normalized gateway ingress,
HTTP and gRPC. Create/rejudge serialize it in the legacy job JSON inside the
owning transaction/outbox; relay publishes the original payload bytes, Worker
restores context, and the result/committed verdict keep it. A usable AttemptID is
the deterministic fallback when correlation is missing or unusable. Equality to
canonical AttemptID preserves `legacy_attempt` provenance on reconstruction.
This is diagnostic linkage, not authentication, originating-HTTP proof, event
identity or a replacement for AttemptID result fencing.

In Grafana Explore, query the VictoriaLogs datasource by environment, service,
level, event, correlation, submission and attempt. `message` is the displayed
line and remaining structured fields remain searchable. Only environment/service
partition log streams; operation identifiers are never stream or metric labels.
Use `System Overview` and `Judging Overview` with the intended time/service filters.
Datasource query API success alone is not practical browser acceptance.

## Read metrics truthfully

Each Go process owns a private registry and dedicated metrics listener (default
9400), separate from the public application/router. Metric families and bounded
dimensions are frozen in [the contract](../../tools/observability/contract.json).
Process RSS/CPU/Go collectors describe the process, not Pod or VM consumption.
Scrape health is distinct from application health, readiness and clean drain.

Submission observes only its own outbox. Broker observation reads only the owning
consumer groups and never consumes/commits/resets offsets. The committed adapter's
`astra_outbox_exhausted` counts PENDING rows at the existing retry threshold five;
it remains a subset of pending. Do not infer another owner's proposed terminal
FAILED/order-barrier semantics from it. M1-13 Task 2.6 remains withheld until its
corrected committed handoff and separate dashboard/documentation amendment pass.
Do not prematurely add its new metrics or reinterpret existing dashboards.

Observers refresh every 60 seconds with five-second deadlines. Failure omits
invalid value series, reports source failure and preserves last-success time.
Dashboards mask failed or >180-second-old observations. A missing/stale value is
unknown, not zero. Prometheus scrapes every 60 seconds with a five-second timeout;
the application sample limit is 3000. Monitoring failure cannot authorize or block
core migrations, application readiness, attempt fencing or authoritative drain.

## Operator browser access

The implemented route is an additional authenticated HTTPS surface through the
existing Traefik entrypoint, not a public monitoring port. Grafana and both data
sources remain private ClusterIP services. S2 enablement needs the approved exact
hostname/server certificate, dedicated operator CA and leaf-fingerprint roster,
source restrictions, separate expiring operation/release-bound grant and a
Grafana login. Ordinary tester/smoke certificates and leases do not authorize it.
Grafana's non-admin Editor role is used for both dashboards and Explore; it is not
a read-only role. Anonymous access and signup remain disabled.

Use the installed protected `host_services.py delivery grant-operator` /
`revoke-operator` operations with the existing exact payload contract and current
operation. Never edit the journal or mint a fixture grant for live use. The
accepted pinned-Traefik certificate-forwarding amendment is part of the committed
route; do not replace it with an assumed header-trust setting. Untrusted forwarded
certificate/host/method/URI values, direct workload calls, ordinary tester access,
missing/expired/revoked grants and unverifiable observations must fail closed.
Live/websocket requests are refused; existing bounded requests must close within
the approved cutoff bound. Retained Grafana cookies never reopen a revoked grant.

Revocation evidence must prove authoritative denial through a reachable proxy;
a stopped backend or failed TCP connection alone is not authorization evidence.
Use the protected close/revoke path, verify new browser/dashboard/Explore requests
deny, and retain exact operation, source, expiry and observations without secrets.

## Storage and limits

| Component | CPU request / limit | Memory request / limit |
| --- | --- | --- |
| Alloy | 50m / 200m | 64 / 256 MiB |
| VictoriaLogs | 100m / 300m | 128 / 384 MiB |
| Prometheus | 100m / 500m | 128 / 512 MiB |
| Grafana | 100m / 1000m | 256 / 768 MiB |

The combined retained bound is a fully allocated 4 GiB ext4 image at
`/srv/astracode/data/observability/telemetry.ext4`, identity record
`/etc/astracode/observability-storage.json`, mounted at `/srv/astracode/telemetry`.
Before any telemetry write, verify parent LUN/mount, image allocation, UUID,
loop backing and exact mount identity. Four prebound static Retain PVs use only
the `alloy`, `victorialogs`, `prometheus` and `grafana` subdirectories. No generic
local-path, parent-directory or OS-disk fallback is permitted.

Protected setup uses `telemetry_storage.py initialize --approved-capacity-bytes`
only for an explicitly approved first allocation, then `mount`/`verify` through
the existing host service. Retained setup verifies and reuses the existing image;
never reformat, truncate, resize or overwrite it to fix a mismatch. Preserve
ambiguous/partial state for reconciliation. Require at least 8 GiB parent free
after allocation and account for existing application/log growth separately.

Keep three-day retention, VictoriaLogs size retention and Prometheus's 1 GiB
block target; WAL/head/compaction still consume the combined allocation. Separate
container logs use the reviewed 5 MiB/two-file rotation, with actual overshoot
observed; ephemeral storage and bounded tmp directories are outside retained data
and remain independently limited. Core startup has no dependency on telemetry
mount success. Mount failure/ENOSPC should degrade telemetry, not expose a parent
fallback or prevent core startup/file writes.

For separately approved normal retirement, use the installed
`telemetry_retire.py --operation <current-operation>` root maintenance action.
It durably closes monitoring/operator authority, closes templates/permits, scales
only the four monitoring Deployments down, verifies Pod/CRI quiescence and permit
expiry, then normally unmounts/detaches while retaining image/UUID/data. No forced
or lazy unmount, shared-cache deletion or direct journal rewrite is a recovery
procedure. A failure retains the retirement marker and closes further telemetry
attestations; it must not become a core clean-drain prerequisite.

## Compatibility, validation and live boundary

The [component lock](../../tools/observability/components.lock.json) owns exact
image/platform/plugin versions and checksum. The derived Grafana image includes
the signature-validated datasource plugin; no runtime download/latest tag is used.
V1 and V2 inventories remain independently exact, selected by media type. V2 adds
only the four monitoring workloads/configuration. Compatible readers remain
installed for a strict historical-v1 application rollback; monitoring/operator
access retires and owning schema versions never move backwards.

Follow [release procedures](../../scripts/release/README.md),
[host procedures](../../infra/azure/lifecycle/README.md) and the
[canonical S2 plan](../evidence/m0-14-s2-acceptance-plan.md). Compatible protected-main
publisher/control-plane code precedes V2 publication; compatible App/Judge host
readers and fixed storage prerequisites precede exact V2 activation. Review,
merge, publication, stopped-host maintenance, live access and cloud startup are
separate authorities. No M0-13 owner-only review exception transfers.

The 30-minute offline capacity characterization is DEFERRED / NOT VERIFIED in
`harden-observability-reliability-and-capacity`. Actual S2 observation remains at
least 15 minutes during its separately approved normal session. Record actual
resource and storage observations without a sustained capacity, production
throughput or API overhead claim. Preserve limits and report missing evidence.
