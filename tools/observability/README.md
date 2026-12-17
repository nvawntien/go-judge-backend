# Task 1.1 compatibility fixtures

Latest checkpoint: [failed authorized native attempt](../../docs/evidence/m0-14-final-native-attempt.md). Task 5.1 and resource acceptance remain open. The current `native-continue.py` is diagnostic-only and cannot adopt an orphan or open a gate. Earlier runner descriptions below are historical. No native execution is authorized by this documentation.

`contract.json` freezes the approved diagnostic schema, event boundaries, correlation/fallback convention, metric names/dimensions, provisional resource/storage constraints and release transition order. `components.lock.json` records exact Linux/amd64 images and the signed datasource archive checksum. The legacy Go fixtures preserve the baseline wire definitions with source hashes.

Run from the repository root.

```sh
python3 tools/observability/test-contracts.py
go test -v tools/observability/fixtures/*.go
```

The Python release tests exercise current strict v1 validation and a candidate v2 contract model, including canonical receipt/manifest binding and mutation refusal. The wire tests exercise old structs and candidate metadata interpretation. Production v2 readers belong to Task 5.1 and production correlation belongs to Task 3.1. These fixtures do not establish those later tasks' completion.

Download the plugin archive from the exact URL in the lock and verify its SHA-256. Provide its local path to the integration fixture. Optional browser verification requires an installed Playwright package and its Chromium browser. Keep these tooling dependencies outside the repository.

```sh
python3 tools/observability/check-stack.py \
  --plugin-archive /tmp/m014-task11-plugin/plugin.zip \
  --output /tmp/m014-stack-evidence \
  --browser-module /tmp/m014-browser/node_modules/playwright/index.mjs
```

The fixture builds a local Grafana image from the pinned base and archive, requires valid plugin signature verification, starts four resource-limited containers on an internal Docker network, and queries a synthetic structured record through Alloy, VictoriaLogs and the Grafana backend plugin. It requires an actual log frame/row with the expected displayed message and diagnostic fields, a normalized environment/service stream, anonymous POST query denial and authenticated Explore displaying that message when the browser module is supplied. Local Docker bridge addresses are reachable only from the development host/network. No host ports are published.

The log source is a temporary synthetic file. Kubernetes API discovery/RBAC, operator Traefik mTLS/session access, dashboards, workload instrumentation and retained filesystem setup remain later tasks. The fixture's temporary data directories provide measurements, with production storage containment reserved for the approved static-volume work. A brief local sample establishes candidate compatibility and startup behavior. Task 5.1 has the 30-minute workload/resource acceptance fixture and Task 6.2 has actual S2 evidence.

Output contains synthetic query results, browser screenshot, component logs and resource observations. A random local Grafana password exists only for the fixture. Containers, network and temporary data are cleaned up. Images downloaded into the local Docker cache remain available. The derived local image identity is a configuration digest, with canonical registry manifest identity assigned only by later protected publication.


## Partial Task 5.1 fixtures

The deployment/resource harness is **blocked, not an accepted runner**. Read
[`m0-14-task-5-1-incomplete.md`](../../docs/evidence/m0-14-task-5-1-incomplete.md)
before using it. It refuses execution without `M014_NATIVE_DIAGNOSTIC=1` and
requests private cgroups; that revised isolation has not been validated. The
previous host-cgroup run stalled during Alloy configuration rollout. Do not use
its initial Ready state as native security or 30-minute resource acceptance.

`native-node.Dockerfile` describes the temporary local K3s tooling guest. Supply
an explicitly verified local `TOOL_IMAGE`; the observed prior input was
`sha256:fa2dceb756a96256718666006951505aecde6f05610691619282aa79b9d2efc7`.
The separately preserved executed recipe and node image identity are evidence,
not published platform images. The synthetic load helper calls production
Zap/metrics helpers, but it does not perform real Submission transactions,
Kafka delivery or sandbox execution; owning integration evidence remains
separate. Build it with Go 1.25.8 from `pkg` using the Go source-file path.

