# M0-14 — authorized native attempt, collector failure retained

**Executed source:** `0a3ca4429c68e9a7ca66409125f09b90502879e2`. Independent review accepted native readiness at this exact clean head, resolving R01/R02 within offline scope. The owner authorized exactly one fresh App/Judge fixture, retained monitoring restart and ≥1800 accepted resource seconds, with **zero replacements and zero runtime repairs**. This was not Task 5.1 acceptance or Gate 2 approval.

The one attempt ran as **`m014-native-cd3fc933`** and stopped on a mandatory collector source-probe failure. No executable source changed during acceptance; all 191 frozen input hashes still matched immediately after cleanup. No repair, replacement, orphan adoption, resumed acceptance or relaxed assertion ran. **Progress remains 5/8; Task 5.1 OPEN, Task 6.1 PENDING, Task 6.2 separately gated.** The target 7/8 was not achieved.

## Source, execution and host prerequisites

The reviewed tree was clean. Go1.25.8 `make test-quick` passed before execution. Existing loop-control/module prerequisites were present; no global host settings changed. The host exposed 12 CPUs, about 11.39 GiB physical memory, roughly 3.5–3.8 GiB available RAM and about 10 GiB free swap during preflight, with over 300 GB available on the work filesystem. These are host observations, not S2 hardware or measured monitoring capacity.

An advisory exclusive measurement lock was held from rebuilding through the native attempt. Actual process inspection found no competing PostgreSQL integration, benchmark or other acceptance workload; only this session's earlier baseline had been observed and finished before reservation. The existing BuildKit container was idle at inspection. No tests/benchmarks were launched during the reserved attempt; post-run checks began after the owner exited and lock release/cleanup were verified. [Window observations](m0-14-final-native-attempt/exclusive-window.json), [execution wrapper](m0-14-final-native-attempt/execution-wrapper.py.txt) and [cleanup](m0-14-final-native-attempt/cleanup-verified.json) retain the actual scope; the advisory lock cannot guarantee that unrelated desktop activity was absent.

The disposable workload archive was rebuilt from exact committed source using Go1.25.8, CGO_ENABLED=0, Linux/amd64 and the existing scratch recipe. Immutable image **`sha256:8676a2b64b314f07ce480f073cb5f94e3fd13f9b1ea9b3858896f35ad64836de`** passed all five archived modes: actual startup, health/metrics, safe structured log emission, management control and clean SIGTERM termination. Network-probe positive control and archive/blob checks passed. [Build identity](m0-14-final-native-attempt/load-identity.json) records archive/binary/source hashes and actual per-mode observations. [Fresh executed preflight](m0-14-final-native-attempt/preflight.json) binds exact source, all tools/archives, nine real parsers, pinned browser and node image. The launch verifier repeated the actual archived-mode checks before creating nodes; no stale archive or preflight was substituted.

Node image remained `sha256:176cdd7b0d7ca08f1787d75853b32540e3650802a0336e7c1274d5490962955c`. Derived Grafana remained exact manifest `sha256:ae86f24d1af9bc32c296c6883339d7070b48f9fb0c6103de9fa84b35595d8c99`; component/plugin pins and CPU/RAM/storage/scrape/retention controls were unchanged.

| Original node | Container identity | Original host PID |
| --- | --- | --- |
| `m014-native-cd3fc933-app` | `3935d3aa06dab66c0d1b4cf59dc92c1a2f0b909081a2216f17d827c6a9b9f87d` | 998516 |
| `m014-native-cd3fc933-judge` | `a57437d9c4035d63d9043e7c5681b163a2f35862ed30af7f3970b8943e636a8d` | 999408 |

The same original cluster was used throughout. The [post-failure source snapshot](m0-14-final-native-attempt/failure-source-identities.json) still matches all five original Pod/container/image identities with zero restarts; Kubernetes Ready/process state does not establish health/metrics HTTP availability. [Summary and actual exit records](m0-14-final-native-attempt/summary.json) bind the identities. Parent supervision run ID was `ec177983241b4155bd522eb14d4b5dad`; original parent PID/start ticks were 997112/2451616. The native entrypoint ran with `--repair-window-seconds 0` and exited **1**, observed from monotonic 24516.160081746 to 25042.974628431 (526.815 s). Every spawned supervised process has its original observed exit record. Collector and owner exited 1; the three fixture daemons exited 143 during deliberate cleanup. This is not a recurrence of the historical unexplained parent SIGTERM/143.

## Native phase disposition

