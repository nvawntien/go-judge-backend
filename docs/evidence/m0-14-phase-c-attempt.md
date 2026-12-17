# M0-14 Phase C — failed bounded artifact-verification attempt

**FAILED. One authorized attempt consumed; no replacement or runtime repair.**
The temporary owner failed in its additional archive reader before any workload
container or Prometheus execution. This does not establish a Go-fixture or
Prometheus failure. Phase B acceptance remains separately recorded.

Executed approved source: `51a53b8af2f743f02a07e081c47284faef8dd723`.
Integrated develop: `c7a56ee341887652702c9eeed287a7920b60ad08`.
Its accepted CI-tested merge: `05cffadc74902124b58ae7a42e2a85d81a2cf491`.
No develop merge or reviewed source/helper modification occurred. All frozen
source hashes matched after the attempt, before evidence edits.

## Authorization, owner and actual duration

The owner supplied **ACCEPT PHASE B — AUTHORIZE ONE BOUNDED PHASE C EXECUTION**
at exact source 51a53b8, accepting R03/R04 and the approved focused plan subject
to global deadlines and immutable resource ownership. The newer develop archive
metadata was explicitly excluded from merging solely for this execution.

The temporary wrapper was permitted to implement that plan, not replace the
actual verifiers. Its original source is retained as `execution-owner.py.txt`,
SHA256 **4f1b28cd13e3d90c1a0f6cbf6c60b60b7e9171c3386eb821f59b8037ae6d89c6**.
It attached unique ownership labels at the real subprocess boundary without
modifying the shared helpers or returning fake process results. No Docker
workload create/run command was ultimately reached.

- Owner: `947b16a29c84`, PID 1415385, original process exit **1**.
- Existing measurement lock acquired: **2026-12-06 13:00:17.384348 UTC**.
- Owner finished/released lock: **13:00:20.877933 UTC**.
- Actual owner duration: **3.493608801996743 seconds** of the 600-second maximum.
- Cleanup phase: **0.302105027003563 seconds**; 30-second reserve was available.
- Independent cleanup/lock verification: **13:02:21.861124 UTC**.

The complete predeclared inventory, wrapper hash, absolute monotonic deadlines,
existing tag identity and current host/resource/source-binding checks were
persisted before building. No competing resource workload or active reservation
was observed. `runtime_started=true` in the original result means entry into the
fresh build phase, not creation or execution of a workload container.

## Actual failure and artifact identities

Fresh Go compilation, metadata/readelf inspection, scratch-image build and image
save returned exit 0. The owner then loaded the archive's top-level descriptor
JSON and assumed it had a `layers` member. The original primary failure was
recorded at **13:00:20.570295 UTC**, monotonic **33785.153676021**:

```text
KeyError: 'layers'
```

The retained wrapper contains the failing access:
`for layer in manifest['layers']:`. A complete Python traceback was not recorded
by its catch handler; none is fabricated. The original type/message, phase,
commands, exits and source are preserved.

Read-only post-cleanup inspection shows the descriptor points to a **nested OCI
image index**, whose keys are manifests/mediaType/schemaVersion. Its children
are the Linux/amd64 manifest and an attestation manifest. The extra owner reader
incorrectly treated that index as a layer-bearing manifest. It should have
resolved the descriptor type before traversing layers; no correction was made
or executed during/after this attempt.

An initial post-cleanup textual annotation incorrectly called the indexed object
an image configuration. Its captured keys already showed an index. That initial
annotation is retained explicitly as superseded; the corrected descriptor-tree
inspection is the authoritative postmortem. It is read-only diagnosis, not a
runtime repair, archive reload, acceptance retry or replacement.

| Artifact | Actual identity |
| --- | --- |
| Fresh static binary | SHA256 `ee60ad10094fe4ffeaab83e52b570d0fca603f31f5b80e0a5c9fb1da3b2e5e2a`, 14421271 bytes |
| Docker image / OCI index | `sha256:f185eb4d09529ca8ead19298784d86b747cb7dc9ce69716c2364ebbeaf51b522` |
| Linux/amd64 manifest | `sha256:b9763ed184b4d19662cc8294410035cdce72750a0bb7684f5a869199473a9987` |
| Saved archive | SHA256 `65a6e03d311e084aaf1a5a4a6b01a352112120bdc2fcfc485db40947cc4f9054`, 7698432 bytes |
| Focused Prometheus config | SHA256 `69c973d8e5473392d2ed77593f35d81125880714539be4558858b0a482022897` |
| Cached locked Prometheus image | `sha256:e04987641b57704f408e31f6373ba4138ecf27cb4a165d24aabb6c38fddd0f06` |