The independent `run-native-storage.py` fixture passed real ext4/loop and ENOSPC
checks. It formats only its newly created disposable files inside a local
privileged container; never run its inner fixture on retained/live storage.
The production storage helper's first-time initialization still requires an
explicit capacity argument, exact parent identity and absence of retained
image/identity state. Successful storage tests do not establish Kubernetes or
application readiness.

### Native startup and operator review checkpoint

`native_cluster.py` requires stable read-only outer delegation evidence before
any node exec. Its separate pinned observer uses host PID visibility,
`SYS_PTRACE` and read-only proc/cgroup mounts; it never writes cgroup controls.
The node root must be the exact private Docker systemd scope, evacuated into
`/init`, with available/delegated controllers and an empty root across two
seconds. Missing visibility or delegation fails closed. `test_native_startup.py`
and `test_native_readiness.py` cover the barrier and intended revision checks.
No further diagnostic cluster attempt is implied by these commands.

The completed owner-authorized attempt and same-cluster native results are in
`docs/evidence/m0-14-task-5-1-completion.md`. The diagnostic now supplies 5Mi/2
rotation for a future authorized run; the recorded used attempt had 10Mi/5,
which is explicitly not accepted as the required resource prerequisite.

The accepted operator compatibility amendment is integrated into production files.
The original reviewed patch remains historical evidence; no permanent test applies
it. Run `python3 -B -m unittest discover -s tools/observability -p
 'test_operator_production.py'` for framing and configuration regressions.
`native-operator-setup.py` adds pinned platform Traefik, synthetic certificates
and a private Docker-node HTTPS route; `native-operator-node.py` uses production
journal/RPC/lease code with an explicit synthetic prior core record.
The browser helper checks a non-admin Editor, real dashboard frames, visible log
rows, revocation and expiry. The protocol helper tests actual mTLS, source,
spoof, release, outage, request-bound and closure denials. Private credential
files stay in the owner-only fixture directory and must never be committed.

Keep the original diagnostic owner running while using its private handoff to
reuse the same exact nodes. `native-alloy-update.py` checks immutable replacement;
`native-retirement-policy.py` checks unchanged old ReplicaSet retirement plus
mutation denial; `native-security.py` checks real API and Pod-network enforcement.
Only a future complete same-cluster prerequisite record can open the 1800-second
resource phase in `native-stack.py`. A failed criterion leaves that phase closed.
Use the owner's `continuation.done` marker for final node/network cleanup, then
verify exact cgroup/loop cleanup and remove the owned private working directory.


The accepted integration and stopped fresh acceptance run are recorded in
`docs/evidence/m0-14-operator-integration.md`. No further native attempt is
implied. `native-stack.py` now consumes cached `monitoring.oci.tar` (the three
locked upstream monitoring images) and `traefik.oci.tar` from its tools directory,
in addition to the existing guard/load/Grafana archives. Import aliases must be
prepared before admitting Pods; all selected image digests remain exact.
The new host-firewall helper has an unresolved expectation mismatch for a Judge
network denial; its partial result is not a complete acceptance pass. The
App-epoch assertion also remains unresolved. Do not open resource prerequisites
or rerun native acceptance merely because unit and repository checks are green.

The December 6 corrected checkpoint is `docs/evidence/m0-14-task5-corrections.md`.
The HTTP-403-only firewall expectation is superseded by structured network/HTTP/
execution classification. Production observation-adapter and freshness tests pass.
Native suites remain incomplete after two explicitly authorized fixtures stopped
on corrected runner errors; the owner chose to push 5/8. No additional native
execution is implied. `native-acceptance.py` is the prepared single-cluster
orchestrator; it checks frozen preflight source hashes and all nine real phase
parsers before creating nodes. Parent and child processes share the existing
fixture authorization guard. Run fixture tests using the pinned PyYAML/jsonschema
Python environment, including `test_native_cli.py` and `test_native_runner.py`.
The `native_loop.py` adapter exposes dynamic loop devices only inside verified
private Docker `/dev` tmpfs; it never repairs host module/device configuration.
The new collector/lifecycle/resource/browser helpers are prepared, not accepted
native results. `native_resource.py` rejects short/missing or over-budget samples;
unit tests of its calculations do not constitute measured resource acceptance.

