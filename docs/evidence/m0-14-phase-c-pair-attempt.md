# M0-14 — actual pair-only Phase C verification

**PASS — Phase C functional verification complete for independent acceptance.**
This combines A: the accepted five-mode actual evidence at
`ffdbc419eeee9699fab0def1c7c5132c8e99e776`, B: this new actual Prometheus pair,
and C: accepted tag reconciliation plus new independently VERIFIED pair cleanup.
The five modes were **not rebuilt or rerun**. This is not Task 5.1 completion,
Phase D authorization or native resource acceptance.

Executed clean source: `0117fddb05f1fde2bb357d7fc60fc9146899cf45`.
Unchanged maintained driver SHA256:
`880997e0c6fc165061f68314d2fcb1a6b0ccf0d5afc86f3fdee6a54ce0dd7678`.
Pair-plan SHA256:
`68213ecd6692814cb8c6a6136e22f346b5fc953adfcf928e45e6b1b1ec5325f8`.
Prior successful source CI-tested merge:
`19a9953e0a8c8ecf551b0a5f9525d6c2eabc930b`. The exact final evidence head and
its actual hosted tested merge are recorded in draft PR #84/final checkpoint.

## Authorization and host context

The first renewed coordination period expired without the three requested owner
ACKs; its 53 recorded availability checks passed, and no pair was invoked.
The Orchestrator then explicitly withdrew that ACK prerequisite for this focused
functional verification only. Other-agent acknowledgements remain **UNVERIFIED**;
neither guaranteed exclusive occupancy nor exclusive resource measurements are
claimed. The 30-minute native resource window retains its stricter separate gate.

The renewed pre-launch period began at **2026-12-07 13:24:43.469992 UTC**;
the driver acquired the original lock at **13:25:08.287796 UTC**, before its
600-second pre-launch deadline. Clean HEAD, driver, receipt bytes, reviewed plan,
46 bindings, retained artifact/evidence equivalence, both image references and
both immutable image identities passed current checks. Host checks reported no
conflicting processes or reservations, 4,811,063,296 available memory bytes,
321,794,150,400 free disk bytes and 12 CPUs. The driver repeated its own unchanged
host/lock checks. Only the previously allowed idle buildkit container was running.
Sampled runtime checks also found no other guard-classified conflict or current
reservation; these are limited observations, not proof of exclusive occupancy.

See [current prerequisites](m0-14-phase-c-pair-attempt/current-prerequisites.json),
[authorization scope](m0-14-phase-c-pair-attempt/authorization-state.json) and
[runtime host context](m0-14-phase-c-pair-attempt/runtime-host-context.jsonl).
No harness/guard/source change, image mutation, reconciliation repetition,
replacement, repair or retry occurred.

The unchanged committed `execute-pair` CLI was invoked exactly once with the
committed reconciliation receipt
`docs/evidence/m0-14-focused-phase-c/verified-reconciliation.json`, exact SHA256
`def58f00d9515e7b25b5f7a3a9c3a4c172b52943584520977721b1f847b419de`.
The retained immutable current workload image was used directly. Full five-mode
build/execution was not entered (`build_stage_entered=false`, `modes={}`).

## Actual runtime and acceptance

Owner **b6e82575bd3e**, PID **33470**, output
`/var/tmp/m014-pair-cdc2d31d43a2`. Start
**2026-12-07 13:25:08.286225 UTC**, finish **13:28:07.654800 UTC**;
actual duration **179.368588928 seconds**, exit **0**. Cleanup took
**1.0618644229998608 seconds**. Original 600-second total, 560-second work,
ten-second headroom and >=30-second cleanup reserve remained unchanged.

Exactly one Auth source and one locked Prometheus **3.16.0** instance ran on
one private internal bridge, without published ports or Docker volumes.
Actual version revision: `e2e28adeee2c5883d000fc82aca6008cfbf7e96d`.
Prometheus image:
`sha256:e04987641b57704f408e31f6373ba4138ecf27cb4a165d24aabb6c38fddd0f06`.
Read-only focused config SHA256:
`69c973d8e5473392d2ed77593f35d81125880714539be4558858b0a482022897`.
Settings remained 60-second interval, five-second timeout, sample limit 3000,
three-day retention and bounded tmpfs/size retention.

| Actual inspected component | CPU / RAM limit | Identity and safety observations |
| --- | --- | --- |
| Auth fixture | 100m / 128 MiB | Same container/image throughout, restart count 0, OOMKilled false |
| Prometheus | 500m / 512 MiB | Same container/image through final check, restart count 0, OOMKilled false |

Both retained nonroot users, read-only roots, cap-drop ALL, no-new-privileges,
128 PID limits, private networking and bounded two-by-5-MiB container logs.
These are functional identity/limit snapshots, not measured utilization or
native capacity acceptance.

