# Proposed Phase C — focused executable and real scrape-limit proof

**Review package only. No runtime authorization.** Bind any later approval to the
final reviewed PR #84 head, this plan/config and source hashes. Request one
exclusive **600-second** local window, including 30 seconds reserved for cleanup;
zero replacement fixtures and zero runtime repairs. Failure stops the attempt.
This is not full native acceptance, a resource acceptance window or S2 evidence.

## Inputs and offline review

`phase-c-plan.json` is the machine-readable inventory. Build the workload from
`tools/observability/load-fixture/main.go`, the existing workspace/pkg modules,
Go 1.25.8, CGO_ENABLED=0, GOOS=linux, GOARCH=amd64 and the existing scratch
Dockerfile. `source-bindings.json` records actual input hashes. Phase B compiled
and inspected a static ELF without running it. Phase C rebuilds from its exact
clean approved checkout; it does not reuse the old native archive/preflight.

Use exactly Prometheus v3.16.0:
`prom/prometheus@sha256:e04987641b57704f408e31f6373ba4138ecf27cb4a165d24aabb6c38fddd0f06`.
The image is cached and read-only inspection confirmed that immutable ID,
`/bin/prometheus` entrypoint and nobody user. No pull is proposed. The focused
config preserves production global settings and the applications job, including
honor_labels, 3000 sample_limit and metric allowlist, selecting only its original
Auth static target. It removes other targets/jobs; it does not increase limits
or alter interval/timeout. Offline structural comparison must pass.

## Owner, resources and deadlines

Before any build/runtime: recheck actual processes, containers and current
reservations, nonblockingly acquire the existing measurement lock, verify exact
HEAD/clean tree and reject resource-name collisions. Retain the lock through
cleanup. Generate one fresh 12-hex owner ID. Predeclare these names in a durable
owner receipt before creation:

- `m014-executable-<id>-<mode>` for all five sequential modes;
- `m014-focus-<id>-source`, `m014-focus-<id>-prometheus`;
- internal bridge `m014-focus-<id>`.

Only those names and their verified returned IDs may be cleaned up. No named or
anonymous volumes, mounts of application data, loop devices, privileged mode,
host network, Kubernetes or published ports are needed. No unrelated cleanup or
cache pruning. Preserve any previous fixed local workload tag and restore it
after the attempt; do not remove a previously cached image by digest.

Preflight containers: existing read-only scratch image, user 65532:65532,
cap-drop ALL, network none, memory 128 MiB; the explicit focused call adds the
existing native source **100m CPU cap**. Native/default callers keep their
existing behavior. Only one mode runs at a time. The private pair uses source
100m/128 MiB and Prometheus 500m/512 MiB, read-only roots, cap-drop ALL,
no-new-privileges and bounded PIDs/logs. At most two workload containers run
concurrently. Prometheus temporary data uses a **1 GiB tmpfs** owned by 65534,
with the existing 3d and 1073741824B retention flags. Tmpfs use is also charged to
the unchanged 512 MiB container memory cap. A 32 MiB tmpfs supplies /tmp. This
short disposable store proves protocol behavior, not retained-filesystem/WAL
capacity or three-day retention. No host-data fallback exists.

Owner catches TERM/INT/HUP as interruption exceptions before creation and uses
a monotonic alarm to enter diagnostics/cleanup by second 570. Each Docker
command is capped at 15 seconds (build at 120), HTTP at 5 seconds; initial pair
readiness at 30 seconds; rejection and recovery keep their **70-second** waits.
Existing workload preflight startup/control/stop bounds remain 10/10/5 seconds.
Reject a phase if its complete remaining budget does not fit before cleanup.
No blind timeout extension or restart. Uncatchable host/process loss is an
unaccepted interruption, requiring independent owned-resource inspection.

## Exact build/archive and five-mode sequence

After separate approval, use the existing static build inputs, then these Docker
command shapes, with the fresh owned directory substituted:

```sh
docker --context default build --network none --pull=false \
  --tag offline.invalid/astracode/observability-load:fixture OWNED_BUILD_DIR
docker --context default image save --output OWNED_DIR/load-fixture.tar \
  offline.invalid/astracode/observability-load:fixture
```

Do not call `build-load.py` here: it automatically runs preflight with random
names. The focused owner instead seals the same static binary/image/archive and
calls the reviewed shared runtime function with predeclared names. Verify
`native_preflight.archive_image(archive)` and actual Docker image identity, all
archive blob hashes, binary SHA, Go build settings, clean source and Dockerfile
hash before starting. The archive's fixed annotation must match the existing
archive verifier. An identity mismatch aborts.

For each mode in `native_sources.MODES` (Auth, Problem, Submission, Worker,
Envoy), exactly once, execute:

```python
workload_runtime(image, mode,
    name=f"m014-executable-{owner_id}-{mode}", cpu_limit=".1")
```

