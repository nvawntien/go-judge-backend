# M0-14 Task6.2 — actual native S2 acceptance

**PASS, 2026-12-12.** This completes the remaining operational task; the seven
accepted offline tasks and their historical successes/failures are unchanged.
No historical failure, unexecuted campaign, production acceptance or archive is
relabeled as passed.

## Running version and retained resources

- Application source: `b8c8d3439a8dde338a2005e8c33c9fc05377a06a`.
- Published run: [48937497333](https://github.com/nvawntien/astracode/actions/runs/48937497333);
  staging desired-state commit: `32db1e88d246d9228d465cb06ef3eabb9b726fb6`.
- Receipt: `sha256:9f805fd7f351afea42d9fec89f6fbd5e89336e186d45f53cb472b08bbc6968ef`.
- All four monitoring Deployments: one Ready replica. Every storage init and
  corresponding approved PodTemplate uses published migration image
  `ghcr.io/nvawntien/astracode/migrate@sha256:9219a40b0c3c54f097f44dc5d1d1ae0b84650804968dd3ffadcee82449e0d546`.
- Retained UUID `f36f0ab0-e026-4351-b15b-b47a1c6b16d0`, full64-bit filesystem ID
  `9319440752041669698`, filesystem size `4143677440` bytes verified. All four
  Bound PVCs were created December9, retain their PV claim bindings and use the
  same verified filesystem with Retain reclaim policy. No storage reset occurred.
- Accepted PR159/166/172/176 corrections remain unchanged. PR186 exact
  `6b0343c4db488a989434e843a5e5818c6f2c6c4d` received ChatGPT PASS/green required
  checks and merged `5794c5c9`. Actual retained native Traefik configuration and
  successful rollout advertise eight HTTP/2 streams per connection; existing
  values and the independent eight-request middleware are preserved.

## Actual logs, metrics and browser

Historical submission7 was absent centrally. One safe fresh submission8 reached
ACCEPTED: AttemptID `6c864950-9923-416e-9470-7d0a02257153`, canonical correlation
`48120a6c-6be2-485e-a4da-a8190cc9d531`. Authenticated Grafana Explore returned the
central App/Judge chain: creation, Outbox broker acknowledgment/publication,
Judge execution, result publication and persisted verdict. No direct Inbox insert
or fabricated business event was used.

All eight Prometheus targets were up. Actual HTTP, gRPC, Judge execution and
persisted-verdict counters were positive. Private Grafana `/grafana/metrics`
returned200 without external redirect and its scrape had `up == 1`; public
`/grafana/metrics` and `/metrics` returned404. Datasources remain ClusterIP-only.

Default Chromium143/Playwright1.57 over actual public HTTPS/HTTP2 completed
**905.049 seconds and478 successful datasource requests** as a non-admin Editor.
System Overview, Judging Overview, time/service filter changes and Explore
correlation/field filters worked. Browser query p95 was159/131/188ms respectively;
no asset rejection occurred. Anonymous datasource query returned401. Native
administrator session revocation denied the existing cookie in606ms and returned
the dashboard to login. No synthetic proxy substituted for browser acceptance.

## Measured resource interval

The overlapping interval was07:14:08.921–07:29:08.988UTC: **900.067 seconds,
37 actual samples**, maximum gap25.191s. All three browser views cover that
interval;460 successful queries overlap it. Thresholds reuse the accepted normal
resource/query budgets, without repeating historical stress/failure campaigns.

| Component | Average CPU cores | Peak working set MiB | Restarts / OOMs |
| --- | ---: | ---: | ---: |
| Alloy | 0.00183 | 42.53 | 0 / 0 |
| VictoriaLogs | 0.00054 | 10.79 | 0 / 0 |
| Prometheus | 0.00323 | 54.46 | 0 / 0 |
| Grafana | 0.01193 | 323.03 | 0 / 0 |

Active/head series peaked at1263 against6000; telemetry high water was392425472
bytes within its4GiB allocation; parent free space stayed at least62636998656 bytes.
Private-query p95 was34.7ms. All eight scrape targets and all six core workloads
stayed Ready throughout; identities/counters were continuous. Actual native route
readback retains8inflight,1MiB request/4MiB response bounds and2s dial/5s header/idle
timeouts. An actual oversized public request returned413.

Operator-private raw samples, browser results/screenshots and the combined
`task6.2-actual-result.json` retain the observations and earlier failed attempts.
Automatic Sync was restored (`develop true false`, pruning disabled); Argo
readback is Synced/Healthy. The finite observation does not impose an operating
window, startup grant or VM shutdown requirement.

## Remaining work outside Task6.2

PR187 is accepted/merged with protected private-backend credentials prepared,
its first publication48946190079 failed the required owning SMTP parent-SIGKILL
test; [Issue107](https://github.com/nvawntien/astracode/issues/107#issuecomment-7647466744)
requests Codex9's correction. A legitimately superseding sourcecd01531e passed
all publication48947257161 checks and updated staging9839ce5c. Private backend
rollout verification is separate; no failed-CI bypass or Notification demo claim.
Codex1/8 retain paused consumer/migration/producer ownership. Gateway/frontend
activation follows actual backend readiness. Production remains manual and
unreleased; S3 remains deferred. Further infrastructure expansion is unnecessary.
