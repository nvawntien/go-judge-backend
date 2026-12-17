# Task 5.1 independent corrections before native acceptance

Independent review of `8af49e2406530d5522af4c500427d20924126884`: **REQUEST CHANGES**. Retirement classification and authorization-first design were accepted only within their offline evidence scope. No new native fixture was authorized.

| Finding | Disposition prepared for review | Evidence |
| --- | --- | --- |
| M0-14-R01, P1, collector source health uses refused GET | Replaced with existing localhost management-exec health/metrics probe. Scrape refusal and recovery unchanged; source GET remains refused. Actual collector/Fixture/native_http regression reproduces the old failure and verifies corrected success and health/metrics failures. | `tools/observability/native-collector.py:50`, `test_native_collector.py` |
| M0-14-R02, P2, missing authoritative pre-grant | Require before.operator_present exactly true and after.operator_present exactly false. No production authorization change. Mutation regression confirms the old verifier incorrectly accepted a cached positive without an authoritative grant and the corrected verifier rejects it. | `tools/observability/native_retirement.py:47`, `test_native_retirement.py` |
| Bounded integration audit | Original source startup identity now binds post-retirement/pre-gate/every-sample checks; shared budgets and capture-aware scheduling preserve deadlines. Resource browser stops between views after end marker. Existing supervisor/prerequisites and retained restart remain enforced. | `docs/evidence/m0-14-native-review-corrections.md` |

64 offline observability tests pass, including the actual collector and actual browser resource function with boundary doubles; full repository, release/lifecycle, strict rendering/OpenSpec and diff checks pass. These results do not establish native timing or authorize execution. Exact pushed head/hosted CI are recorded in draft PR #84 and the consolidated handoff.

Progress **5/8**; accepted resource seconds **0**. Task 5.1 remains open, 6.1 pending and 6.2 separately gated. This disposition records implemented corrections, not independent acceptance of this new checkpoint. All previous review/failure/evidence and original reader/package provenance remain preserved.

## Independent native-readiness acceptance and bounded execution

The owner supplied independent **ACCEPT NATIVE READINESS** at exact head `0a3ca4429c68e9a7ca66409125f09b90502879e2`, accepting R01/R02 and the source/retirement/identity/timing corrections within their offline scope. This did not accept Task 5.1 or Gate 2. Exactly one fresh App/Judge fixture, explicit retained restart and resource acceptance were authorized, with zero replacements/runtime repairs and unchanged executable source.

The authorized fixture `m014-native-cd3fc933` ran once from that exact clean source. Thirteen phase receipts passed; collector sample-limit source health/metrics failed after its first three checks. The original runner captured diagnostics, aborted, reaped children and cleaned up; no replacement/repair/resume ran. Authorization-first retirement, retained restart and resource measurement were not reached. The resource gate stayed closed; accepted samples/seconds remain 0.

A separate post-cleanup local HTTP diagnostic reproduces invalid gzip framing in the frozen synthetic metrics append-after-handler composition. Native probe output does not identify which endpoint/status/read error occurred, so this diagnostic is not substituted for missing native observations. No corrective executable change was made. See `docs/evidence/m0-14-final-native-attempt.md` and its 197-file archive. Task 5.1 stays OPEN; 6.1 did not begin; 6.2 remains separately gated. The one native execution allowance is exhausted.

## R03/R04 final remediation instruction

The owner supplied **ACCEPT FAILED EVIDENCE — REQUEST CHANGES** for checkpoint
`7ba7b59d0beeb17f35566aa36f1f989bc14ab618` and authorized Phase A/B source
corrections, normal reviewed develop integration, offline validation, evidence
and draft-PR pushes. The prior native allowance remains exhausted. Focused
archived-executable/isolated Prometheus verification and full native acceptance
each require their own later authorization; this instruction grants neither.

| Finding | Implemented correction pending validation/review | Required evidence |
| --- | --- | --- |
| R03, malformed synthetic metrics and ambiguous sample-limit check | Fixture-only constant collector uses the existing production registry/handler; deterministic bounded parsing probes retain structured primary-command failures; exact target/source identity, control readback, fresh specific rejection and recovery are required. Archived preflight covers 0→3100→0 for every mode. | Real HTTP composition/probe tests, old-fail/new-pass mutation, actual collector/transport boundary regressions, preflight-driver regressions; later separately authorized executable and real Prometheus proof. |
| R04, integrated-develop incompatibility | Normal merge of develop `eff1bd491e5ac03d76248430652f09997cba9dbc`; required logger supplied in two incoming callers; explicit DSA in successful Run Code and durable-flow fixtures. Incoming production Track enforcement is preserved. | Focused Submission tests, complete integrated offline checks, exact-head hosted PostgreSQL/service CI and separately recorded tested merge SHA. |