The final-runner continuation and failed single fixture are recorded in
`docs/evidence/m0-14-final-runner.md`. Build synthetic inputs with
`build-load.py --output ABSOLUTE_DISPOSABLE_TOOL_DIRECTORY`; it forces a static
Linux/amd64 Go 1.25.8 executable for the checked-in scratch image and tests the
actual image entrypoint before accepting it. `native_preflight.py` seals every
invoked helper (including native_plan/launcher), real tool/archive identities and
this executable check. Hash/parser success alone is insufficient. Its final
manifest does not authorize another native run. The latest native fixture failed
on the earlier dynamic artifact; Task 5.1 and the resource window remain open.

The corrected-executable continuation is `docs/evidence/m0-14-native-acceptance.md`.
Preflight selects and validates the archive's immutable OCI image and runs all five
actual workload modes, endpoints/logs and clean SIGTERM termination. Initialization
checks the source Pods before installing production admission. Source startup is
mandatory evidence. `native-acceptance.py` permits at most two explicitly recorded
phase repairs globally. `native_fault.py` formats separate temporary guest-netns
fault tables; it does not modify the production host table.

`native-continue.py` records the second same-owner repair from the executed run;
it never creates nodes. It requires the exact live owner/process and cluster
identity and revalidates actual completed results. Historical argv/exit statuses
are not reconstructed as execution evidence. This run stopped because retirement
returned 502/404 rather than the asserted 403. The resource window did not start.
Neither this helper nor a green preflight authorizes another run or a third repair.


### Retirement and supervision preparation

Run offline regressions from the repository root:

```sh
PYTHONDONTWRITEBYTECODE=1 python3 -B -m unittest discover -s tools/observability -p 'test_*.py' -v
GOTOOLCHAIN=go1.25.8 go test tools/observability/load-fixture/main.go tools/observability/load-fixture/main_test.go
```

`native_retirement.py` requires 200 and then correlated 403 through an available
route before physical teardown. Two-second security and three-second observation
bounds remain unchanged. Backend 502 and unverified 404 cannot prove revocation.
The final 100ms of the observation window reserves transport scheduling headroom;
no new request is launched with that vanishing budget and no deadline is extended.
Physical quiescence, endpoint removal and retained filesystem proof follow as
separate observations. Historical 404s are not relabeled verified route removal.

`native_supervisor.py` records original process identities, wait/poll exit codes,
inline-return observations and fsynced execution/phase receipts. The resource gate
checks every original receipt and distinct live owner/observer/authority/edge/
browser identity and a fresh parent heartbeat at every sample. An interrupted
run cannot manufacture missing execution provenance. TERM/INT/HUP trigger
recording/diagnostics/abort/cleanup; uncatchable process/host loss remains an
unaccepted interruption. `native-continue.py` only inspects historical statuses.

Future explicit authorization must include rebuilding the disposable workload
archive with `build-load.py` and actual executable preflight before creating any
nodes: the new localhost management control client is required in all five modes.
The existing App-to-Judge policy is preserved. Continuous resource observations
now include all source health/metrics/identity/restart checks through management
exec, alongside monitoring observations. Owner cleanup records actual command
outcomes and removes its private work only on successful node/network cleanup.
Loop/cgroup absence still needs final read-only verification.