| Phase | Actual target lastScrape (UTC) | Health / up | Actual lastError |
| --- | --- | --- | --- |
| Baseline | `2026-12-07T13:26:06.130558824Z` | up / 1 | empty |
| Rejection | `2026-12-07T13:27:06.130558824Z` | down / 0 | exactly `sample limit exceeded` |
| Recovery | `2026-12-07T13:28:06.130558824Z` | up / 1 | empty |

All three target observations retain exact Auth labels, pool and scrape URL.
Their query receipts include corresponding fresh sample timestamps at fixed
evaluation times; accepted synthetic sample query results are empty in every
phase. Baseline actually observed 19 WAITING_FOR_TARGET responses followed by
192 valid WAITING_FOR_FIRST_SCRAPE responses and one ACCEPTED observation. No
WAITING_FOR_QUERY_VISIBILITY state was observed in this run. This is new actual
startup evidence; it does not establish the cause of the older failed attempt.

Baseline verified actual valid zero-extra-sample source exposition and the
original Auth/Prometheus identities before any oversized control. The control
readback then confirmed **3100** at **13:26:06.838325 UTC**. Its source probe
returned health/metrics HTTP **200**, valid decoded/parsed exposition, required
families/identity and **3100 unique slots / 3100 synthetic samples**. The fresh
failure cause above therefore comes from sample-limit rejection, with a healthy
original source, rather than an unrelated transport or exposition failure.

After rejection, reset control confirmed **0** at **13:27:06.437759 UTC**.
Reset and recovered probes verified valid HTTP 200 exposition with zero extra
samples. Recovery was a later fresh successful scrape, with unchanged source
and Prometheus identity. Original actual results, probes, controls and queries
are in [result.json](m0-14-phase-c-pair-attempt/result.json) and
[the compact summary](m0-14-phase-c-pair-attempt/summary.json).

## Independent cleanup and retained references

The owner completed its scoped cleanup and released the original measurement
lock. A separate process then invoked the unchanged maintained
`inspect-cleanup` command. Its receipt is **VERIFIED** at
**2026-12-07 13:28:17.211413 UTC**: owner exited; both planned and returned container
identities absent; owned network/name/ID/labels absent; no owned volumes or
published ports; image references preserved; measurement lock independently
reacquired/released. See
[independent cleanup](m0-14-phase-c-pair-attempt/independent-cleanup.json).

- Restored shared fixture tag remains
  `sha256:8676a2b64b314f07ce480f073cb5f94e3fd13f9b1ea9b3858896f35ad64836de`.
- Approved inactive preservation reference
  `offline.invalid/astracode/observability-load:m014-reconcile-5c7fed30b601`
  remains `sha256:8d2f3a298db3f8e0a42fd717a5c867e0acb3010a9b78e5367dcbca78d03bba2b`.
  It was not removed; release still needs separate authorization.

## Evidence integrity and remaining gates

All **758 original output files**, including **57 process receipts** and
**685 HTTP receipts**, are preserved alongside the console, exact executed
driver/plan/bindings/config, original source/Prometheus diagnostics, host context
and independent cleanup. The artifact index hashes every retained file except
itself. The original accepted five-mode evidence, prior failed runtime/cleanup,
R03–R07 history and accepted reconciliation receipts remain byte-identical.
Reader/release artifacts, production behavior, dashboards, pins and budgets are
unchanged. Evidence-only validation and exact-head CI are separately recorded;
no Phase B or five-mode repetition is substituted for this real verification.

[Validation receipt](m0-14-phase-c-pair-attempt/validation.json): strict OpenSpec
**14/14**, JSON/JSONL/AST, all actual process deadlines and phase assertions,
46 bindings, frozen source hashes, 93 unchanged executable inputs, 42 sealed
reader source inputs/50-file package and maintenance hashes, all historical
artifact indexes and diff checks PASS. The package indexes **771 files plus the
index itself**; every indexed file is committed. Original check outputs and exit
statuses are in its `checks/` directory. Final exact-head hosted CI is reported
in draft PR #84 separately from functional runtime acceptance.

Phase C functional verification is ready for independent acceptance using
accepted historical A + actual B + verified C. Progress remains **5/8**;
Task 5.1 OPEN, 6.1 PENDING, 6.2 separately gated. Accepted native resource duration
and samples remain **0/0**. Phase D native unique-reference propagation,
Kubernetes/lifecycle/security/storage acceptance and the 30-minute resource
window need their separate authorizations and stricter host coordination.
All M0-13/S2-FU-01–09 obligations and M1-13 Task 2.6's withheld disposition remain.
No Phase D, full native fixture, Azure, protected merge, publication, installation,
deployment, pipeline flag change or archive was performed.