The active M1-13 reservation defers resource-intensive checks until explicit
Codex 2 completion/cleanup/lock-release confirmation, regardless of elapsed
reservation time. At this source-authoring point no new tests, container or
native execution is claimed. Validation receipts will be recorded in
`docs/evidence/m0-14-r03-r04-remediation.md` and its adjacent directory before
this checkpoint is presented as ready for focused executable authorization.
All historical failures, reviews and reader/package provenance remain intact.
Progress remains **5/8**, resource duration/samples **0/0**.

### Hosted validation of the implemented R03/R04 corrections

Source `c5febb6ad103b5bb0f6b2dce8fad0740f20600eb`, tested merge
`50890f9a9e34d862220cbc475442f86d58fb1bc3`, has 19 successful hosted checks and
three intentional skips. Real Go HTTP/race/vet and old-composition mutation,
12 collector/preflight boundary regressions, hosted owning-PostgreSQL suites and
all module checks pass; strict OpenSpec is now 13/13. The initial diagnostic
precedence regression and its fix are retained transparently. R04's integrated
CI incompatibilities are corrected; R03 has focused source/regression evidence,
with actual archived executable and real Prometheus proof still separately
gated. No independent acceptance of these new corrections is fabricated.

Phase B remains incomplete pending explicit Codex 2 resource-release
confirmation and the remaining complete local checks. Reservation expiry and an
available advisory lock do not authorize those checks under the owner's latest
coordination instruction. The evidence record lists exactly what ran and what
remains pending. Task/progress/resource status stays **5/8, 0/0**; this is not a
request for Phase C or new native authorization.

## Completed Phase B after explicit M1-13 release

The Orchestrator confirmed cleanup/release from committed PR #89 evidence
`f0d191aeb74f118ba9f61dafdff358164c10d306` and authorized remaining local checks
plus a review-only Phase C package. The existing lock was acquired after current
activity inspection, held through local validation and released with independent
reacquisition proof. No new container/native/Prometheus/Azure execution occurred.

R03 and R04 source corrections have complete local Phase B evidence:
73 observability tests; 15 focused collector/preflight tests; actual Go
HTTP/race/vet and restored-old-handler mutation; nine frozen-contract tests;
legacy wire; focused Submission and full integrated `make test`; lifecycle
82 passes/six explicit protected-root skips; release 40; incoming contracts 206;
strict renders 175 resources/17 pins per slot; strict OpenSpec 14/14. No protected
skip or local database guard is relabeled runtime acceptance.

Additional R03 preflight defects were reproduced and corrected: nested-import
timeout classification and unsafe cleanup by a requested name on collision.
The corrected code preserves primary diagnostics and removes only returned
owned IDs. Optional known names and the existing 100m source cap support the
focused owner without changing default callers or production limits. Actual
old/new failures and exact cleanup mutation hashes are retained.

Current integrated develop is `c7a56ee341887652702c9eeed287a7920b60ad08`; its
48-path delta after eff1bd4 consists of approved notification contracts and ADRs,
with no production reader/service/instrumentation changes. All original reader
artifact bytes/provenance and failed native evidence remain preserved.

See `docs/evidence/m0-14-phase-b.md` and its review-only Phase C plan. This records
implemented/tested dispositions, not fabricated independent acceptance. Phase C
requires explicit exact-source authorization after source review. Progress stays
**5/8** and accepted resource duration/samples **0/0**. Task 5.1 remains open.

## Independent Phase B acceptance and single failed Phase C attempt

The owner supplied **ACCEPT PHASE B — AUTHORIZE ONE BOUNDED PHASE C EXECUTION**
for exact `51a53b8af2f743f02a07e081c47284faef8dd723`, accepting R03/R04 source,
local/hosted verification and the focused plan with additional ownership/global
deadline safeguards. It did not accept Task 5.1 or authorize Phase D. Develop's
notification archive delta was explicitly excluded from another merge solely
for this execution.