Go metadata reports Go1.25.8, CGO_ENABLED=0, GOOS=linux, GOARCH=amd64; ELF output
has no dynamic interpreter. These are build observations. The fresh executable
was not run and the archive-load/loaded-image-to-executable acceptance path was
**not reached**. The binary and complete archive remain at
`/var/tmp/m014-phase-c-947b16a29c84`; hashes and small metadata are committed,
without publishing the binary/image as a canonical release.

## Acceptance status — no successful subset substitution

| Criterion | Actual result |
| --- | --- |
| Auth archived 0→3100→0 | NOT REACHED |
| Problem archived 0→3100→0 | NOT REACHED |
| Submission archived 0→3100→0 | NOT REACHED |
| Worker archived 0→3100→0 | NOT REACHED |
| Synthetic Envoy archived 0→3100→0 | NOT REACHED |
| Isolated Auth/Prometheus pair | NOT CREATED |
| Actual Prometheus version command | NOT EXECUTED; only cached image identity inspected |
| Baseline/oversized/rejection/recovery | NOT REACHED |
| Actual lastError/lastScrape/query timestamps | NOT OBSERVED |
| Source health/sample count/unique slots | NOT OBSERVED |
| Container restart/OOM observations | NOT OBSERVED; no workload container existed |

The approved intended source constraints remain 100m/128 MiB; Prometheus
500m/512 MiB, fixed 3000-sample limit, 60s/5s scrape settings and reviewed temporary
storage. None was instantiated. No configured budget is relabeled measured use.
There is no new resource acceptance duration/sample, native acceptance or S2
capacity evidence.

## Cleanup, source preservation and next gate

The owner recorded the primary failure before cleanup and stopped the attempt.
All seven planned container names were absent; the network was absent and no
owned volume or published port existed. Independent verification confirmed the
owner process absent and reacquired/released the original lock. The prior local
tag was restored to its observed original image:
`sha256:8676a2b64b314f07ce480f073cb5f94e3fd13f9b1ea9b3858896f35ad64836de`.
No previously cached image was deleted by digest and no unrelated resource was
modified. The newly built image/archive are retained as inactive diagnostic
artifacts; there is no running fixture. All cleanup command return codes remain
in the package, including expected exit 1 for inspection of absent resources.

The original [result](m0-14-phase-c-attempt/result.json),
[summary](m0-14-phase-c-attempt/summary.json),
[planned inventory](m0-14-phase-c-attempt/planned.json),
[independent cleanup](m0-14-phase-c-attempt/independent-cleanup.json),
[corrected read-only diagnosis](m0-14-phase-c-attempt/post-cleanup-archive-diagnosis.json)
and all 27 actual subprocess records are retained. Published copies omit only
unrelated resource names and public maintainer metadata; original hashes and
raw local records are preserved. The exact failing wrapper is inert evidence,
not a corrected runner or instruction to rerun. The hash index covers the public
package. There are no missing runtime query/probe/screenshot files to recover:
those operations never ran.

The next gate is independent review of this failed evidence and a separately
authorized offline wrapper correction / fresh execution decision. No automatic
second execution, full K3s fixture, operator retirement, retained native restart,
resource window, Azure action, protected merge, publication, host install, live
deployment, enable flag or archive follows.

Progress remains **5/8**: Task 5.1 OPEN, Task 6.1 PENDING, Task 6.2 separately
gated. Accepted resource duration/samples remain **0/0**. Original M0-14 failures
and every M0-13/S2-FU-01–09 obligation remain unchanged.

Evidence-checkpoint validation: strict OpenSpec **14/14 PASS**, JSON/JSONL and
inert-wrapper syntax/hash checks PASS, all frozen source bindings unchanged,
retained binary/archive and seven blob hashes verified read-only, and
`git diff --check` PASS. Actual outputs/exits are retained in
[checkpoint-validation.json](m0-14-phase-c-attempt/checkpoint-validation.json).
These checks validate the evidence package; they do not turn the failed
execution into runtime acceptance.
