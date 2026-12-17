# M0-14 — maintained Phase C attempt: failed baseline and incomplete tag restoration

**FAILED. The one approved retry is consumed. No replacement, source change,
runtime repair, timeout extension or tag repair occurred.** All five actual
archived executable modes passed, but this subset is not Phase C acceptance.
Prometheus baseline failed; cleanup is **INCOMPLETE_TAG_NOT_RESTORED**.

## Authorization and executed identities

The independent review accepted R05 and authorized exactly one attempt against
source `ffdbc419eeee9699fab0def1c7c5132c8e99e776` and committed driver
`tools/observability/phase_c.py`, SHA256
`2868c45dbc707a78c75f6aa6927f6cc5c81931192e5e7e147af78fed0d2cc511`.
The reviewed source's successful CI-tested merge was
`da3776388742b9ca89a4e50f22e0a1a995d19eee`. Integrated develop in that source
remained `c7a56ee341887652702c9eeed287a7920b60ad08`.

The exact maintained CLI ran directly from the clean approved HEAD. No temporary
orchestration wrapper or monkey patch was used. The output directory was
`/var/tmp/m014-phase-c-856d9a31c914`; the distinct resource owner was
`4433d31fba95`, PID **1534102**. The driver acquired the original shared lock.
Current host checks found no conflict/reservation, 12 CPUs, at least 2 GiB
available RAM/free disk and the exact cached Prometheus pin. All 35 bindings,
driver, plan and configuration hashes matched. The clean executed source was
verified again after independent cleanup, before these documentation edits.

The raw output and adjacent original console/exit receipt are retained locally.
The committed package contains all **143 process receipts and three HTTP
receipts**, exact captured driver, plan/bindings/config, inventories, mode
results, container snapshots/logs, primary failure and independent inspection.
Published copies omit unrelated inventory stdout and public maintainer metadata;
original record hashes/local bytes remain preserved. No binary or image archive
is added to Git. See [summary](m0-14-phase-c-maintained-attempt/summary.json),
[owner exit](m0-14-phase-c-maintained-attempt/owner-exit.json),
[original result](m0-14-phase-c-maintained-attempt/result.json) and
[sanitization](m0-14-phase-c-maintained-attempt/sanitization.json).

## Actual artifact verification

Fresh Go1.25.8 / CGO=0 / Linux-amd64 compilation, static ELF/no-interpreter
inspection, scratch build, archive save, full graph/executable verification,
archive load and actual Docker identity inspection passed. The built binary is
byte-identical to the earlier retained binary; the root index/attestation/archive
are separate identities. The runnable manifest/config/layer also match their
earlier identities. No identity types are substituted for one another.

| Identity | Actual SHA256/digest |
| --- | --- |
| Binary, 14421271 bytes | `ee60ad10094fe4ffeaab83e52b570d0fca603f31f5b80e0a5c9fb1da3b2e5e2a` |
| Archive, 7698432 bytes | `f021d00325c0db944e9cbb40b48bbd46c2e63b0f2676263a9779df2f709a6ee8` |
| Root OCI index | `sha256:8d2f3a298db3f8e0a42fd717a5c867e0acb3010a9b78e5367dcbca78d03bba2b` |
| Selected Linux/amd64 manifest | `sha256:b9763ed184b4d19662cc8294410035cdce72750a0bb7684f5a869199473a9987` |
| Image config | `sha256:6fd3e13361ba58be2158135d0d7861ae049f816316bb1d79d2a7b9c9bf972759` |
| Filesystem layer | `sha256:034b270f2d8c6896f958fbd45643ebec9f0ea0497d35f150dc3664c3141110f4` |
| Attestation manifest | `sha256:af59d89d010587062aabb18bf0d94fd5173a1c0865367ebaa0328afac9aac97e` |
| Actually loaded Docker identity | `sha256:8d2f3a298db3f8e0a42fd717a5c867e0acb3010a9b78e5367dcbca78d03bba2b` |
| Actual Prometheus image | `sha256:e04987641b57704f408e31f6373ba4138ecf27cb4a165d24aabb6c38fddd0f06` |
| Focused Prometheus config | `69c973d8e5473392d2ed77593f35d81125880714539be4558858b0a482022897` |

Full metadata and seven verified graph blobs are retained in the
[artifact receipt](m0-14-phase-c-maintained-attempt/artifact.json).

## Five actual archived modes

| Mode | 0 → 3100 → 0 and unique slots | Exit/cleanup | Phase elapsed to next phase |
| --- | --- | --- | --- |
| auth-service | PASS, exactly 3100 unique slots | Exit 0, absent | 5.7944s |
| problem-service | PASS, exactly 3100 unique slots | Exit 0, absent | 5.2695s |
| submission-service | PASS, exactly 3100 unique slots | Exit 0, absent | 6.3970s |
| judge-worker | PASS, exactly 3100 unique slots | Exit 0, absent | 6.2004s |
| synthetic envoy | PASS, exactly 3100 unique slots | Exit 0, absent | 5.6633s |

Each actual shared-helper result records startup, health/metrics HTTP 200,
complete valid decoded/parsed exposition, required production families and
identity, exact control readback, safe structured synthetic log, unchanged
container/image, zero restart/OOM observations, clean termination and confirmed
removal. Synthetic Envoy uses metrics identity **unknown**, not the real Envoy
exporter. Each mode ran with actual **100m CPU / 128 MiB RAM**, read-only root,
nonroot user, cap-drop ALL and no network. Original mode JSON and process
receipts preserve endpoint/sample/identity evidence without reconstruction.

