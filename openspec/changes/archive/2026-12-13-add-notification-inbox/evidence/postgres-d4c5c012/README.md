# Inbox owning PostgreSQL acceptance at d4c5c012

One actual invocation executed source `d4c5c012e63f9db9aaed6d3b8885d6035270ba1c` under the [explicit one-run shared-host exception](https://github.com/nvawntien/astracode/pull/99#issuecomment-7521352537). Standing contributor-machine authority alone was not used for this host.

```sh
NOTIFICATION_FIXTURE_ALLOW=1 \
NOTIFICATION_RESOURCE_AUTH_REF=https://github.com/nvawntien/astracode/pull/99#issuecomment-7521352537 \
GOTOOLCHAIN=go1.25.8 GOMAXPROCS=2 GOFLAGS=-p=1 \
make test-notification-db SLICE=inbox
```

Actual result: **PASS**, both exact registered groups and all16 subtests, no skips. [Snapshot output](TestInboxSnapshotConsistency.log) covers missing-recipient read-only behavior, pagination/ties/digest/int64 and four concurrent list/count insert/read snapshots. [Read output](TestReadRetryAfterMutation.log) covers first/repeated/concurrent reads, intervening inserts/reads, actual server blocking graph/latest committed read_at/count/version, lock-wait cancellation, rollback and deterministic lost-commit-reply recovery. The compiled tests use the existing race instrumentation; no other test group was invoked.

[Original supervisor receipt](receipt.json): started2026-12-08T15:13:04.593919Z, finished15:13:16.392117Z,11.798272seconds including cleanup; authorized total300seconds with30second cleanup reserve. Observed one local PostgreSQL15.6 container,1CPU/512MiB (memory+swap cap512MiB),128pids,64MiB shm,tmpfs-only data and loopback endpoint. Frozen Goose00001/00002 applied; schema2/catalog verified without down/reapply or candidate DDL. Exact image/source/artifact hashes and all stage durations are retained in the original receipt.

[Preflight](preflight.json) independently checked clean exact source/published hashes, capacity, no conflicting workloads and available PostgreSQL/M0-14 locks. [Independent post-run cleanup](independent-cleanup.json) confirmed exact-name container absence, no running Docker containers and reacquisition/release of both shared locks after the supervisor returned. The [whole-window summary](window-summary.json) measures69.863904seconds from the recorded preflight through independent cleanup,37.961557seconds from supervisor start through independent cleanup; both are below300seconds. No retry occurred; the one-invocation authorization is consumed. No broader shared-host release is inferred.

No store, backend assertion, frozen Actor/InboxStore/REST/schema or migration changed to obtain PASS. These are actual Inbox SQL results, not Foundation, mock or skipped acceptance. A04/UI/live detail/public integration, broader verification and independent full Gate2 remain separate criteria.
