# Apply prerequisite checkpoint — Gate 1 approved, task 1.1 STOP

Independent Gate 1 Round 2 PASS and implementation authority are recorded in
review-gate1-round2.md. The seven pre-merge tasks remain required. This checkpoint
records partial task 1.1 work, not completion, live acceptance or Gate 2 readiness.

## Executed work

- Refreshed develop `eff1bd491e5ac03d76248430652f09997cba9dbc` and the member heads
  named in the Apply request. M0-14 issuer/platform/observer overlap inspected;
  additive interface coordination posted to PR #84 without importing its code.
- Implemented the approved **approval transport privacy** in existing private
  contracts: public independent body has only format/decision/canonical tuple
  SHA256; full tuple stays privately reviewed/retained. Exact private equality,
  current challenge, independence, source verification and anti-replay remain.
- Corrected the existing managed PostgreSQL fixture's hard-coded version-1 tuple
  and histories to use each owning migration package version, currently 1/2/1.
  Refusal, recovery, catalog, ownership and writer checks were preserved.
- Added real disposable PostgreSQL capability assertions using the existing
  bootstrap model: owning read-only access, durable service NOLOGIN, existing
  session termination, SHARE-lock exclusion and unchanged role-policy restoration.
  Both normal and partial-history recovery suites pass. These exercise actual
  PostgreSQL in an isolated fixture; they are **not staging guest proof** or tests
  of an implemented candidate keeper/first-permit handoff.

## Actual S3 preflight outcome (sanitized)

The existing approved S3 window and explicit one-retry decision were used only
for an existing-authority read-only prerequisite. Exact approved VM bindings,
native shutdown/notifications, daily off-time exceeding 12h and the independent
read/deallocate path passed before startup. No native release/workload window was
opened, candidate installed, protected setting changed or database queried.

- First App startup exceeded the fixed **150-second** client limit. Subsequent
  Azure activity showed operation success at about **164 seconds**; the guest
  attestation had not run. Both nodes were independently deallocated.
- Before the separately authorized retry, read-only control-plane checks found
  no pending conflicting operation, both nodes deallocated and daily off-time
  still satisfied. The same 150-second limit and cleanup reserve were retained.
- The **one controlled retry also exceeded 150 seconds on App**. Activity later
  reported success at about **162 seconds**, after cleanup had begun. The guest
  probe was never reached. No further startup retry was attempted.
- Cleanup PASS: both nodes independently verified deallocated by **12:42 UTC**,
  more than 30 minutes before the unchanged **14:00 UTC** deadline. A subsequent
  control-plane read confirmed both deallocated and prior start operations terminal.
- Read-only boot diagnostics were retained privately. A basic scan did not show
  mount-failure/kernel-panic markers; this is not a diagnosed cause or guest
  readiness/authority acceptance. No repair or privileged installation occurred.

Private evidence remains in the existing protected operator evidence directory.
No real tuple, inventory, infrastructure identities, credentials, raw diagnostic
or source approval was published. A preliminary schedule-list parser expected
properties that the list response omitted; it was corrected before any startup,
then target-bound schedule GETs passed. All attempts/failures remain recorded.

## Exact blocked prerequisite and smallest next decision

**STOP: task 1.1 cannot attest the existing staging bootstrap/operator authority
on the bound PostgreSQL target because App startup did not complete through the
mandated preflight path within 150 seconds.** No database privilege denial was
observed; the SQL/guest probe never ran. Do not infer guest rights from disposable
superuser success, grant permissions, raise the timeout or implement the keeper
past this approved prerequisite.

The next Orchestrator decision is an approved existing-path read-only operator
attestation retained privately, or a separately bounded diagnosis/remediation of
the existing App startup/readiness path that meets the same authority/off-time/
cost/shutdown constraints. There is no automatic third start authorization. Full
tuple/privacy safeguards and independent Gate 2/native review/install gates stay
mandatory. No timeout, permission or operating-window extension is requested here.

Task 1.1 and all other tasks remain unchecked; operational tasks 4.1–4.3 are not
started. Gate 2 is **not requested prematurely** for this partial checkpoint.


## Local verification completed at this partial checkpoint