The R01/R02 correction requires source health through management-exec
`workload-probe`; source HTTP supports only PUT `/fixture` control. The actual
collector/transport regression is `test_native_collector.py`, which reproduces
the old unsupported GET and tests both endpoint failures. Source snapshots bind
Pod/image/node/container/restart identity to original `source-startup.json`,
including before the first resource sample. A batched Pod list plus five probes
shares a 10s health budget, bounded by the 20s node capture within the original
30s transport/gap limits. Capture-aware scheduling avoids adding a fixed sleep
to a slow capture. The resource browser stops between views after the end marker;
actual query coverage and the 30s completion deadline remain enforced. Timing
tests use virtual clocks, not an accepted native/resource run. Regenerate clean
source preflight and obtain separate authorization before any new fixture.


The one zero-repair native attempt from `0a3ca4429c68e9a7ca66409125f09b90502879e2`
failed at the collector sample-limit health/metrics probe. No replacement or
repair ran; retirement, retained restart and resource acceptance were not reached.
A post-cleanup local HTTP diagnostic reproduces invalid gzip framing when the
synthetic source appends extra samples after the compressed registry handler.
Its native probe hides the exact endpoint/status/read error, so those native
observations remain unavailable. This checkpoint does not correct executable
source or authorize another run. The resource gate remains closed and progress
stays 5/8; preserve the complete failed record before any separately authorized
source correction or future execution.

### R03/R04 remediation under review

The subsequent Phase A/B correction is recorded in
[the remediation evidence](../../docs/evidence/m0-14-r03-r04-remediation.md).
The fixture now uses one production Prometheus registry/serializer for bounded
synthetic samples. Management probes fully decode/parse exposition and preserve
structured failures before cleanup. Collector acceptance requires the exact
fresh target sample-limit cause and successful recovery. Enhanced archived
preflight requires actual 0 → 3100 → 0 transitions for all five modes. Its
implementation does not authorize running containers. Keep historical failed
observations distinct from regression results and future actual execution.

The subsequent [completed Phase B record](../../docs/evidence/m0-14-phase-b.md)
contains local command outputs and the proposed focused executable/Prometheus
plan. The shared `workload_runtime` supports predetermined owned names and an
optional existing 100m source cap for that reviewed future owner. Cleanup uses
only returned container IDs and preserves create collisions; timeout diagnostics
retain original endpoint observations. Default callers retain their resource
behavior. No Phase C or native runtime follows automatically from this package.

### R05 maintained focused owner

`phase_c.py` replaces the failed temporary Phase C wrapper as the next review
candidate. Importing it or constructing `Owner` executes no command and creates
no directories. `verify-archive` is strictly read-only, including with no Docker
daemon available:

```sh
python3 -B tools/observability/phase_c.py verify-archive \
  --archive /var/tmp/m014-phase-c-947b16a29c84/load-fixture.tar \
  --expected-archive-sha256 65a6e03d311e084aaf1a5a4a6b01a352112120bdc2fcfc485db40947cc4f9054 \
  --expected-binary-sha256 ee60ad10094fe4ffeaab83e52b570d0fca603f31f5b80e0a5c9fb1da3b2e5e2a
```

`native_archive.verify_archive` is the single archive identity implementation;
`native_preflight.archive_image` projects its root descriptor digest. The graph
verifier supports nested OCI indexes and Docker manifest/list equivalents,
verifies descriptor media/digest/size/JSON and attestation subjects, selects one
Linux/amd64 image, checks its config/diff identity and binds its sole executable
scratch layer to `/fixture`. It limits depth to eight, descriptor visits to 128,
members to 512 and archive/expanded-layer bytes to 128 MiB. It never extracts to
disk or follows descriptor URLs. Image index, selected manifest, config, layer,
attestation, binary and archive identities are separate receipt fields. A later
authorized load must independently inspect the actual Docker identity and verify
the observed root-index mapping; offline resolution does not claim a load.

