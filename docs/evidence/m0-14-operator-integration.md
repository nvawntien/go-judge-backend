# M0-14 accepted operator integration — paused native acceptance

Progress is **5/8**. Task 5.1 remains open, Task 6.1 has not begun and Task 6.2 remains unchecked. This checkpoint integrates the independently accepted amendment and preserves one fresh native fixture's results, including its failed assertion. It is not resource acceptance, Gate 2, a release or S2 evidence. Earlier evidence and Gate 1 records are unchanged.

The owner supplied **ACCEPT WITH REQUIRED REGRESSIONS** at reviewed head `5b6d49e4b4b9f591954fb6dee2c94fa0dc397036` and authorized offline integration. Actual hosted readback reconfirmed 19 successes and three intentional skips (`reviewed-hosted-ci.json`). Before mutation, the clean branch/head, candidate SHA256 `03927fdbfc969c060fd5f25bd0e0dd0169c687fca23fd7abf96223ac55c23a3a`, all three base-file hashes, applicability and all three resulting hashes were verified. The original candidate/manifest remain historical evidence.

## Integrated changes

The three production files exactly match the accepted candidate. The operator middleware alone omits `trustForwardHeader`, retains the certificate-only whitelist, regenerates metadata, and strips inbound evidence before PassTLSClientCert. It limits leaf-first chains to four distinct nonempty entries, excludes Live/upgrades in the matcher, uses operator-only HTTP/1.1 ALPN, eight in-flight requests before authorization, 4096-byte auth responses and unchanged 1 MiB/4 MiB request/response bounds. The shared listener has a socket backlog of 32, not a thread limit. Tester/smoke decision logic is unchanged; concurrent regression evidence is still required.

Both testing/staging overlays previously replaced the complete matcher with Host alone. They now retain every exclusion. Native substitution changes only the Host token and source allowlist. Strict rendering and native Kubernetes readback confirm the final spec, including omitted trust property, exact middleware order, TLSOption and matcher. Production regressions import production files directly; the obsolete patch-materializing helper/tests were removed. Editor is the minimum previously tested ordinary OSS role for Explore; it can modify dashboards and is **not read-only**. Protected provisioning/private backend restrictions remain required. The integrated browser rerun was not reached.

## One fresh disposable fixture

The fixture used the corrected outer startup barrier, existing pinned node/tool images and two private cgroup namespaces. No global controls changed. A first command was rejected before creating any resource because its image argument had an extra character; the corrected invocation created exactly one App/Judge pair. The original rejection is preserved under `preflight/`.

Locally exported OCI images needed canonical aliases for containerd's generated import names. Initial `CreateContainerError` Pod/event snapshots are preserved. Adding aliases on the same nodes resolved those setup errors before the existing readiness deadline, without changing digests or creating another cluster. The harness now prepares those aliases before admitting Pods. All four monitoring Deployments then became Ready. Both effective kubelet API configurations are **5Mi / two files**. The four-image lock and derived Grafana manifest are unchanged. Full signed plugin files were retained; no resource budget changed.

| Native observation | Actual result / evidence |
|---|---|
| Private roots/stable delegation | PASS, App/Judge outer JSONL and runtime identities |
| Immutable Alloy replacement | PASS, generation 2, actual new Pod/config digest, 9.228 s; `alloy-update/result.json` |
| App and Judge actual Grafana rows | PASS; expected Line, event/correlation/submission/attempt fields, timestamp within 1 ms, exact environment/service streams, sentinel exclusion and anonymous query 401 |
| RBAC/admission/network | 32 PASS; `security-console.txt` |
| Integrated ingress API readback | PASS, all expected specs after Host/source substitution; `operator/production-ingress-readback.json` |
| Operator protocol/session | 24 checks PASS before the App-epoch assertion; `operator-denials/denials-result.json` |
| Regenerated metadata at real host authorizer | PASS: actual HTTPS Host, GET, `/api/user?fixture_metadata=1`, real source address and observed Traefik peer; forged supplied metadata did not survive |
| Certificate boundary | Actual pinned TLS/middleware tests passed duplicate/case-variant forged fields, empty/malformed/oversized supplied evidence stripping, four-entry TLS chain and rejection of unrostered leaf with rostered nonleaf. Parser framing failures are separately unit tested. TLS validates chains; the fingerprint parser is not an independent X.509 validator. |
| Revocation / stale release / authority outage | Observed 1.867 s / 0.014 s / 2.908 s. Outage total includes the one-second RPC timeout; no cached grant was extended by the failed call. |
| Dedicated host firewall | 23 recorded checks; both roles denied direct management/API and wrong-original-Service paths while exact API Service post-DNAT reached 401. App direct authorizer got 403. Judge direct authorizer was network-denied, which the new helper incorrectly expected to return HTTP 403. The helper stopped; the complete matrix is **not passed**. |
| Native stale App epoch | **FAILED assertion**, described below. Judge epoch, already-admitted requests, remaining closure and shared-listener/browser regressions were not reached. |
| Cleanup | PASS: exact owned containers/network/cgroup scopes/loops absent; private work image/credentials removed; `cleanup.json` |

