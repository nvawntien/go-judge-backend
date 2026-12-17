# M0-14 R03/R04 offline remediation

Scope: Phase A/B of the owner's final remediation instruction. Task 5.1 remains
OPEN, Task 6.1 PENDING, Task 6.2 separately gated; progress **5/8**. This record
will distinguish code regressions from executable/container, real Prometheus,
native Kubernetes and canonical S2 acceptance. The latter executions require
separate authorization; no new runtime acceptance is established here.

## Historical evidence and implementation

The accepted failed record at `7ba7b59d0beeb17f35566aa36f1f989bc14ab618`
executed native source `0a3ca4429c68e9a7ca66409125f09b90502879e2` once in
`m014-native-cd3fc933`. Its complete archive and unknown native endpoint/read
error remain unchanged. The local diagnostic reproduced gzip corruption; it
cannot reconstruct missing native observations.

R03 replaces append-after-handler composition with a fixture-only constant
collector registered once in the existing production registry. The production
handler performs all content negotiation, compression and serialization. Each
collection snapshots the atomic count once and emits unique bounded slots with
no retained vector labels. Production instrumentation and resource limits stay
unchanged. The executable and regression HTTP servers share
`fixtureMetricsHandler`; restoring its previous composition must fail the wire
transition regression.

The probe uses injected HTTP clients/endpoints in tests, deterministic health
then metrics ordering, and the existing localhost URLs in the CLI. It fully
reads/decodes bounded bodies, parses the actual negotiated Prometheus text or
delimited protobuf format with the pinned compatible `expfmt` library, checks
production identity/families and exact unique synthetic slots. OpenMetrics
requests negotiate the production handler's supported fallback; the fixture
does not add OpenMetrics serialization. The diagnostic bound is 3100 × 128 bytes
for fixed synthetic samples plus 512 KiB for the fixture's fixed production and
runtime families. Exceeding it fails explicitly, independently of production
scrape/storage configuration.

Structured failures distinguish construction, transport, timeout, status,
body-read, compression, size, exposition, identity, missing families and sample
errors. The primary failing management command retains sanitized structured
stdout/stderr, actual exit, endpoint observations, original timestamps and
fixture/Pod/container/image identity before owner cleanup. Untrusted response
bodies and runtime stderr are withheld. Successful legacy fields remain.

The collector verifies original Auth source identity and zero samples, a
successful exact target baseline, control readback to 3100, valid complete source
exposition with 3100 unique samples, a newer exact failed scrape and its specific
sample-limit cause, `up=0`, no accepted synthetic samples, then control readback
and a fresh successful scrape after reset to zero. Both existing 70-second
scrape waits remain unchanged, as do source/capture and outer phase deadlines.
No restart is used for recovery.

