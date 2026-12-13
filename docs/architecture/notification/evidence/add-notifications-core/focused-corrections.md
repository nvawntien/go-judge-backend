# Foundation Gate 2 focused corrections — R09–R11

Independent review **REQUEST CHANGES** at `83bea89e4ce665e4c3da39a97599ce6cb419320d`, supplied by the Orchestrator.
This authorizes focused corrections only, not Gate2 approval, other child Apply or a new resource window.
Base develop remains `0855e6bb8cf66af1484294952048c0170c427dc7`; frozen REST r1, 14 event types/six cohorts,
Accepted ADRs, eight-child topology and all43 non-Foundation tasks are unchanged. F-READY remains unpublished.

## R09 — Corrective schema and new owning SQL acceptance passed

[Goose00002](../../../../../services/notification/migrations/00002_enforce_authoritative_bindings.sql) adds NULL-safe
CASE/IS TRUE grant/launch checks, authoritative composite grant/outcome/deadline identities, winning in-app effect
binding and exact fact/alias/channel/recipient target validation with deferred reverse rechecks. Runtime version2.
Original00001 is byte-identical (`e8129b378aadc48d6f7e960ad646d4e5526033ea14884967b167941337d0ea4a`).
No protocol/ADR change. [Prepared SQL reproductions/cases](sql-reproductions.md) include valid no-grant states,
NULL-bearing negatives, wrong grants/revisions/channels/targets and valid deferred transaction orderings.

The historical [SQL receipt](owning-sql.json), original source and [raw logs/measurement audit](historical-sql-1d3f883/README.md)
remain unchanged evidence for source `1d3f8835b0936c28ca100489fd1b678a68f7d393`. They do **not** accept changed bytes.
The newly authorized run passed at df327d26828dee69b9206d44ab3bd3ea1ae5343c; see
[corrected owning SQL receipt](owning-sql-corrected.json). Ordinary SQL skips are not PASS.

## R10 — Self-owned packaging prepared; shared delivery extension blocked

[Bounded staging extension](../../delivery/README.md) identifies the exact necessary release/platform approval:
Notification image in immutable release inventories/protected checks, fourth managed owner/catalog/migration path,
strict managed runtime-role verification, existing writer-fenced migration-before-start/launch guards, staging-only
workload/secret/network configuration, Notification-specific smoke/rollback evidence. Current six images cannot
verify it. No shared release/infra/CI configuration is changed. No unmanaged alternative deployment path.

The self-owned Dockerfile pins Go1.25.8 base identity; scratch/nonroot packaging, trust store and read-only
health/schema exec probe are prepared. Offline repeated binaries match. OCI image build, shared wiring and real
staged no-effects acceptance are **not executed**. Platform/release extension authorization is required before
implementing the affected shared contract. Normal Foundation staging/archive/F-READY obligations remain intact.

## R11 — Supervisor hardened; measured local run passed

Every supported entrypoint uses one five-minute supervisor including preflight and reserved30s cleanup.
Inherited enrollment/state is rejected; generic dispatcher requires exclusive Notification selection before any
engine/build operation. Name/owner/source intent is fsync'd before create/start; one local 1CPU/512MiB/tmpfs-only
container is inspected, never auto-retried. Cleanup result is independent from test outcome, using owned identity
and separately verified absence. Uncertain create/absence is not fabricated proof. New receipts include actual
UTC/monotonic duration, observed resources, image/source/identity, test and cleanup outcomes, even on failure.
SIGKILL/host/daemon failure can prevent cleanup; retained intent enables explicit owner recovery, not auto-retry.
Twelve fake-runner tests start no container. Original logs lack whole-window elapsed/resource inspection; no
measurements were reconstructed. The fresh authorized run passed in14.813992s, with observed1CPU/512MiB/tmpfs configuration and independently
verified removal. Both one-run authorizations are now consumed; no further automatic run is permitted.

## Verification executed on the correction tree