- `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS.
- `GOTOOLCHAIN=go1.25.8 make test`: PASS (Go test/vet/race, benchmark,
  website typecheck/627 tests/build, Compose and OpenSpec).
- `GOTOOLCHAIN=go1.25.8 make test-db`: PASS four required PostgreSQL suites
  without required-suite skips plus the twelve inventory fixture cases.
- Build the pinned managed migrator with a unique local tag, then run
  `python3 -B infra/postgres/managed/tests/check-fence.py --migrator-image <that-tag>`:
  PASS normal and partial/recovery suites plus new existing-bootstrap capability
  assertions. The default fixture-image argument remains backward compatible;
  an earlier disposable run failed the stale Problem-version-1 assertion and that
  failure is retained. No writer/ownership/refusal check was waived.
- Formal private JSON schemas and all 33 shape assertions PASS using the established
  `/tmp/m103-openapi-venv/bin/python` environment. A repeat under system Python
  failed on missing `jsonschema`; rerunning with the established environment
  passed without changing schemas or assertions. Contextual
  authority cases remain unexecuted. Strict change/all OpenSpec and whitespace
  checks pass. No candidate fence/process/approval-engine/Redis implementation is
  claimed complete by these baseline and prerequisite tests.

The final read-only control-plane observation at approximately 12:47 UTC shows
both S3 nodes deallocated and earlier start operations terminal. New Role/guest
permissions were never tested or denied; the exact missing item remains current
guest authority **evidence**, not an asserted missing grant. Source/API startup
latency and client completion should not be mistaken for measured guest readiness.

## Final parallel refresh

Latest `origin/develop` is `0855e6bb8cf66af1484294952048c0170c427dc7`,
advanced from reviewed base `eff1bd491e5ac03d76248430652f09997cba9dbc`
by notification-contract/ADR documentation and notification archive merges. No
runtime source changed in that range. This blocked branch was not rebased or
merged; local test evidence applies to its actual reviewed-base worktree.
M0-14 #84 advanced to `51a53b8af2f743f02a07e081c47284faef8dd723`; inspected
its additional disposable-preflight cleanup/timeout diagnostic changes without
import. M1-06 #88 is merged at unchanged head
`269e27ca119dee256f92bd31fc68041ccc472cb4`; M1-13 #89 remains
`f0d191aeb74f118ba9f61dafdff358164c10d306`. Reconcile the integration state
and repeat required checks before proceeding beyond this prerequisite.

The uniquely tagged disposable migrator image was removed after verification;
no fixture container remains. Existing unrelated local containers were untouched.

## Separately approved bounded diagnostic attempt

After the original one-retry STOP, the Orchestrator selected bounded diagnosis
with no further start before exact bounds approval. A concrete private plan
(digest `93480164502bdac96016784278ad16419ae5c1b86405cf3ace9cb01f17410fe4`)
was then explicitly approved: one S3 attempt starting 13:05–13:15 UTC; unchanged
150s start limit, read-only observations, guest authority probe only on successful
startup, cleanup by 13:22 targeting deallocation by 13:30, unchanged 14:00 end.
No repair, candidate installation, database change or automatic retry was allowed.

Fresh exact-target/independent cleanup permissions, both deallocated, daily
off-time, schedules and no conflicting operations passed before the attempt. The
private operating-window record binds that approval and plan. No serving window
was opened. The attempt began **13:05:42 UTC**:

- Both VMs reported running at ~31s. App remained provisioning `Updating`, with
  no guest-agent status, at ~31/61/91/121s. Judge reported provisioning and agent
  success by ~61s. Neither VM had guest-agent provisioning disabled. Power state
  alone was not substituted for successful startup.
- App again exceeded the fixed 150s limit. No guest probe ran. Cleanup began
  **13:08:12 UTC**; both VMs were read back deallocated by **13:08:49 UTC**.
- The first cleanup check correctly returned STOP because the activity log had
  not yet exposed App's terminal start event. That failed check is retained.
  Fresh readback at **13:11 UTC** proved both deallocated and all starts terminal.
  Delayed activity records show App start succeeded at 13:08:24 (~162s), followed
  by deallocation at 13:08:25; Judge deallocation succeeded at 13:08:26. This is
  successful cleanup, not successful startup or guest acceptance.
- Read-only resource-health, actual NIC/subnet/NSG and CPU checks were retained
  privately. The NSGs contain no explicit platform-IMDS/DNS/wire-server rule.
  Available App CPU samples were low, but sparse metrics do not exclude a brief
  boot bottleneck. Current health reflects intentional deallocation. Serial
  markers show cloud-init completion/agent service start, not agent readiness.
  These observations do not identify a safe repair or prove platform fault.

The blocker is narrowed to the App provisioning/guest-agent readiness path, not
allocation alone and not a demonstrated PostgreSQL privilege denial. Existing
Azure/operator investigation using private correlation/serial evidence is needed
before proposing a specific bounded repair. No fourth start, timeout bypass,
new guest access or permission expansion is authorized. Task 1.1 remains STOP;
0/7 pre-merge tasks complete. Existing native security and review gates remain.

Additional baseline: the documented offline lifecycle unit/rollout suite passed
**65 tests** via `PYTHONPATH=infra/azure/lifecycle:infra/postgres/managed:scripts/release
python3 -B -m unittest discover -s infra/azure/lifecycle -p 'test_*.py'`;
`/tmp/m103-apply-lifecycle-baseline.log`. No candidate barrier behavior is claimed.
Exact prior implementation-checkpoint hosted CI and OpenSpec both passed at
`a2d280efcf266ea9f96a5d64ab0d6ca764ca4cc5` (runs 47652121107/47652121109).