`phase-c-plan.json` and `phase-c-bindings.json` are current fixture-only successor
inputs. Historical Phase B plans/bindings and the failed owner remain unchanged.
The future `execute` subcommand requires `--approved-commit`, `--plan`, `--output`,
`--authorize-execution-for` matching that exact commit and `--driver-sha256`
matching the reviewed committed driver. These flags are safeguards, not owner
authorization. **No new execution is currently authorized.** The tool checks
clean HEAD, bindings, current host conflicts/reservations, cached pins and name
collisions under the original exclusive measurement lock before any build.

The 600-second window and 30-second cleanup reserve are unchanged. Work is bounded
at 560 seconds, leaving ten seconds of orchestration headroom in addition to the
cleanup reserve. Individual phase ceilings remain unchanged, including 70-second
baseline/rejection/recovery limits. Their nominal sum is 570 seconds; all maxima
cannot be spent in one successful run. Each full next phase must fit the actual
remaining work budget. Failure to fit stops acceptance; unused earlier budget
can be reclaimed without extending a ceiling. Commands/HTTP are bounded by
their individual and enclosing deadlines, and late success is rejected. A real
owner uses signal alarms as well as monotonic checks. Tests use injected clocks.

Cleanup uses `native_inspection` PRESENT/ABSENT/UNKNOWN states. Only definitive
not-found results establish absence; timeouts, daemon/permission errors, malformed
JSON and unexpected exits remain UNKNOWN and fail acceptance. Container deletion
requires matching owner/scope labels, immutable image/ID, creation time and any
returned ID; network deletion also requires its returned immutable ID. Generic
tag inspection failures cannot masquerade as a missing/restored tag. The original
primary failure is retained before cleanup; missing diagnostics stay missing.
Build entry, attempted starts, confirmed execution and uncertain starts are
recorded separately. Defaults in the shared workload helper are preserved; its
new optional process/clock/sleep boundaries avoid global subprocess mutation.

Run the offline tests with `python3 -B -m unittest discover -s tools/observability
-p 'test_*.py' -v`. Owner composition tests run the actual owner and shared
`workload_runtime` / `native_samples` functions against deterministic process and
HTTP doubles. They are not container, Prometheus or accepted resource evidence.
See [R05 evidence](../../docs/evidence/m0-14-r05.md). Progress remains 5/8; the
single historical Phase C allowance remains consumed and a new exact-source and
committed-driver review/authorization is required before another runtime attempt.

### R06/R07 combined review checkpoint

The maintained retry's five actual archived modes passed; its first target query
returned an empty list and its previous shared image tag was not restored.
Those historical results remain unchanged. R06/R07 is an offline correction and
preparation checkpoint, **not another runtime authorization**.

`native_samples.baseline_observation` is the explicit startup-only state machine:
WAITING_FOR_TARGET, WAITING_FOR_FIRST_SCRAPE, WAITING_FOR_QUERY_VISIBILITY and
ACCEPTED. Strict target selection remains the default. The isolated startup path
permits a valid empty inventory; malformed, duplicate or wrong targets fail.
The pinned Prometheus implementation initializes unknown health and Go zero time
until the first scrape. Actual failed scrapes are not pending. Initial queries
share an explicit evaluation time; exact labels, binary up value, corresponding
fresh sample timestamp and absent synthetic samples are required. Source zero
exposition and original source/Prometheus identities are checked before ACCEPTED.
No Samples=3100 control runs earlier. Strict post-baseline rejection/recovery
and the original 70-second/overall/cleanup bounds are preserved.

Full Phase C now builds a unique `m014-phase-c-<owner>` image reference. The OCI
verifier checks every supported loadable alias, including Docker RepoTags and
OCI annotations. Full-owner cleanup removes only its proven new reference and
checks that the shared reference did not change. It does not attempt to restore
shared state from a possibly unavailable untagged digest. Legacy archive callers
keep their default tag contract. `build-load.py` refuses any PRESENT/UNKNOWN
output reference before building; its optional `--image-reference` accepts a
unique `m014-native-<owner>` reference. Native preflight refuses a load that would
overwrite a different existing reference. Existing native entrypoints still
expect the legacy tag; propagation of unique-reference arguments through those
entrypoints needs review before Phase D. Their default path now fails closed
instead of overwriting a pre-existing reference. No Phase D is cleared here.