## Real Prometheus result and original failure

The isolated Auth/Prometheus pair was created on one private internal bridge,
without public ports or Docker volumes. Actual inspected limits were Auth
**100m/128 MiB**, Prometheus **500m/512 MiB**, with the reviewed bounded tmpfs,
read-only configuration mount and unchanged 3000-sample / 60s / 5s settings.
Recorded snapshots show restart count 0 and OOMKilled false. These are short
runtime identity/configuration observations, not measured resource acceptance.

The actual version command reports **Prometheus 3.16.0**, revision
`e2e28adeee2c5883d000fc82aca6008cfbf7e96d`, Linux/amd64. An initial readiness
receipt has null status/body; its transport cause was not captured and is not
invented. The next readiness request returned HTTP **200** at
**2026-12-06 14:50:07.851416 UTC**. The actual Auth management probe passed
health/metrics with zero extra samples before baseline.

The first target request, at **14:50:08.876959 UTC**, returned HTTP **200**:

```json
{"status":"success","data":{"activeTargets":[],"droppedTargets":[],"droppedTargetCounts":null}}
```

The actual strict `native_samples.target` selector therefore raised
**AssertionError: Exact single original Auth target required**. Original failure
record: **14:50:08.878714 UTC**, monotonic **40373.462095273**. The baseline wait
stopped on that assertion; there was no further target query or acceptance poll.
Captured Prometheus logs report configuration loading and readiness, but do not
establish why no target was available at that first query. That remains a review
finding; discovery timing or a corrected readiness policy is not inferred as an
observed result and no verifier change was attempted.

| Required Prometheus observation | Actual result |
| --- | --- |
| Fresh successful target baseline / up=1 | FAILED before selection; no target/sample |
| Pair oversized exposition/control | NOT REACHED |
| Fresh sample-limit rejection / up=0 | NOT REACHED |
| Actual target lastError / lastScrape | NOT OBSERVED; no target row returned |
| Reset and fresh recovery / up=1 | NOT REACHED |

The five separate mode oversized probes do not supply missing Prometheus
rejection evidence. Empty targets are not a sample-limit rejection or a baseline
pass. No source/Prometheus restart, retry, replacement, firewall workaround or
timeout expansion was used.

## Duration and independent cleanup — incomplete tag restoration

- Lock/start: **2026-12-06 14:49:34.286015 UTC**.
- Finish: **14:50:10.132865 UTC**; original owner exit **1**.
- Actual total: **35.84687603700149 seconds** within 600 seconds.
- Cleanup phase: **1.2326198859955184 seconds**, finished **14:50:10.126003 UTC**.
- Independent read-only verification: **14:51:16.542772 UTC**.

Independent inspection verified owner PID absent; all seven planned container
names, all seven returned IDs and the unique owner-label inventory absent; both
network name and returned network ID absent; no owned volumes or published
ports. The original lock was independently reacquired and released. Successful
scoped inventory/definitive not-found results distinguish absence from UNKNOWN.
Unrelated container-name and network-name sets match the pre-execution inventory.
This does not imply unchanged global image-cache/tag state.

**Tag restoration failed and remains unresolved.** The original pre-existing
tag pointed to
`sha256:8676a2b64b314f07ce480f073cb5f94e3fd13f9b1ea9b3858896f35ad64836de`.
The driver's restoration command exited **1**, reporting **No such image** for
that identity. Independent inspection confirms the old identity ABSENT and the
shared workload tag PRESENT at the newly loaded root
`sha256:8d2f3a298db3f8e0a42fd717a5c867e0acb3010a9b78e5367dcbca78d03bba2b`.
The original cleanup row remains UNVERIFIED; the independent aggregate is
INCOMPLETE_TAG_NOT_RESTORED. No overall successful cleanup or Phase C acceptance
is claimed. No explicit old-image deletion command was issued; the exact point
at which its identity became unavailable was not observed. No manual tag/load/
cache repair occurred after failure. Reconciliation needs separate review and
authorization; there is no automatic retry.

See [independent cleanup](m0-14-phase-c-maintained-attempt/independent-cleanup.json)
and its inert read-only inspection script. All original failure and cleanup
receipts remain available, including the tag command stderr.

## Checkpoint boundary

Evidence-only checks PASS: strict OpenSpec **14/14**, JSON/JSONL, captured-driver
AST/hash, every frozen source binding, all 50 reader inputs, original failed
package hash index and `git diff --check`. Actual outputs/exits are retained in
[checkpoint-validation.json](m0-14-phase-c-maintained-attempt/checkpoint-validation.json).
These checks do not change the failed runtime or incomplete tag restoration.
The final evidence head and its exact hosted CI-tested merge/result are reported
in draft PR #84. No executable/shared source change or additional runtime follows
from packaging this failed attempt. The original failed Phase C/R05/native
records and reader/release provenance remain unchanged.

Progress remains **5/8**, Task 5.1 OPEN, 6.1 PENDING, 6.2 separately gated.
Accepted native resource duration/samples remain **0/0**. All M0-13/S2-FU-01–09
failed/deferred obligations and withheld M1-13 Task 2.6 handoff remain intact.
No Phase D/full K3s/resource window/operator retirement/retained restart/Azure/
merge/publication/host install/deployment/live enablement/flags/archive is
authorized. Next gate is independent review of the baseline-selection failure
and incomplete tag restoration, with separate authority before any correction,
reconciliation or new execution.