| Command | Actual result |
|---|---|
| `GOTOOLCHAIN=go1.25.8 NOTIFICATION_CHECK_VENV=/tmp/m110-r07-final-venv make test-quick` | PASS |
| Same environment `make test` | PASS: module test/vet/race,627 website tests/build,Compose,OpenSpec. Final full rerun includes all71 validator tests |
| `GOTOOLCHAIN=go1.25.8 go test -race ./services/notification/...` | PASS; owning SQL cases SKIPPED without resource enrollment |
| `GOTOOLCHAIN=go1.25.8 make test-notification-unit SLICE=inbox` (also moderation/realtime) | All three PASS |
| `NOTIFICATION_CHECK_VENV=/tmp/m110-r07-final-venv make test-notification-contracts` | Locked API40 examples/14 cases;71 validator tests (including12 supervisor and official archive repository cases), native descriptor/codegen checks,206 event tests + archive1/1 PASS |
| `/tmp/m110-r07-final-venv/bin/python scripts/notification/check-packaging.py` | PASS static package/candidate checks and repeated CGO0 linux/amd64 server/probe binary equality; no OCI build |
| `/tmp/m110-foundation-tools/goose -dir services/notification/migrations validate` | PASS annotation validation only; not SQL execution |
| `openspec validate --all --strict` | 21/21 PASS |
| `bash -n scripts/test-postgres-integration.sh scripts/test-notification-postgres.sh`; Python compilation; `git diff --check` | PASS |
| Permanent validator Markdown links/heading anchors, accepted artifact hashes and task/dependency accounting | PASS; includes archived Foundation path simulation |

Initial isolated archive test caught a new active-Foundation documentation link; relocating the proposed delivery
packet to permanent documentation fixed it. No active change was archived. Existing Next img/hook/unused notices,
OpenSpec scalar/long-requirement notices and local Node25 versus CI22 remain non-failing. Exact pushed-source CI
is verified in the PR discussion; no self-referential SHA or invented hosted receipt is committed here.

## Acceptance accounting and next gates

F01/F03/F05/F06 remain accepted; F02/F04/F07 reaccepted against the fresh SQL receipt, **7/9**.
F08/F09 remain pending focused shared delivery-path review/implementation. Original task evidence retained in task
history. A scoped REQUEST_CHANGES transition records actual review authority, not independent Gate2 approval.
New owning SQL success reaccepts F02/F04/F07; reviewed shared delivery wiring remains a prerequisite for F08/F09.
Request focused independent Gate2 re-review of R09/R11 corrections and the exact R10 platform dependency,
not approval of unexecuted staging. No merge/archive/deployment/activation or non-Foundation implementation occurred.

## New bounded resource authorization

After reviewing the concrete correction scope, the Orchestrator answered **“Authorize one bounded local run”**
to the new Notification-only fixture request: one container,1CPU,512MiB,five minutes including cleanup,
temporary database/roles,tmpfs,no host volume/remote DB/Azure and no automatic retry. This is actual user
instruction, not fabricated owner/GitHub review. Commit the source before running; record that source and
actual independent test/cleanup measurements separately. This grants exactly one new run, not recurring CI use.
Execution/result is not inferred from this authorization. The old run and missing measurements remain historical.

## Actual newly authorized result

Source `df327d26828dee69b9206d44ab3bd3ea1ae5343c`; start2026-12-06T16:53:45.318643Z,
finish2026-12-06T16:54:00.132556Z, monotonic total14.813992s including cleanup (<300s).
[Full receipt](owning-sql-corrected.json) preserves source file hashes, observed NanoCpus1000000000,
Memory/MemorySwap536870912, tmpfs268435456/no binds,128pids/64MiBshm, exact image and named owner identity.
All four real suites PASS, including the NULL/identity/effect negatives and valid states; Goose up/down/reapply
and11-table catalog PASS. Removal and independent absence verification PASS regardless of test result.
No retry or second new fixture was started. Sanitized original test logs are stored losslessly in the receipt.
The old historical logs/receipt remain unchanged; the new result is not proof of staging or downstream features.

The Orchestrator explicitly selected R10 **Review this dependency first**. Shared delivery wiring remains
unauthorized pending focused independent scope review; the detailed delivery packet is part of draftPR95.

## Resume authority and source extension

The Orchestrator subsequently supplied independent R09/R11 PASS and R10 bounded scope PASS at b058120,
and explicitly authorized R10 source implementation under F08/F09. This supersedes the earlier pending-scope
disposition without rewriting its historical review. The old two PostgreSQL windows remain consumed; no
new SQL fixture is authorized. Unchanged schema2 constraint bytes retain their actual receipt; new managed
role/TLS and framework behavior require their own runtime proof, not inference from that historical run.

The Orchestrator approved limited DEV-READY; the committed approval-containing baseline ba3a36e has actual
21-success/3-skip CI and the helper verifies ancestry/pins/CI. Member Gate1/Apply and no premature lifecycle
progress remain enforced. R10 does not change frozen schema2/REST r1/shared interfaces.

At the Orchestrator's request, no local build/test/fixture was started from READY13:12:12 UTC through
13:22:12 UTC on2026-12-07, reserving that window for M0-14. Read/edit only; no conflicting task remained.

