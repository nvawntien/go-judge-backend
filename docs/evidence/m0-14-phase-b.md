# M0-14 Phase B — complete local verification and focused execution handoff

Phase B is complete. Progress remains **5/8**: Task 5.1 OPEN, Task 6.1 PENDING,
Task 6.2 separately gated. Accepted resource duration/samples remain **0/0**.
This checkpoint requests independent source review before any Phase C approval.
No standalone workload container, isolated Prometheus runtime or native fixture
was executed during Phase B.

## Authorization and host coordination

The Orchestrator explicitly confirmed M1-13 release using evidence head
`f0d191aeb74f118ba9f61dafdff358164c10d306` on PR #89. Its eleven actual owning
PostgreSQL tests and independent cleanup were reviewed separately; their
11:11:00.389343 UTC cleanup does not become M0-14 runtime acceptance. The
[verification](https://github.com/nvawntien/astracode/blob/f0d191aeb74f118ba9f61dafdff358164c10d306/openspec/changes/fix-outbox-relay-delivery/postgres-verification.md)
and [cleanup](https://github.com/nvawntien/astracode/blob/f0d191aeb74f118ba9f61dafdff358164c10d306/openspec/changes/fix-outbox-relay-delivery/evidence/postgres-20261206T111012Z/post-cleanup.json)
were read at their exact committed identity.

Current host inspection found no competing resource-sensitive execution. The
existing lock was held by the Phase B owner from **12:12:13.080891 through
12:30:44.022848 UTC on 2026-12-06**. Full command receipts carry owner PID and
original times. The owner released it; an independent nonblocking acquisition
and release succeeded at 12:30:44.427876 UTC. No lock file was removed/recreated,
no other workload stopped and no global Docker pruning occurred. Phase B created
zero containers, networks, volumes, loop devices or synthetic runtime credentials.
`host-release.json` records scope and absence of owned fixture containers.

## Source, integration and corrections

Start: reviewed `b9b3ff3ce64f39fbe5f61feee46436ad92b80eed`.
Timeout fix: `a1f9ce4de3fc2eaf6c14fe4be1a3dc7656dcc636`.
Owned preflight/cleanup correction: `4e9f731a8134bb2bed8d8bd50c14adfd6c593705`.
Integrated code checkpoint: `7b2cd5b0eedaa9201e11e3a8b54b62ce1d35e785`.
Latest integrated develop: `c7a56ee341887652702c9eeed287a7920b60ad08`.
The final evidence commit and its exact hosted tested merge are recorded in PR
#84 and the checkpoint report; no self-referential hash is fabricated here.

Develop advanced once during validation from `eff1bd4…` to `c7a56ee…`. The
48-path incoming delta adds accepted notification contracts and email/reminder
ADRs. It changes no application, schema, proto, logging, metrics, Kubernetes,
host-reader or release implementation bytes. A normal merge preserves both
histories. The added contract checks pass **206 tests, zero skips**; strict
OpenSpec now checks **14 current items**. This is documentation/contract baseline
integration, not adoption of new event producers or M1-13 relay behavior.
`integration-provenance.json` classifies that exact incoming delta. No continuous
merge/retest loop or other member branch modification occurred.

R03's corrected production-registry fixture serialization, structured probe,
exact fresh target rejection/recovery and frozen inputs remain intact. Offline
review found two additional preflight defects and retained their actual failures:

- A nested import made the timeout path reference an uninitialized local
  WorkloadProbeError. The targeted old regression failed with UnboundLocalError;
  the shared import fix preserves partial endpoint observations, original
  timestamps and unknown exit status before scoped cleanup.
- Cleanup by a requested container name could delete an existing container on a
  create/name collision. A negative regression reproduced that removal. Cleanup
  now requires the returned owned container ID, verifies original ID/image before
  probing and verifies that ID absent afterward. Missing owned ID leaves cleanup
  explicitly unverified and preserves the original failure; it never deletes a
  colliding container. A temporary restoration of name-based cleanup fails the
  same regression, with exact mutation/test hashes retained.

The shared preflight accepts an optional predetermined `m014-executable-*` name
and optional `.1` CPU cap for the proposed focused owner. These let the owner
journal all names before creation and use the native source's existing 100m cap.
Default native/build callers retain their prior behavior. Driver tests verify
real command construction, 0→3100→0 controls/probes, immutable identity, timeout
propagation and ID-scoped cleanup using process doubles. They do not execute Docker.

R04's logger caller fixes and explicit DSA fixtures are preserved. Premium-track
rejection, transaction/no-secondary-data checks and production 503 semantics are
unchanged. All production implementation paths are byte-identical to the prior
reviewed b9b3ff3 source; Phase B changes fixture/preflight verification only.

## Local verification actually executed

All receipts retain complete UTF-8 stdout/stderr, actual exit status, command,
source at command start, original timestamps and output SHA256 in `checks/`.
JSON encodes outputs losslessly so terminal whitespace is not normalized away.
Raw logs remain in `/var/tmp/m014-phase-b-20261206T121213Z`. Runner sources are
retained as inert `.py.txt` files. No previous hosted success substitutes for
these local commands.

| Criterion | Actual command/evidence | Result |
| --- | --- | --- |
| Quick baseline before edits | `make test-quick`; quick-baseline receipt | PASS |
| Complete observability fixture suite | unittest discover tools/observability | 73 PASS |
| Go metrics/probe/control composition | go test -race -count=1 -v explicit main.go/main_test.go; go vet | PASS |
| Actual collector/transport and preflight composition | unittest test_native_collector/test_native_preflight | 15 PASS, endpoint/process/clock doubles explicit |
| Frozen contracts | tools/observability/test-contracts.py -v | 9 PASS |
| Historical wire | go test -count=1 -v job_message.go/result_message.go/wire_contract_test.go | PASS |
| Old-fail/new-pass serializer | check-wire-mutation.py | Restored append-after-handler fails compression/exit 1; corrected suite passes |
| Old-fail/new-pass preflight | targeted timeout/collision tests and cleanup mutation | Original defects fail; corrected tests pass |
| Focused Submission | fresh go test user usecase/container/Postgres packages | PASS; owning database guards remain gated |
| All owning modules, race/vet, benchmark module, website unit/build, Compose | full `make test`, including final integrated source 7b2cd5b | PASS |
| Lifecycle | complete unittest discover infra/azure/lifecycle | 88 run: 82 PASS, six protected-root skips |
| Release | complete unittest discover scripts/release | 40 PASS |
| Incoming notification/reminder contracts | locked npm ci --ignore-scripts and npm test | 206 PASS, zero skips |
| Strict S3/S2 rendering/schema | pinned Kustomize and upstream Kubernetes/Traefik schemas | 175 resources / 17 pinned containers per overlay |
| Strict OpenSpec | openspec validate --all --strict | 14/14 PASS |
| Static binary preparation | actual Go1.25.8/CGO=0/Linux-amd64 build; Go metadata/readelf | Static ELF, no INTERP; binary never executed |
| Focused plan compatibility | structural production-config comparison, real parser contracts and installed Docker help | Nine parser/four Docker command contracts PASS; no runtime |
| Reader/protected-main artifacts | reproduction from original sealed Git objects and separate temporary index | Exact archive/hash and 50 input files unchanged; patch applies |
| Syntax/artifact/source/diff | AST/JSON parsing, Go formatting, exact source hashes, git diff --check | PASS |

Go test results include cache reuse where reported; the focused Submission,
wire and mutation commands explicitly exercise fresh tests. The guarded local
owning-PostgreSQL/PostgreSQL+Kafka and peer helper fixtures are not claimed as
new runtime evidence. No local database/container fixture was authorized or
started. Normal exact-head hosted PostgreSQL suites supply their own evidence.
The six protected-root reader-installation tests are named with their exact skip
reasons in the lifecycle receipt; historical accepted byte-identical package
fixtures retain historical scope, not a new runtime PASS.

Two targeted regressions intentionally returned exit 1 before correction. A
legacy-wire invocation also initially named a nonexistent fixture source file;
its actual failure is preserved as an operator invocation error, then the exact
three existing Go sources passed. All final required checks pass. Early targeted
regression receipts identify the committed source at start plus the newly
added uncommitted test. The timeout pair is bound to the a1f9ce4 code/test change;
the later cleanup mutation records exact current source/test/mutated hashes.
No historical source is relabeled as executing later test additions. The final
integrated full make and final focused regressions bind their own recorded heads.

## Phase C package, provenance and remaining uncertainty

[Focused execution plan](m0-14-phase-b/phase-c-plan.md), machine inventory and
focused Prometheus config propose one **600-second exclusive window**, including
30-second cleanup reserve, for all five archived workload modes followed by one
private Auth/Prometheus pair. No Kubernetes cluster, public port, named/anonymous
volume, new image version, extra monitoring component, paid service or VM is
proposed. Source uses 100m/128 MiB; Prometheus keeps 500m/512 MiB, the fixed
3000-sample limit, 60s interval and 5s scrape timeout. Temporary 1 GiB tmpfs data
is additionally constrained by the unchanged memory cap. Default preflight
resource behavior is unchanged; focused calls use the explicit existing source
cap. This is a protocol fixture, not the telemetry storage/resource window.

The plan requires fresh valid zero/3100/zero source exposition and original
identity, exact fresh Prometheus target/sample-limit cause, up=0/no accepted
synthetic samples and actual fresh recovery without restart. It defines bounded
commands, original-error capture and only owned-ID cleanup. Private host-to-owned
bridge API reachability is a runtime prerequisite: if unavailable, fail closed,
with no firewall or public-port workaround. Actual archived-binary behavior,
Prometheus response format and runtime timing remain unverified until explicitly
authorized Phase C. Uncatchable host loss is not accepted evidence.

`source-bindings.json` freezes exact code/config/build inputs for review. The
static Phase B binary proves build properties only; Phase C rebuilds from its
exact approved clean head and verifies new image/archive identities. It cannot
reuse previous runtime/preflight evidence.

Reader source stays `8967a88503a02024f7542b260008d4e4d37ca8d3`; all 50 package
inputs match its Git objects and its archive reproduces byte-for-byte:
**389120 bytes**, SHA256
`796f1f6267799f88d7cc1cb09f89431a0f2253800a8fd72f00e270ebc767da24`.
Protected main remains `b58ebf414dcf399957d6abd69062488ea418393b`; original
maintenance patch hash `9a437f4cf5a945dcf932bae63ecb67cfcb18120591ccdad2378d27161889d108`
still applies. No rebuild/relabel/install or protected maintenance PR merge is
needed/performed for unchanged reader inputs. No original failed evidence is
modified. All M0-13 and S2-FU-01–09 failed/deferred obligations remain intact.

Next gate: independent review of this complete Phase B source/evidence package,
then explicit exact-source Phase C authorization and current exclusive host
availability. Green offline checks do not authorize execution. Task 5.1 still
needs subsequent separately authorized native/lifecycle/browser/resource
acceptance; Task 6.1 and canonical Task 6.2 remain in their existing order. No
Azure operation, protected merge, canonical publication, enable flag, host
installation, live ingress or archive occurred.