The proposed `execute-pair` operation is separate from the original full
`execute` path. It binds `phase-c-pair-plan.json` and
`phase-c-retained-evidence.json`, verifies the retained archive/binary and
historical mode receipts read-only, compares conservative source/dependency and
unchanged mode-verifier inputs, and requires the exact cached immutable image.
It invokes the existing pair creation and real scrape orchestration with exactly
two containers. Its process guard forbids build/save/load/tag/remove image
operations and five-mode execution. Missing inputs fail; it never rebuilds or
reloads. A reuse receipt explicitly says the five modes were not rerun.

Pair-only additionally requires `--reconciliation-receipt` and its separately
approved `--reconciliation-receipt-sha256`. The actual shared reference must be
restored to the old 8676a2b6 root, while the current 8d2f3a29 image remains under
the scoped preservation reference in that receipt. Pair cleanup checks both
references without changing them. The receipt template is deliberately invalid
for execution. CLI flags alone do not grant authority.

See the [combined R06/R07 record](../../docs/evidence/m0-14-r06-r07.md) for exact
archive identities, read-only reconciliation results, bounded mutation plan,
formal equivalence receipt, proposed pair command and pending combined review.
No image build/load/tag, restoration, container/native execution or resource
acceptance was performed while preparing this checkpoint. Progress stays 5/8,
accepted native duration/samples 0/0; historical cleanup remains incomplete.

Independent post-pair cleanup uses a separate read-only process of the maintained
tool: `python3 -B tools/observability/phase_c.py inspect-cleanup --attempt
APPROVED_ATTEMPT_DIRECTORY --output NEW_INDEPENDENT_RECEIPT.json`. It verifies
owner exit, names/returned IDs/labels/network/volumes/ports, shared and protected
image references, and independent measurement-lock reacquisition. UNKNOWN,
missing initial reference state, tag drift or busy lock cannot return VERIFIED.
It never changes a Docker resource or overwrites a historical receipt. This
receipt verifies cleanup only, not sample-limit acceptance. Legacy standalone
build/preflight helpers still require the approved exclusive measurement owner;
their collision checks are not a general host-concurrency lock.

### Native workload reuse and retained-store verification

The native preflight and acceptance commands accept `--workload-reference` and
`--reuse-accepted-workload`. The reference is propagated to both node imports;
fresh scoped archives no longer depend on a hardcoded shared tag. Defaults stay
compatible with legacy callers. For the unchanged accepted archive, use the
reuse flag with its existing embedded reference. This path verifies exact
accepted executable/archive/source/mode evidence and the committed reconciliation
receipt, then inspects the immutable image and both protected host references.
It never loads the archive on the host or reruns the five standalone modes.
The legacy embedded alias is imported only into the disposable node runtimes;
the host's restored shared tag and preservation reference remain untouched.

If executable inputs change, reuse fails closed. A separately bounded fresh
build can use `build-load.py --image-reference
offline.invalid/astracode/observability-load:m014-native-<12-hex-owner>` and pass
that same `--workload-reference` to preflight/acceptance. This is not automatic
fallback from missing or changed accepted artifacts.

The existing lifecycle receipt now also contains `retained-before.json` and
`retained-after.json`: the same actual centralized log record and historical
Prometheus sample must be returned after retained restart. A filesystem sentinel,
fresh logs or fresh health alone cannot satisfy this criterion. The existing
authoritative access-revocation sequence and all resource thresholds are retained.
Full native execution still requires the original measurement lock, current
host checks, owner-confirmed exclusive coordination and existing loop-module
prerequisites; preparation does not load host kernel modules automatically.