## R10 new resource authorization

The Orchestrator explicitly authorized exactly one new local run with SLICE=managed, using the existing
resource supervisor: one container,1vCPU,512MiB,five minutes including cleanup,tmpfs-only temporary owning
data/roles,no persistent host DB volume,remote DB,Azure or deployment,no retry/limit increase. Commit and
record source/hashes before execution; verify host capacity and coordinate other workstreams first.
Run only the new managed-role/grant/privilege-isolation cases; do not rerun R09 suites. Preserve diagnostics
and request separate authorization if it fails. The earlier two SQL receipts remain historical and unchanged.
Execution and result are not inferred from this authorization. DEV-READY handoff proceeds independently.

## R10 managed run1 — failed, cleaned, no retry

Actual source a9a5ab7351f4deed1c694c699c80d81974655ed9 failed the valid-grants case in25.124661s.
Observed1CPU/512MiB/tmpfs; removal and independent absence verification passed. Full preflight, artifact hashes,
measurements and exact sanitized diagnostics are preserved in managed-sql-run-1.json. Negative cases are not
counted as acceptance because the positive case failed. No retry was started; this authorization is consumed.

Offline PostgreSQL15 source inspection found that aclexplode calls check_acl, which rejects non-one-dimensional
ACL arrays. The new query incorrectly replaced absent column ACLs with '{}'::aclitem[], a zero-dimensional
array. The correction leaves NULL column ACLs to the strict set-returning function and uses the documented
lowercase 's' sequence ACL-default code. The first run's wrapper suppressed the underlying SQLSTATE, so no
missing engine diagnostic is reconstructed. The corrected live test now distinguishes unavailable SQL
evidence from a genuine denial and refuses to count such errors as negative acceptance. New actual SQL
verification remains pending a separately authorized run. No existing role privilege check is weakened.

References: https://github.com/postgres/postgres/blob/REL_15_STABLE/src/backend/utils/adt/acl.c
and https://www.postgresql.org/docs/15/functions-info.html . pglast8.9 parser validation passed but does
not establish PostgreSQL15 execution or role correctness. DEV-READY remains unaffected at ba3a36e.

## R10 corrected managed run2 and application image — actual results

After the separately supplied **“Authorize one corrected managed-role run”** instruction, the new run used
committed source `44923851af385232a2c67440828286413dcae732`. It passed the valid grants case and eleven
negative cases. Start2026-12-07T14:04:15.897172Z; finish14:04:27.293084Z; total11.395983s including cleanup.
[Run2 receipt](managed-sql-run-2.json) preserves preflight host capacity, exact source/artifact hashes, raw
sanitized diagnostics, observed one1CPU/512MiB/tmpfs/no-binds configuration and independently verified removal.
The first failure is preserved; neither run was automatically retried. No unused SQL authorization remains.
This establishes local role/grant SQL behavior at that source, not managed TLS/login, secrets, writer fencing,
or complete migration-image operation. Historical R09/R11 evidence is unchanged and their suites were not rerun.

[Application OCI evidence](notification-image.json) records two exact-source exports at4492385 with manifest
`sha256:11486fe6b77d80bf854bc6964aed9bbcf34aecdc05097b4e142a4cd21f12da88`, matching config/layers, nonroot
amd64 executables, pinned build inputs and trust store. Build2 disabled layer cache while retaining compiler/
dependency cache mounts. Builder cleanup was independently checked. No image execution/publication; no
PostgreSQL-backed migration-image build, managed provisioning or staging acceptance.

At4492385, final Go1.25.8 `make test-quick` and `make test` passed (module/vet/race,627 website tests/build,
Compose and21/21 strict OpenSpec). All three contributor probes passed. Locked contract checks passed:
40 API examples/14 cases, native syntax/approved temporary generation,206 event tests+archive1/1 and76
lifecycle/repository/fixture tests. Release38, host/lifecycle76, platform-host11 and strict S2/S3 renders passed.
Logs were retained under `/tmp/m110-r10-{quick,full,go,release-tests,host,platform-host,render}.log`.
These are executed source-checkpoint results, not a claim that later untested edits passed locally.

