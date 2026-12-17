# M0-14 — conditional reconciliation completed; pair withheld on host prerequisite

**Tag reconciliation VERIFIED. Pair NOT STARTED. Phase C remains incomplete.**
The owner accepted R06/R07 at exact source
`d28263873e00cd6137db2768ddb83e7ff513209e`, driver SHA256
`880997e0c6fc165061f68314d2fcb1a6b0ccf0d5afc86f3fdee6a54ce0dd7678`,
whose successful CI-tested merge was
`5fc83437a6e5ee41a8c956a0ef613188df1597e2`. The combined authorization allowed
one <=120-second reconciliation followed conditionally by one <=600-second
pair-only execution, with an explicit stop on any mandatory failure.

## Verified reconciliation

The unchanged approved source, driver, 46 bindings and reviewed plan identities
were verified against a clean working tree. Current host activity, reservation
files, memory/disk/CPU and original measurement lock were checked before the
operation and again under its exclusive lock. No conflicting process or current
reservation was present for reconciliation. The only running unrelated container
was the already allowed idle M0-13 buildkit instance.

The operational executor followed the exact committed
`docs/evidence/m0-14-r06-r07/tag-reconciliation-plan.json` (SHA256
`a61f72c81eb90e960204f0f986186677b5e33a33aa87922cdd8c2d491e5f8aba`).
It kept the 80-second work deadline, ten-second headroom and >=30-second reserve
inside the 120-second total bound. Exact two mutation commands, original exits,
stdout/stderr, individual deadlines, image inspections, host observations and
lock timestamps are preserved in
[the owner receipt](m0-14-focused-phase-c/reconciliation-owner.json).

Before mutation, the exact historical archive at
`/var/tmp/m014-final-0a3ca44/tools/load-fixture.tar` was rehashed and resolved with
the reusable OCI verifier. Archive SHA256 is
`9587ae012a663056ab50a8c5ffcf9613236e5e2f94719e322fb2246feb944d07`;
its only loadable reference is the approved shared fixture tag. Its older
executable is a restoration input only, not current workload acceptance.

The executor verified the current immutable image and shared tag, and definitive
absence of the approved preservation reference. It then tagged the current image
once, verified preservation, and loaded the exact historical archive once.
Both approved mutation commands exited 0. There was no other image mutation,
deletion, rebuild, retry, rollback or container execution.

| Reference | Independently verified exact image identity |
| --- | --- |
| `offline.invalid/astracode/observability-load:fixture` | `sha256:8676a2b64b314f07ce480f073cb5f94e3fd13f9b1ea9b3858896f35ad64836de` |
| `offline.invalid/astracode/observability-load:m014-reconcile-5c7fed30b601` | `sha256:8d2f3a298db3f8e0a42fd717a5c867e0acb3010a9b78e5367dcbca78d03bba2b` |

Both immutable image identities also remain available. The inactive preservation
reference remains deliberately retained until separately authorized release.

Mutation owner PID 1616990 started at **2026-12-06 15:57:48.496385 UTC** and
finished at **15:57:49.863892 UTC**, actual owner duration **1.3676982820034027s**.
The separate read-only inspection process verified the owner had exited, exact
archive/graph/aliases, both references, both immutable images, actual original
mutation exits and independent measurement-lock reacquisition/release. It
completed at **15:57:59.855291 UTC**, **11.359095118001278s** from the operation's
start, within the approved bound and reserve.

The new [operational receipt](m0-14-focused-phase-c/verified-reconciliation.json)
is `VERIFIED_RECONCILIATION`, `independent_verification: true`. Its exact bytes
are preserved, SHA256
`def58f00d9515e7b25b5f7a3a9c3a4c172b52943584520977721b1f847b419de`.
Actual original path:
`/var/tmp/m014-tag-reconcile-21f02c4a26d3/verified-reconciliation.json`.
The independent receipt was generated from fresh inspections and command exits,
not by editing the NOT_EXECUTED template. Both operational script sources are
retained beside the receipts for audit; no maintained harness source changed.

## Failed pre-pair prerequisite; no execution

The separate required host check before invoking the pair-only driver reported
`make` PID **1617608** and `go` PID **1617610** in the unchanged host guard's
conflict inventory. No current reservation file was reported; available memory
was 3,429,449,728 bytes, disk 322,412,580,864 bytes, with 12 CPUs. The no-conflicts
assertion failed with exit 1 before the rest of that precheck or the maintained
`execute-pair` CLI could run. See
[the denial receipt](m0-14-focused-phase-c/pre-pair-host-denial.json).

No workload was interrupted. No assertion, conflict policy, resource minimum,
timeout or verifier was changed. No automatic wait/retry or replacement was
performed. A later, diagnostic-only observation at **15:58:59.501623 UTC** found
both PIDs absent, the lock independently reacquirable/released, and the planned
pair output directory absent. This later absence does not turn the failed
precondition into a pass or resume the stopped operation. The processes' owner,
purpose and precise lifetime were not established.

Consequently there are **zero pair CLI invocations, zero pair containers or
networks, no new Prometheus baseline/rejection/recovery, no new scrape timestamps
or errors, and no pair duration/restart/OOM observations**. Independent pair
cleanup is not applicable because there was no pair owner or created output;
this is not a VERIFIED pair-cleanup claim. The reconciliation lock is released.

## Evidence scope and next gate

A: the five actual modes at source
`ffdbc419eeee9699fab0def1c7c5132c8e99e776` remain accepted for exact unchanged-input
reuse under the approved equivalence assessment. They were not rebuilt or rerun.
C: the original tag reconciliation is now independently verified. B: the new
actual Prometheus pair and its independent cleanup are still missing. Phase C
cannot be reported complete for independent acceptance.

The previous failed Phase C and its INCOMPLETE_TAG_NOT_RESTORED historical receipt
remain unchanged; this is a separate successful reconciliation, not a rewritten
historical PASS. Production/dashboard/metrics/security/pins/budgets, executable
inputs, reader package and maintenance artifacts remain unchanged. Evidence-only
checks and exact final hosted CI are recorded in this checkpoint/PR; the approved
61-test hosted composition and 119-test local suite are reused, not presented as
new executions in this session.

[Evidence validation](m0-14-focused-phase-c/validation.json) passed strict OpenSpec
14/14, JSON/AST, all 46 source bindings, 93 unchanged executable inputs, 42 sealed
reader source inputs/50-file reader package and maintenance hashes, all historical
artifact indexes, exact two mutation exits and diff checks. Original outputs and
exit statuses are retained in the adjacent `checks/` directory. A final read-only
inspection also confirms both references and both immutable images remain
unchanged and the lock independently reacquirable/released.

Progress remains **5/8**; Task 5.1 OPEN, 6.1 PENDING, 6.2 separately gated;
accepted native resource duration/samples **0/0**. Native unique-reference
propagation still needs Phase D preparation. M1-13 Task 2.6 remains withheld.
All M0-13 and S2-FU-01–09 obligations remain intact. No Phase D, Kubernetes/native
fixture, 30-minute window, Azure, protected merge, publication, installation,
deployment, flag change or archive occurred. Resume instructions are needed after
this actual prerequisite failure; there is no automatic pair execution.