The exact error is `sample limit exceeded`, defined by
[Prometheus v3.16.0 target.go](https://github.com/prometheus/prometheus/blob/v3.16.0/scrape/target.go)
and propagated to target reporting by
[scrape.go](https://github.com/prometheus/prometheus/blob/v3.16.0/scrape/scrape.go).
This is source-backed expected behavior. Actual locked Prometheus confirmation
belongs to separately authorized Phase C, and is not inferred from boundary
doubles or generic `up=0`.

R04 integrates reviewed develop `eff1bd491e5ac03d76248430652f09997cba9dbc`
from merge base `8c377b0492ccf9b50d42ae322aea54d886661eaa`. Incoming changes
include M1-03 content-track enforcement/schema/proto/client changes and accepted
ADR-0005/ADR-0007 updates. A normal develop-to-feature merge preserves both
histories. Two incoming create-submission tests receive the required Nop logger
before their optional attempt repository. Successful Run Code and durable-flow
fixtures explicitly supply DSA; missing/unsupported production Track remains
fail closed. Premium denial/transaction/no-secondary-data assertions remain.

## Executable preflight and boundaries

All five archived workload modes must pass initial zero, actual control/probe
3100 and reset zero states, with parsed exposition and exact samples, safe logs,
original container/image identity, no restart/OOM, clean SIGTERM and verified
container absence after cleanup. This changes preflight implementation, not its
execution authorization. The static Go1.25.8/CGO=0/Linux/amd64 scratch build,
non-root/network-none constraints and immutable archive checks remain.

No Go source file was split out: explicit build/test source inventories continue
to name `load-fixture/main.go` and `main_test.go`. The new Python sample verifier
is captured by the complete tracked-source preflight seal. Startup, collector,
retirement, physical lifecycle, retained restart and resource health share the
same source management probe; only the collector's oversized state supplies its
explicit expected sample count. Browser supervision and cleanup are preserved.

## Evidence and remaining gates

Validation and provenance receipts are recorded in the adjacent directory as
executed. Pending checks are not passes. Hosted CI must identify both the exact
PR head and the separate tested merge commit.

Accepted resource duration and samples remain **0 seconds / 0 samples**. There
are no new accepted CPU, memory, filesystem, series, ingestion, API-tail or query
measurements. Existing budgets and thresholds remain provisional and unchanged.

After green integrated CI and independent review of this source, Phase C needs
explicit focused executable/container plus isolated Prometheus authorization
and exclusive host availability. Full native acceptance needs a later separate
exact-source authorization. Task 6.1 follows successful Task 5.1. Protected-main
maintenance, implementation merge, publication, host installation, Azure/S2
operations, live enablement and archive retain their separate approval gates.
Every M0-13 failed/deferred obligation, including S2-FU-01–09, remains intact.

## Executed hosted checkpoint and coordination block

Implemented source `c5febb6ad103b5bb0f6b2dce8fad0740f20600eb` is pushed to draft
PR #84. Its normal integration merge is
`cac9b7b1879a55bb01ecaf74e5dde4446c5cf8a1` with parents `7ba7b59…` and
`eff1bd4…`; R04 test-only corrections are separate commit `56f61a7…`, followed
by separate R03 fixture/regression commits. GitHub actually checked out
`50890f9a9e34d862220cbc475442f86d58fb1bc3` for the source checkpoint.

[CI run 47644326275](https://github.com/nvawntien/astracode/actions/runs/47644326275)
and [OpenSpec run 47644326345](https://github.com/nvawntien/astracode/actions/runs/47644326345)
completed successfully: **19 successful checks, three intentional skipped jobs,
zero failures** across CI/OpenSpec/reviewed-S3 workflows. The skipped jobs are
release-verification recording plus the two unselected protected S3 jobs. Strict
OpenSpec passed **13/13 current items**, including incoming add-content-tracks.
`hosted-checkpoint.json` records exact job identities and results.

- `hosted-wire.txt`: actual production-handler/collector/probe HTTP tests and Go
  race/vet passed. All 12 format/encoding combinations exercised 0→3100→0,
  complete decoding/parsing, exact unique slots and production families. The
  largest recorded valid body was **123375 bytes**, below the **921088-byte**
  fixture diagnostic bound. This measures response size only.
- `wire-mutation.json`: actual temporary restoration of the previous shared
  handler composition made the same transition regression fail (Go exit **1**,
  compression category). The corrected source passed. Neither committed source
  nor a running native fixture was modified by mutation testing.
- `hosted-boundaries.txt`: **12 focused Python tests passed**, including the
  actual collector/Fixture/native_http composition, cause/target/freshness/count/
  duplicate/identity/recovery negatives and primary failed-command/timeout
  diagnostics. They use deterministic endpoint/process/clock boundary doubles,
  not real Prometheus, Kubernetes, browser or archived-binary execution. Existing
  hosted lifecycle suite ran **88 tests: 82 passed, six protected-fixture skips**;
  skipped fixtures are not runtime passes.
- `hosted-postgres.txt`: actual owning-database suites passed, including current
  detail snapshots with denied-track no-secondary-data assertions and the
  content-track access matrix. Hosted Go module test/vet/race checks passed,
  including the successful Run Code correlation test. The separately guarded
  PostgreSQL+Kafka durable-flow fixture was corrected/compiled but was not rerun;
  its earlier accepted runtime evidence keeps its historical source scope.
- `initial-hosted-classification-failure.txt`: preserves the first added Go
  negative regression's failed diagnostic precedence at `61acbb9…`. Source
  `09197a2…` corrected missing-family precedence, and the subsequent focused
  hosted checks passed. No native failure was repaired or relabeled.
- `maintenance-applicability.json`: original maintenance patch still applies to
  exact protected main in a separate temporary Git index; no main worktree,
  branch, service or installed package was changed. All 50 reader inputs match
  their sealed Git objects and the original archive hash remains unchanged.

**Phase B is incomplete.** The user requires explicit Codex 2 confirmation of
PostgreSQL completion, owned-resource cleanup, measurement-lock release and no
conflicting workload. That confirmation has not arrived. The reserved window
was **2026-12-06 11:07:00–11:17:00 UTC** and was honored; expiry alone is not
release. The 11:36:54 UTC read-only inspection found the lock available, no
matching Go/make/PostgreSQL/native resource process and only the unrelated
existing buildx container. No M0-14 local container, full test, race compilation,
image build/pull, database fixture or native fixture was started. No workload was
interrupted and the lock was not deleted, recreated or retained by M0-14.

After explicit release, remaining authorized local verification is the quick
baseline, complete observability/contract/legacy-wire tests, affected/full
module race/vet, complete release/lifecycle suites, full repository `make test`,
strict S3/S2 render/schema and strict OpenSpec/artifact/diff checks. Hosted checks
above are recorded as hosted results; they are not claimed to be a local
`make test` execution. Further source edits require the applicable checks again.

This checkpoint is **implemented, partially validated, not Phase-C ready**. No
focused executable or native authorization is requested before completing Phase
B. Normal review and all operational approval gates remain in force.

## Subsequent Phase B completion

The Orchestrator subsequently confirmed explicit M1-13 cleanup/release at
committed evidence `f0d191aeb74f118ba9f61dafdff358164c10d306`. The authorized
local work resumed under the existing lock and completed. The earlier pending
status above is preserved as the actual historical checkpoint, not current state.
See [completed Phase B](m0-14-phase-b.md) for all local results, additional
preflight regression corrections, latest reviewed develop integration, unchanged
reader provenance, verified lock release and the unexecuted Phase C package.
Progress remains 5/8, accepted resource duration/samples 0/0.