One temporary owner attempted the approved build/verification sequence from that
unchanged source. Static compilation, ELF inspection, image build and save
completed. Its additional archive traversal then failed with KeyError 'layers':
a nested OCI image index was treated as a layer-bearing image manifest. All
workload modes, archive-load acceptance and actual Prometheus proof were NOT
REACHED. Original process exit 1 and 3.493608801996743s duration are retained.
The owner captured failure, restored the previous tag and verified absent
planned resources; independent cleanup confirmed lock release. No replacement,
runtime repair, shared-source modification or second execution occurred.

This records an actual failed attempt, not a preparation-only or successful
Phase C checkpoint. The exact failing wrapper and command outputs are retained
in `docs/evidence/m0-14-phase-c-attempt.md` and adjacent artifacts. Read-only
postmortem distinguishes the valid nested index from the owner's parsing error;
an initial incorrect textual classification is explicitly superseded. No
missing runtime observations are fabricated. Progress stays **5/8, 0/0**.


## R05 — accepted failed evidence; targeted offline correction

The owner reviewed failed-evidence head 067b049f78e031fbce4d076beec706958d3dd2aa
and accepted its original failure/cleanup record. The previous one-attempt
allowance remains consumed. R05 authorizes a reusable read-only OCI resolver,
fail-closed cleanup inspection, a committed testable Phase C owner and offline
regressions only. It does not reopen accepted R03/R04 production implementation.

Disposition: correction PREPARED FOR INDEPENDENT REVIEW. The actual retained
archive/binary are unchanged; exact historical reader block fails with exit 1,
while the reusable resolver succeeds with exit 0 and separate root/platform/
config/layer/attestation/binary identities. Full composition invokes the actual
owner/shared verifiers through process/HTTP/clock doubles, not containers.
Unknown inspection state never establishes absence or cleanup success. Original
primary failures, immutable ownership and returned IDs are retained. Phase
ceilings and 600s/30s limits are unchanged; 560s work admission includes 10s
headroom, and late successes are refused. See docs/evidence/m0-14-r05.md.

Evidence: OCI 11 PASS; owner/inspection 14 PASS; affected CI composition 40 PASS;
full observability 98 PASS; strict OpenSpec 14/14 and syntax/bindings/provenance/
artifact/diff PASS. All 50 reader inputs/archive/maintenance bytes and original
historical records stay unchanged. No full Phase B rerun, image build/load,
workload/network creation, Prometheus runtime or acceptance execution occurred.
Progress stays 5/8 and accepted resource duration/samples 0/0. Task 5.1 remains
OPEN, 6.1 PENDING, 6.2 separately gated. New runtime authorization must bind the
reviewed committed driver and exact source, with zero automatic replacement.

Separate cross-owner review: M1-13 14e5f7d9adf0c41b0a98b740fa3413aac351a370
received REQUEST CHANGES for cached-snapshot masking of scrape failure and
missing current-schema compatibility/freshness/recovery evidence. The Orchestrator
accepted that disposition; Codex 2 owns correction and a separately reviewed
dashboard/documentation amendment. Task 2.6 acceptance stays withheld. No M1-13
semantics or provisional branch changes are adopted into this M0-14 checkpoint.


## R05 acceptance and one maintained Phase C retry — failed

Independent review ACCEPTED R05 at ffdbc419eeee9699fab0def1c7c5132c8e99e776,
committed driver SHA256 2868c45dbc707a78c75f6aa6927f6cc5c81931192e5e7e147af78fed0d2cc511,
CI-tested merge da3776388742b9ca89a4e50f22e0a1a995d19eee. The owner authorized one
600-second attempt using that exact CLI, with 560-second work bound, ten-second
headroom, >=30-second cleanup reserve and zero replacements/repairs. Current
host and frozen input checks passed; no outer execution lock blocked the driver.

Actual result FAILED, exit 1, 35.84687603700149 seconds. Build/OCI/archive load and
all five actual 0→3100→0 executable modes passed. Actual Prometheus 3.16.0/private
pair readiness passed, then its first targets API returned HTTP 200 with an empty
activeTargets list. Strict target selection raised Exact single original Auth
target required before baseline/up/oversized/rejection/recovery. The attempt
stopped on that original assertion. No runtime/source/verifier change or retry.