| Required phase | Actual result |
| --- | --- |
| Five sources before admission | PASS: exact Pod/CRI/image/node/running/zero-restart identities, real health/metrics and safe logs |
| Immutable Alloy update | PASS |
| Retirement-policy/tamper checks | PASS: eight checks |
| Native RBAC/admission/network | PASS: 32 checks |
| App and Judge centralized mapping | PASS: actual Grafana frames, expected Line/fields/timestamps/normalized stream and anonymous query denial |
| Exact production Alloy restoration | PASS: mounted production configuration identity restored |
| Operator setup | PASS: exact integrated ingress/provisioned datasources |
| mTLS/Journal/epoch/protocol denials | PASS: 27 checks, including real App/Judge epoch changes |
| Host firewall | PASS: 26 network/HTTP/execution-distinguished checks |
| Admitted requests | PASS: expiry and closing cases; pending 504 at about 5.035/5.023 s, new requests 403 |
| Non-admin browser | PASS: seven checks, both dashboards, visible Explore message and expiry/revocation denial |
| Shared tester/smoke/operator listener | PASS: five concurrent-scope checks |
| Collector | **FAIL after three of six checks** at oversized-scrape source health/metrics probe |
| Authorization-first retirement | NOT REACHED: no new retirement Journal/HTTP/audit timing exists |
| Physical retirement/quiescence/unmount/sentinel | NOT REACHED in this attempt |
| Independent post-retirement source identity/health | NOT REACHED |
| Explicit retained monitoring restart/query | NOT REACHED |
| Steady-state controls/resource Editor browser | NOT REACHED |
| Complete prerequisite manifest/resource window | **GATE CLOSED; NOT STARTED** |

Thirteen mandatory phase receipts passed. Neither the collector receipt nor any subsequent prerequisite receipt was produced. [Operator results](m0-14-final-native-attempt/operator-denials/denials-result.json) separately record revoke observation **1.656507 s**, closing **1.919826 s**, and App/Judge epoch denial **0.894726/0.575530 s** after their recorded observations. These are the earlier protocol cases, **not** authorization-first monitoring retirement. That later retirement sequence never ran, so no 403/502/404 retirement result is inferred.

## Exact failure and diagnostic limits

The collector had set Auth's synthetic `Samples=3100`, observed Prometheus `up=0` and no returned fixture samples, then called the R01 management health helper. At `native-collector.py:50` → `native_sources.py:55`, actual Kubernetes exec of `/fixture workload-probe auth-service` failed. The Go helper panicked at `load-fixture/main.go:117` with **`synthetic endpoint unavailable`**, and the Kubernetes command reported exit 2. The collector's Python process exited 1 and recorded BLOCKED. [Actual result](m0-14-final-native-attempt/collector/result.json), [phase failure](m0-14-final-native-attempt/collector-failure.json) and [complete archived console/diagnostics](m0-14-final-native-attempt/archive-index.json) retain this unchanged.

That Go branch combines a non-200 response and a body-read error into the same panic, and iterates health/metrics from a map. Native output therefore does **not** identify the failing endpoint, HTTP status, body-read error or exact scrape failure reason. The automatic diagnostics captured Pods, events, Deployments, ReplicaSets, nodes, routes, Services, EndpointSlices, CRI, firewall/mount/disk state, component logs and Traefik logs before cleanup. Additional read-only localhost endpoint diagnostics were attempted after the failure, but the owner had already removed App; both attempts report “No such container.” [Those unavailable observations](m0-14-final-native-attempt/collector-endpoint-diagnostics.json) are not represented as a new probe result or acceptance retry.

A **post-cleanup local HTTP diagnostic**, without Docker/native nodes or source changes, reproduces a concrete defect in the frozen synthetic metrics composition. The wrapper calls the real `metrics.Registry.Handler().ServeHTTP`, then appends plain fixture samples after that handler has completed its negotiated compressed body. Using the same one-second Go HTTP client:

| Extra samples | HTTP status | Body result |
| --- | --- | --- |
| 0 | 200 | Successful read |
| 3100 | 200 | `gzip: invalid header` with automatic decompression |

The [exact diagnostic source](m0-14-final-native-attempt/compression_diagnostic_test.go.txt) and [output](m0-14-final-native-attempt/compression-diagnostic.txt) use the unchanged production metrics handler and reproduce only the disposable fixture's append-after-handler composition. This confirms a fixture wire-format defect and explains a plausible body-read failure path; it does **not** retroactively supply the missing native endpoint/status/error. It also means `up=0` plus absence of fixture samples alone does not establish that Prometheus rejected a valid oversized scrape specifically because of its 3000-sample limit. The sample-limit health/refusal/recovery criterion remains FAILED/INCOMPLETE. No compression setting, timeout, assertion, source or workload setting was repaired to obtain a pass.

## Actual collector observations and workload scope

