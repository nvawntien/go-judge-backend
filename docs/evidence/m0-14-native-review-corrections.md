# M0-14 R01/R02 — corrected offline native preparation

Reviewed checkpoint: `8af49e2406530d5522af4c500427d20924126884`, draft PR #84. Independent disposition was **REQUEST CHANGES; do not launch the next native fixture**. The existing retirement classification, authorization-first approach and production security contract were accepted only within their offline evidence scope. This record resolves the requested source corrections for independent review; it does not declare that review approved or authorize native execution.

Progress remains **5/8**, Task 5.1 OPEN, Task 6.1 pending, Task 6.2 separately gated. Accepted resource seconds remain **0**. No container, native fixture, replacement, runtime repair, actual resource sampling, resource prerequisite publication, Azure operation or live change ran in this continuation. Tests use endpoint/process doubles and virtual clocks; the Node test executes a function in a VM without loading Playwright or starting a browser.

## R01 — collector source-health call

**Resolved in source and offline regressions.** `native-collector.py:50` now calls `source_health(f.c, modes=('auth-service',))` after observing `up=0` and absence of the rejected fixture samples, before restoring `Samples=0` and observing `up=1`. The helper invokes `/fixture workload-probe auth-service` through the existing Kubernetes management-exec boundary. The existing Go probe performs actual localhost HTTP requests to health and metrics, requires both HTTP 200, and verifies the expected metric identity. The collector records the returned health/metrics and identity observations. Scrape refusal, recovery, freshness and the other collector assertions remain intact.

`native_http.execute` still refuses source GET `/health` and every source operation except fixed-name PUT `/fixture` through `workload-control`. No Pod-network access, monitoring listener, NetworkPolicy or firewall permission was restored or widened.

`test_native_collector.py` executes the **actual collector script, actual Fixture methods and actual native_http transport implementation**. Only Kubernetes/HTTP endpoint responses and elapsed waits are doubled. It does not replace the collector with a successful child process and does not mock `Fixture.http`:

- Restore exactly the old GET health call in memory: real transport raises `ValueError: source control only`, after the first three collector checks; the collector records BLOCKED at the sample-limit phase.
- Execute the corrected checked-in collector: all six checks pass; the test asserts refusal → management health/metrics probe → scrape recovery ordering and absence of rejected samples.
- Return HTTP health 500 or metrics 500 from the management probe: the collector records BLOCKED and never records sample-limit health success.
- AST-audit direct source HTTP calls: the only remaining non-test literal source caller is `Fixture.source`, using PUT `/fixture`. The restored GET string exists only inside the intentional negative regression.

### Why the previous 54 tests missed R01

The full-entrypoint test doubled each stage as a `Child` that wrote PASS without executing the stage body. Its fake `Fixture.http` also returned an empty string for arbitrary calls. The separate source-transport test correctly checked that GET `/health` was refused, but never ran the collector against that contract. Parser checks stopped at argument parsing. Those tests covered their stated orchestration/transport boundaries, but their composition missed this cross-file regression. The new actual-collector test closes that gap, and the caller audit prevents reintroducing an unsupported literal source operation.

## R02 — authoritative pre-retirement grant

**Resolved in source and offline regressions.** `native_retirement.py:47` requires `transition['before']['operator_present'] is True`; the existing `after['operator_present'] is False` assertion remains. The transition comes from the existing actual Journal adapter under its lock. Production authorization code is unchanged.

`test_native_retirement.py` restores the previous missing precondition in memory: the old verifier accepts a cached HTTP 200 with an absent, missing or non-boolean authoritative pre-grant; the corrected verifier refuses all those cases. Existing regressions continue to reject missing/inconsistent lifecycle state, wrong operation or clock domain, substituted wall-clock timestamps, uncorrelated denials, backend 502, unverified 404, transport failure, timeout, late 200 and late observations. The 200 positive control, exact operation binding, original clock provenance, correlated forward-auth 403, two-second security bound and three-second observation bound remain unchanged.

## Bounded cross-file integration audit

| Boundary and callers | Finding and resulting contract |
| --- | --- |
| Source startup: `native-stack.py` → `verify_sources` | Same five sources, immutable image, CRI, node, log and endpoint assertions before admission. No additional startup command; all existing command budgets now use the original per-source 30s deadline, and late results fail. |
| Source control: collector calls and acceptance steady-state reset → `Fixture.source` → `native_http.execute` | All callers use fixed-source PUT `/fixture` through management exec and the localhost control client. Unsupported operations remain refused. No incompatible live caller remains in `tools`, `scripts` or `infra`. |
| Source health: collector sample-limit, post-retirement core check, resource-node capture | All use the same management probe. One batched Pod read plus one exec per requested source replaces repeated Pod reads; all five sources require six Kubernetes calls, the collector's one-source check requires two. A shared 10s health budget is capped by any enclosing deadline. |
| Source continuity | Every snapshot carries original Pod UID, image, node, CRI container ID and restart count. `source_continuity` compares these with the actual pre-admission `source-startup.json`, at post-retirement health, before resource gate publication, before accepting every resource sample, and during final evaluation. The startup file remains covered by the original hashed phase receipt and fixture/node binding. A replacement before the first sample cannot become a new baseline. |
| Authorization-first and physical retirement | R02 strengthens the authoritative precondition only. Existing HTTP/audit/deadline verification precedes physical teardown. Physical helper still proves actual quiescence/unmount/retained sentinel; 404/502 still cannot prove authorization. No production retirement change. |
| Retained restart | Existing explicit fixture resume creates a new synthetic prior-core operation and restarts only monitoring. Source Pods must retain their original identities. Exact monitoring readiness, Journal monitoring readiness and an actual centralized query still precede the resource gate. No real database/Kafka drain claim. |
| Supervisor and prerequisites | Existing original execution receipts, hashes, distinct live process identities, heartbeat and all mandatory phase checks remain required. The runner regression injects a source replacement before resource state and verifies diagnostics/cleanup without a resource gate. Historical orphan continuation stays diagnostic-only. |
| Resource capture/cadence | Full guest capture has a 20s inner budget within the unchanged 30s outer exec bound. CRI/Kubernetes/private HTTP operations use the remaining capture budget; slow captures fail instead of gaining time. Sampling targets the next start at 10s rather than sleeping an extra 10s after capture. Actual sample gaps remain strictly ≤30s and are checked immediately. No threshold or minimum duration changed. |
| Browser completion | Existing 30s result wait could be exceeded by finishing all three views after the resource end marker. The resource browser now checks the end marker between views, bounds navigation plus settlement to the existing 15s per-view budget, and bounds the final screenshot to 5s. It still settles the current view and preserves all actual query validity/coverage requirements. Ordinary non-resource browser behavior is unchanged. |