Independent inspection verifies owner/container names/returned IDs/owner-label
inventory/network name+ID/volumes/ports absent and original lock reacquired and
released. However cleanup is INCOMPLETE_TAG_NOT_RESTORED: previous image 8676a2b6…
was absent at restoration, command exit 1/No such image, and shared workload tag
remains at new root 8d2f3a29…. No manual repair or global cache cleanup occurred.
The first-empty-target cause and old-image disappearance point remain uncertain;
no successful Phase C or overall cleanup is claimed.

See docs/evidence/m0-14-phase-c-maintained-attempt.md and its original 143 process/
three HTTP receipts, exact driver/plan/config, actual mode identities/limits and
independent inspection. The historical first failed attempt and R05 receipts are
unchanged. New allowance consumed. Progress stays 5/8, resource 0/0, Task 5.1 OPEN,
6.1 PENDING, 6.2 gated. Further correction/tag reconciliation/execution requires
separate authority; no Phase D/native/resource/Azure/protected merge/publication/
installation/deployment/archive is authorized. M1-13 Task 2.6 stays withheld.


## R06/R07 — accepted runtime subset, offline corrected combined checkpoint

The independent review accepted the recorded build/OCI/load/five actual workload
modes, clean mode termination/resource removal and lock release at executed
ffdbc419eeee9699fab0def1c7c5132c8e99e776, failed evidence
76cef8ed1f5e3fdc8c2801a07a76c3f512a04284, tested merge
425d7e1b5b02020635a5ddf1bfdc2e6b93f2f144. It requested R06 baseline readiness
and R07 shared-reference isolation. Current authority is offline correction and
read-only reconciliation preparation only. No prior runtime allowance remains.

R06: explicit startup states permit only valid empty targets, pinned unknown/
never-scraped state and temporarily missing/corresponding-query visibility within
original 70s. Wrong targets/schema/timestamps/queries and actual scrape failures
are fatal. Fixed evaluation time and zero-source/original identity checks precede
ACCEPTED. Strict target defaults and post-baseline rejection/recovery remain.
Actual historical JSON gives old assertion/new pending in offline tests; the
modeled asynchronous sequence is not a measured discovery history.

R07: unique attempt build reference, all loadable alias validation, fail-closed
collision inspection, owned-reference-only removal and shared-tag preservation.
Legacy builder/preflight guard collisions/overwriting; native unique-reference
propagation remains a Phase D review prerequisite. Exact old archive 9587ae01…
exists and resolves old root 8676a2b6…; current root 8d2f3a29… is cached. No tag/load
mutation or restoration occurred. Historical cleanup stays incomplete.

Prepared explicit pair-only mode and formal equivalence: eight accepted receipts,
93 unchanged executable/dependency inputs, three unchanged mode-verifier functions,
exact retained binary/archive/manifest/config/layer and immutable cached image.
Pair mode creates exactly two containers, runs existing pair/scrape orchestration,
forbids image mutations/builds/five-mode execution and requires an independently
approved reconciliation receipt/hash plus actual original shared/protected
current identities. Independent maintained read-only cleanup is separate. Full
mode is preserved; no unconditional skip or fresh-five-mode claim.

Disposition: CORRECTIONS PREPARED FOR COMBINED INDEPENDENT REVIEW. Proposed tag
reconciliation <=120s and one pair-only attempt <=600s remain unapproved. Final
61-test CI composition and 119-test full fixture suite PASS; strict OpenSpec 14/14,
syntax/artifact/source/50-reader/historical-index/diff checks PASS. See
docs/evidence/m0-14-r06-r07.md. No full Phase B or production changes. Progress
5/8, native resource 0/0, Task 5.1 OPEN/6.1 PENDING/6.2 gated. Original failures and
M0-13 obligations preserved; M1-13 Task 2.6 disposition unchanged.

The initial pushed R06/R07 source 5d97847 failed two pair tests in hosted CI.
Inventory enumeration reused the historical evidence-directory variable. The
local failed rerun was also overlooked while its summary reflected an earlier
passing source. Both actual failures are retained in the R06/R07 checks package.
The lookup variable is corrected; final 61/119/14 checks pass on the corrected
source with current bindings. No runtime authority or acceptance changed.

## R06/R07 accepted; conditional execution stopped at pre-pair host guard