Normal authenticated HTTPS push succeeded after actual CLI OAuth refresh. Exact4492385 hosted checks:
**22 successful, three intentional skips**, including Notification module/contracts/image and strict OpenSpec.
[CI](https://github.com/nvawntien/astracode/actions/runs/47838668920),
[OpenSpec](https://github.com/nvawntien/astracode/actions/runs/47838668954).
No workflow protection or branch protection was changed.

## Subsequent least-privilege guard and current hold

Source inspection identified an additional managed-only role risk: exact membership with WITH ADMIN OPTION
could let the runtime login delegate notification_runtime. Startup verification and Notification-only role
adoption now reject that flag; a matching negative SQL case is added. Existing three-owner adoption behavior,
local fixture behavior and frozen member-facing schema2/REST r1/interfaces remain unchanged. **The new case
and changed SQL query are pending actual SQL acceptance**;4492385's receipt and application-image equality
are not reused as proof of these changed bytes. No new run is authorized or started.

The Orchestrator subsequently reserved an exclusive local host window of up to3h15 for M0-14, ending only
on release. READY: no conflicting M1-10 build/test/fixture remains; no measurement lock is held. Only source,
documentation, ordinary Git and hosted CI work continues. No local test/build/fixture starts during this hold.
F08/F09 remain unchecked; Foundation remains7/9, independent Gate2 pending, F-READY unpublished.

Fresh committed-ref coordination: develop0855e6b; PR84 at7f3bcd45725e997172dafa9befbe74338f9e4ad6,
PR89 at3ce3892b413344bd6d76ca0122c281afe1d70165, PR92 at9f0fc34a9916c05b273f90f3a3abc5869049550e.
Shared-scope comments were posted; no owner acknowledgement is fabricated. PR92's overlapping check-fence.py
was left unchanged. No other worktree/checkpoint is modified. Existing protected-main executor pins remain
unchanged; old v1 receipts preserve exact six-application/three-owner encoding, v2 requires seven/four and
S2-only Notification. Actual protected package/executor promotion and managed/staged execution remain gated.

DEV-READY branch base `ba3a36e152b8cfcfe0026142f94ea280f544c0fb` has21-success/3-skip hosted CI and the
committed approval/validator. The [onboarding](../../onboarding.md#approved-limited-dev-ready-fallback) helper
was executed and returned that base. Smallest contributor-enablement action: Orchestrator assigns owners
and obtains each selected child's independent Gate1/explicit Apply. No member feature was implemented.

## Foundation source acceptance at8467baca — actual completed window

The Orchestrator/host owner explicitly released M0-14 and authorized stopping only the idle preserved
M0-13 builder; its container/configuration/volume remain. No further acknowledgement or duplicate
Foundation resource approval was required. Executions were sequential with separate bounds and cleanup.

- [Managed run3](managed-sql-run-3.json), [test output](managed-sql-run-3.log):13/13 actual cases PASS,
  including ADMIN OPTION;25.676989s, one1CPU/512MiB/tmpfs container. Cleanup and lock release independently verified.
- [Migration image](migration-image-verification.json): one exact-source build/inspection PASS in95s
  (one-second measurement resolution), pinned builder observed1CPU/1GiB; all four owners' SQL/catalog prefixes
  verified and Notification schema2. New builder/container/volume removed; shared lock independently free.
  Initial read-only cleanup assertion missed Docker's lowercase `no such volume`; successful inventory
  queries then proved absence. No build or resource operation was repeated. No image was run or published.
- [Final source checks](foundation-completion-8467baca.json): Go1.25.8 quick/full, three explicit race probes,
  permanent206 event tests/contracts/lifecycle/archive fixtures, strict OpenSpec21/21 and scope checks PASS.
  Existing OpenSpec long-requirement INFO notices remain. Hosted source8467baca has22 success/3 intentional skips.

These receipts cover source8467baca; later receipt-only commits do not claim their own unknown SHA.
F08/F09 implementation acceptance is complete; independent Gate2 remains requested, not approved.
Normal protected merge, authorized staging, official archive/postmerge verification and genuine F-READY
publication remain pending; ready_commit stays null. No staging substitution is inherited from M1-06.
The separate PR104 corrected candidate900f770f has not run and is not part of this Foundation completion.


## Accepted technical closeout atf437e1b6

The Orchestrator accepts the reported focused independent technical review at
`f437e1b6f2b46205b9fc078a279753d16b66badb`: Foundation F01–F09 source acceptance is complete.
[Actual instruction record](https://github.com/nvawntien/astracode/pull/95#issuecomment-7511076151).
Exact-head CI22-success/3 intentional skips and strict OpenSpec are verified. Successful Foundation resource
operations are preserved and will not be repeated. Technical acceptance does not fabricate a formal GitHub
review, reviewer identity or cross-tool provenance; formal ruleset review/last-push approval remains pending.
Ledger status remains Implemented until those full Gate2 prerequisites are recorded. No merge/staging/archive
or F-READY receipt exists. Later isolated PR104 setup/test-loader failures do not change this source evidence.