This is the actual shared function, not a child reporting a canned PASS. It
starts the exact archived executable, invokes the actual fixed localhost
`workload-probe`, validates decoded/parsed exposition and service identity,
checks a safe structured log and actual control readback, then executes real
Samples=3100/Burst=1/FailObservations=false and Samples=0 reset. Require exact
unique 0→3100→0 series, production families, all endpoint statuses 200, unchanged
container/image identity, zero restart/OOM, clean SIGTERM exit 0 and verified
container absence. Keep partial transitions and primary probe diagnostics on
failure. Envoy remains an explicitly synthetic source with metrics service
`unknown`; it is not an actual Envoy exporter. Preserve returned receipts before
moving to the next mode. Function keywords and cleanup behavior are covered by
Phase B's actual driver regression with process doubles.

## Minimal isolated real Prometheus pair

Create one internal bridge, then create (record ID before start) the source and
Prometheus. All `docker create` invocations carry a unique owner label. Source
has network alias `auth-service.astracode-app.svc`; start `/fixture auth-service`
from the verified workload digest. Prometheus uses `/bin/prometheus`, the exact
locked image, focused config mounted read-only at
`/etc/prometheus/prometheus.yml`, and these unchanged flags:

```text
--config.file=/etc/prometheus/prometheus.yml
--storage.tsdb.path=/prometheus
--storage.tsdb.retention.time=3d
--storage.tsdb.retention.size=1073741824B
--web.listen-address=0.0.0.0:9090
```

Use `--tmpfs` for /prometheus and /tmp, overriding the image's declared
/prometheus VOLUME so Docker creates no anonymous volume. No launch guard or
host permit is claimed: this is an isolated image/protocol test; native
admission/lifecycle proof remains separately required.

Record the exact owned bridge IP from Docker inspection. The trusted local
management client reads that private Prometheus IP with stdlib HTTP; no host
port is published. Verify access within the readiness bound. If private bridge
management is unavailable, fail and clean up; do not change host firewall rules,
publish a port or add another client container. Datasource, browser, Alloy and
VictoriaLogs execution is outside this focused pair.

1. Inspect original source ID/image/start time, restart count, OOM and network
   membership. Run its real localhost probe at expected count 0. Poll an actual
   successful initial scrape within the existing 70-second baseline budget.
   Save `/api/v1/targets?state=active`, exact labels/scrape URL/lastScrape,
   health=up/lastError empty and exact target up=1 plus its sample timestamp.
2. Use `docker exec -i SOURCE /fixture workload-control auth-service` with actual
   JSON Samples=3100, Burst=1, FailObservations=false. Require matching readback
   and record original wall/monotonic completion timestamps. Run
   `/fixture workload-probe auth-service 3100`; require both endpoints 200,
   complete decoding/parsing, required families/identity and exactly 3100 unique
   slots. Persist that primary command output, not a post-cleanup retry.
3. Resolve only target labels job=applications, service=auth-service,
   instance=auth-service.astracode-app.svc:9400, scrapePool=applications and URL
   `http://auth-service.astracode-app.svc:9400/metrics`. Reuse actual
   `native_samples.target` and `native_samples.scrape` with a real private HTTP
   adapter, not mocked responses. Require lastScrape newer than baseline and
   control completion, health=down, **lastError exactly `sample limit exceeded`**,
   fresh exact up=0 and no accepted `astra_fixture_sample` series. Parsing,
   gzip, transport, size, timeout, generic, wrong-target or stale errors fail.
4. Reset with the real control client to Samples=0/Burst=1/FailObservations=false;
   confirm readback, valid zero-sample probe and preserved source identity.
   Within 70 seconds require a newer successful scrape, cleared lastError,
   fresh up=1 and no synthetic samples. No source/Prometheus restart.
5. Preserve complete targets/query/probe/control JSON, original timestamps,
   command exit statuses, image/config/source identities and resource inspection.
   Report actual configured caps and observed restarts/OOM, not resource-window
   acceptance or synthetic submission throughput.

The private HTTP adapter only implements monitoring GET/query paths against the
recorded owned IP. It uses the exact same API paths and query/target verifiers as
native collector checks. Docker source identity replaces Kubernetes identity
only for this isolated proof; it cannot satisfy native Pod/CRI continuity.

## Diagnostics and cleanup

On first failure: preserve the original command/status/error before any cleanup,
source/probe observations already obtained, owned container state/logs, target
state and available query results, bounded to the remaining diagnostic budget.
Never retry a failed management probe after removing its source. Never classify
an execution failure as sample-limit rejection or substitute `up=0` alone.

Then stop/remove only predeclared containers whose actual ID, image and unique
owner match this attempt; remove its sole internal network; restore a previous
local tag if applicable. Verify all planned names/IDs and network are absent,
no anonymous/named volume or public port was created, and no owned process
remains. Record every cleanup exit code. Release (never delete/recreate) the lock
and independently reacquire/release to confirm availability. Cleanup failure
keeps the attempt failed and identifies exact remaining resources; no broad
prune, replacement or runtime repair. Preserve a signal/interruption separately.

Success permits an independent focused-readiness review only. It does not
complete Task 5.1, authorize a full native fixture or change **5/8, 0/0**.