### Timing regressions and practical limits

`test_native_sources.SourceHealthBudgets` executes the shared helper with deterministic command latency: six 1s boundary calls finish in 6s with decreasing 10/9/8/7/6/5s transport budgets; late calls and an expired enclosing deadline refuse completion. Startup retains its original 30s per-source deadline and adds no calls. `test_native_source_control` verifies remaining time reaches Kubernetes lookup and private HTTP, and an expired budget launches neither operation.

`test_native_resource` executes the real sampler loop with endpoint/clock doubles. With 20s capture plus 1s management overhead, the old unconditional 10s sleep yields a forbidden 31s sample gap; corrected scheduling keeps the gap at 21s. The original ≥1800s duration and resource checks still apply to the synthetic model. A replaced first source is rejected before `resource-start.json` can be emitted. No measured native window is produced by this test.

`test_native_browser_completion` executes the actual `resourceWindow` function in Node's VM with page/IO/clock doubles. Restoring the missing between-view guard produces completion 44.7s after an end marker arriving during the first view; corrected code finishes in 14.9s in the same model. The existing 30s owner result wait is unchanged. No browser or container starts in this test.

These bounds and regression results are **not native latency measurements**. Actual aggregate capture cost, startup timing, browser navigation and screenshot latency remain risks for the separately authorized fixture. A slow operation must fail and retain diagnostics; no timeout increase or runtime repair is preauthorized.

## Validation and preserved provenance

New transcripts normalize terminal whitespace only. The previous native archive and all previous evidence/review artifacts remain unchanged.

- [Session baseline](m0-14-native-review-corrections/baseline.txt): Go1.25.8 `make test-quick` PASS before editing.
- [Observability fixture tests](m0-14-native-review-corrections/tests.txt): **64 PASS**, including the actual collector, retirement mutations, source continuity, sampling cadence, browser function and existing supervision regressions.
- [Full repository `make test`](m0-14-native-review-corrections/make-test.txt): PASS, including Go/vet/race, website tests/build, Compose and OpenSpec.
- [Lifecycle](m0-14-native-review-corrections/lifecycle.txt): **82 passed, six protected-fixture skips** (88 total); historical accepted protected-root/ENOSPC evidence is retained, not rerun here. [Release](m0-14-native-review-corrections/release.txt): **40 PASS**. [Frozen contracts](m0-14-native-review-corrections/contracts.txt): **nine PASS**. [Wire matrix](m0-14-native-review-corrections/wire.txt) and [Go control client](m0-14-native-review-corrections/control-go.txt): PASS.
- [Strict S3/S2 render](m0-14-native-review-corrections/render.txt): **175 resources / 17 pins each**, pinned Kubernetes/Traefik schema validation PASS. [Strict OpenSpec](m0-14-native-review-corrections/openspec.txt): **12/12 PASS**, existing advisories retained. JavaScript/Python syntax and diff checks PASS.

The original archive SHA256 and all **194** member hashes were reverified. Its actual source startup records confirm the expected CRI/container-ID framing and locked image identities for all five sources. Production reader/Kubernetes/release/shared/service/Worker/Envoy source bytes remain unchanged from sealed implementation `8967a88503a02024f7542b260008d4e4d37ca8d3`; existing 389120-byte reader archive `796f1f6267799f88d7cc1cb09f89431a0f2253800a8fd72f00e270ebc767da24` and separately reviewed maintenance provenance are preserved. No component/plugin pin, resource/storage budget, security policy, retention or scrape interval changed.

## Recommendation and remaining work

The corrected source is prepared for independent review of **one fresh native fixture with zero replacements and zero runtime repairs**. Separate explicit authorization remains required. Rebuild the disposable load image containing the previously added localhost control client and regenerate exact clean-head executable/tool preflight before creating nodes. Reuse the same healthy cluster through all original prerequisites, corrected authorization/physical retirement, independent source health, explicit retained restart, real non-admin alternating-filter dashboard/Explore workload and ≥1800 actual accepted sampling seconds. Any failure must keep/close the resource gate, capture diagnostics and clean up.

No new native acceptance, performance/capacity result or Task 5.1 completion is claimed. Task 6.1's 43-scenario matrix/runbooks/handoff remains pending; Task 6.2 stays separately gated. Normal independent reviews, all M0-13 failed/deferred obligations and every operational/merge/publication/install/archive boundary remain intact.