| Collector segment | Produced | Observed unique | Missing | Observed duplicates |
| --- | --- | --- | --- | --- |
| Baseline | 124 | 124 | 0 | 0 |
| Collector disconnected through rotation | 20,120 | 1,140 | 18,980 | 0 |
| Backpressure | 16,260 | 15,422 | 838 | 0 |

The baseline, rotation/reconnect and backpressure recovery checks passed. Seven write retries, 1,019 aggregate dropped entries and 486,559 dropped bytes with reason `ingester_error` were observed separately; they are aggregate collector counters, not a one-to-one explanation of each correlation cohort's missing rows. Effective kubelet rotation stayed 5Mi/two files; the burst rotated file reached **6,081,320 bytes**, explicitly recording overshoot rather than an instantaneous quota guarantee.

The frozen synthetic generator ticks every 50 ms and normally emits one safe verdict-shaped event and synthetic instrumentation sequence per tick per source. Five modes run; Submission burst was 20 during the deliberate disconnect/backpressure segments and returned to one afterward. The local Go wrappers invoke HTTP/RPC/judge/verdict instrumentation directly; they do not perform real Submission transactions, Kafka delivery or sandbox judging. Counts above are actual sequence/query observations for collector segments, **not real request/admission/judging throughput**. No steady-state resource workload/profile or accepted ingestion/query-rate window was reached.

## Resource, tasks and remaining requirements

**Accepted resource duration: 0 seconds. Accepted sample count: 0.** There is no resource-start marker, no complete prerequisite manifest and no accepted resource result. CPU core-seconds/average/throttling, Pod/container WSS/RSS, OOM/restart/eviction behavior over a resource window, active/head series, ingestion/sample rates, API-tail connections, WAL/head/disk high-water, parent reserve, plugin footprint and per-view browser p95 are **NOT MEASURED for acceptance**. Configured limits and successful startup are not substituted for these values.

Authorization-first retirement, physical retained lifecycle, post-retirement source continuity, retained restart, resource browser and ≥1800 actual uninterrupted samples remain open. All component limits, 80% memory/filesystem ceilings, 6000-series budget, 8 GiB reserve, 30s sample gap, five-second query p95 and security deadlines remain unchanged. No S2 capacity conclusion follows.

Task **5.1 remains OPEN**. Task **6.1 did not begin** because its acceptance prerequisite failed; no completed 43-scenario matrix or Gate 2 handoff is claimed. Task **6.2 remains separately gated**. The next work is independent review of the failed checkpoint and any separately authorized offline fixture/probe correction; the one native allowance is exhausted. No further native execution is implied.

## Cleanup, validation and preserved history

The original runner captured two diagnostic sets, closed the gate, requested abort, reaped its children and let the original owner clean up. All five node/network stop/remove commands returned zero. The private work `/var/tmp/m014-native-mo51e72v`, including disposable filesystem images and synthetic credentials, was removed. Read-only verification confirms no owned containers, network, loops or cgroups remain and that the exclusive lock is released. [Cleanup receipt](m0-14-final-native-attempt/stack/cleanup-result.json) and [independent read-only checks](m0-14-final-native-attempt/cleanup-verified.json) are separate evidence; their success does not change acceptance failure.

The public archive preserves all **197** native files with exact sanitized bytes, including failures, original executions, query results, five screenshots and both diagnostic captures. No private keys, node-join tokens, runtime passwords or image archives are included; scans found no redactions necessary. Display-only selected console transcripts normalize trailing spaces/carriage returns; raw archived files retain their hashes. All prior native archives, failures, review scopes and M0-13 deferred/failed obligations remain unchanged.

After the reserved attempt ended, full Go1.25.8 `make test` passed, observability **64 tests PASS**, lifecycle **82 passed/six protected-fixture skips**, release **40 PASS**, strict S3/S2 **175 resources/17 pins each**, strict OpenSpec **12/12**, syntax/artifact/diff checks PASS. These are checkpoint validations, not evidence closing the native failure. The diagnostic test succeeds by reproducing the defect; it is not added to the 64 passing acceptance-regression count.

Production reader/Kubernetes/release/shared/service/Worker/Envoy source bytes remain identical to sealed implementation `8967a88503a02024f7542b260008d4e4d37ca8d3`. The existing 389120-byte reader archive SHA256 remains `796f1f6267799f88d7cc1cb09f89431a0f2253800a8fd72f00e270ebc767da24`; no maintenance artifact was relabeled, merged, published or installed. This continuation changes only evidence/progress/review documentation after execution. Executed-source SHA stays `0a3ca44…`; the final pushed checkpoint is recorded separately in PR #84 and the handoff.

No Azure operation, global host modification, live ingress, security relaxation, component upgrade, protected maintenance/implementation merge, canonical publication, flag change, host installation or archive occurred. PR #84 remains Draft; no Gate 2 approval is claimed.