The owner independently accepted d28263873e00cd6137db2768ddb83e7ff513209e,
driver SHA256 880997e0c6fc165061f68314d2fcb1a6b0ccf0d5afc86f3fdee6a54ce0dd7678,
successful tested merge 5fc83437a6e5ee41a8c956a0ef613188df1597e2. Approved one
<=120s exact-plan reconciliation and conditionally one <=600s maintained pair,
with no retries/repairs and a mandatory stop on failure.

Exact original archive/graph/alias and approved source/driver/plan/host prerequisites
passed under the original exclusive lock. The two approved mutations exited 0;
shared tag is now original root 8676a2b6…, protection reference is current root
8d2f3a29…, both immutable images independently PRESENT. Separate read-only process
verified archive, references, original exits, owner absence and lock release.
New VERIFIED_RECONCILIATION receipt SHA256
def58f00d9515e7b25b5f7a3a9c3a4c172b52943584520977721b1f847b419de;
11.359095118001278s combined duration. Retain protection reference inactive.

The required external host check before invoking execute-pair failed because
the unchanged guard saw make PID 1617608 and go PID 1617610. No reservation was
reported. The pair CLI was never invoked and no pair output/resources exist.
No workload interruption, policy weakening or retry occurred. A later read-only
check found both PIDs absent and the lock free; that does not resume the stopped
operation. Phase C remains incomplete. Prior actual five modes are accepted for
reuse, not rerun; no new baseline/rejection/recovery or pair cleanup is claimed.

See docs/evidence/m0-14-focused-phase-c.md and original actual receipts. The old
Phase C FAILED/INCOMPLETE_TAG_NOT_RESTORED record is unchanged; this successful
reconciliation is separate. Progress 5/8, native resources 0/0, Task 5.1 OPEN,
6.1 PENDING, 6.2 gated, M1-13 Task 2.6 withheld. No Phase D or live/protected action.

## Revised coordination and actual maintained pair-only verification

The owner accepted the reconciliation and approved evidence-only head
0117fddb05f1fde2bb357d7fc60fc9146899cf45 with unchanged driver SHA256
880997e0c6fc165061f68314d2fcb1a6b0ccf0d5afc86f3fdee6a54ce0dd7678.
The first renewed coordination period expired after 53 passing host checks,
without the required other-agent ACKs or any invocation. The Orchestrator then
explicitly withdrew that ACK condition for focused functional verification only.
ACKs remain UNVERIFIED; no guaranteed exclusivity/resource measurements claimed.

All current source/receipt/plan/artifact/host/lock conditions passed. The unchanged
maintained execute-pair CLI ran exactly once, owner b6e82575bd3e / PID 33470,
2026-12-07 13:25:08.286225–13:28:07.654800 UTC, exit 0, 179.368588928s including
1.061864423s cleanup. It used the retained immutable image, one private Auth/
Prometheus pair, unchanged limits/config/security and original 600/560/30s bounds.
No source/guard modification, image mutation, rebuild, five-mode rerun or retry.

Actual baseline / rejection / recovery scrapes were 13:26:06.130558824Z /
13:27:06.130558824Z / 13:28:06.130558824Z: fresh up=1 / up=0 / up=1, exactly
sample limit exceeded only at rejection, no accepted synthetic samples. Source
control/probes verified valid 0→3100→0 exposition, HTTP 200 and 3100 unique slots.
Original container/image identities remained, observed restart/OOM zero.

Separate unchanged inspect-cleanup returned VERIFIED at 13:28:17.211413 UTC;
owner/resources absent, both restored/preserved references intact and lock
independently reacquired/released. Protection reference retained inactive.
Original 758 output files plus console/preconditions/independent cleanup retained;
see docs/evidence/m0-14-phase-c-pair-attempt.md and actual receipts.

Disposition: Phase C functional verification COMPLETE FOR INDEPENDENT ACCEPTANCE
using A accepted actual five-mode evidence + B new actual Prometheus pair + C
accepted reconciliation/current independent cleanup. No historical failure is
rewritten PASS. Progress stays 5/8, native resources 0/0, Task 5.1 OPEN / 6.1
PENDING / 6.2 gated; Phase D/native resource coordination remains separately
authorized. M0-13 obligations and M1-13 Task 2.6 withheld disposition preserved.