The producers call production logging/metrics helpers but are synthetic source Pods, not real application flows. Journal/RPC/lease and current CRI/config/storage/Traefik enforcement are real. Prior verified core state, operation/session approval and initial boot epochs are explicit synthetic offline prerequisites. Judge epoch transport is a readback from the disposable Judge file, not an Azure boot or production observer claim.

## Stop condition and unresolved cause

After the authority-outage check, the test changed the actual App `/run/astracode/epoch` file from `synthetic-app-epoch` to `synthetic-app-epoch-changed`. The helper did not observe its expected HTTP 403 before its **three-second assertion deadline** expired. It did not retain an ordered status/timestamp history, so the evidence does not prove that every intervening request returned 200. This three-second value is a fixture assertion, not a newly approved production acceptance budget. The later retained journal snapshot has `phase=draining`; it does not establish the exact transition time or resolve the assertion failure. The helper did not reach its epoch restoration/new synthetic operation steps.

The root observer recorded `FileNotFoundError` and the permit process recorded `RecoveryRequired: invalid permit scope` after the change. No traceback/failing path or request-status timeline was captured, so this evidence cannot attribute causality to a particular CRI/mount race, the production journal/cache, or cgroups. Earlier historical cgroup causality remains unresolved. A real VM reboot was not performed.

Per the owner's native-failure stop instruction and the Apply skill's error/blocker pause rule, no cluster was recreated, no later browser/lifecycle/collector test ran, and resource prerequisites stayed closed. The owner process ended with `Native prerequisites failed; resource measurement not started`. Investigate observation ordering, timing and the assertion's contractual bound before any separately authorized native continuation. Preserve all grants, admission and storage checks; do not widen thresholds to obtain a pass.

## Resource and downstream status

| Required measurement | Result |
|---|---|
| At least 30-minute accepted window | **NOT STARTED — 0 accepted seconds** |
| CPU, peak working set/RSS, throttling, restart/OOM/eviction | Not measured for acceptance |
| Series/ingestion/API tail overhead and latency distribution | Not measured for acceptance |
| Filesystem high-water, WAL/head/compaction, rotation overshoot and parent reserve | Not measured for acceptance |
| Full signed plugin footprint | Preserved; no new accepted capacity observation |

Approved budgets/thresholds remain unchanged: requests 350m/576 MiB, limits 2 CPU/1920 MiB, 4 GiB retained filesystem, parent reserve at least 8 GiB, three-day retention, 60-second scrape/dashboard refresh, 6000-series ceiling and 3000 samples/target; component peak working set at most 80% of limit, no OOM/eviction/restart, average CPU below limit, no sustained readiness-affecting throttling, combined filesystem below 80% and query p95 at most 5 s.

Collector reconnect/rotation/backpressure loss/replay, sample-limit/freshness, full native lifecycle/v1 rollback/operator retirement/storage coordination/core readiness and drain independence remain open. Earlier valid offline storage/rollback and admission-retirement evidence is retained within its scope. Task 6.1's final 43-scenario matrix, documentation/runbooks and independent Gate 2 handoff have not been represented as complete. No M0-13 failed/deferred obligation or owner-only review exception transfers.

## Verification and artifact handoff

Baseline `make test-quick`, full `make test`, lifecycle 84 tests (six root-only skips separately passed in the pinned container), release 40, fixture regressions 12, strict S2/S3 schema checks (175 objects and 17 pinned images each), strict OpenSpec 12/12 and diff checks passed. Individual outputs are adjacent to this record. Native assertions above remain failed/partial regardless of these green checks.

The newly sealed source/package/configuration identities and refreshed maintenance applicability are recorded in `artifacts.json` and adjacent manifests. They supersede the earlier sealed package for this source; no package was installed on S2. Protected main remains a separately reviewed maintenance handoff, followed by independent Gate 2/implementation merge, canonical publication, authorized reader installation, exact deployment and Task 6.2. All operational enablement stays closed.


Sealed code source: `4c069f6e35de1e85f754a986e8d2a71dc1059b8a`. The new archive is 378880 bytes, SHA256 `d4b0183efc75507defcebd78c2cc365e453c3579c01b6785a366615aa23ff2b6`, committed as `host-readers.tar` with every-file manifest. Proposed main installer root mirrors verify 66 App / 21 Judge destinations and both release formats. Six interruption/quiescence/tamper/idempotency tests pass separately. The refreshed maintenance patch SHA256 is `9a437f4cf5a945dcf932bae63ecb67cfcb18120591ccdad2378d27161889d108` against current main `b58ebf414dcf399957d6abd69062488ea418393b`. Its ten resulting files are byte-identical to the prior candidate; only a/b path prefixes and blank context whitespace were normalized. Clean-main applicability and 32 tests pass. No maintenance PR was created or merged. S2/S3 source-bound render/configuration identities are in `configuration-identities.json`. Subsequent checkpoint commits contain evidence/progress metadata only, so the sealed source is explicit rather than relabeled as a later commit.
