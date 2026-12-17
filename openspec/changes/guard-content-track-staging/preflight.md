# M1-03 follow-up — actual staging preflight

Read-only Azure/GitHub observations on 2026-12-06, approximately 10:27–10:36 UTC.
These are real control-plane observations, not deployed application acceptance.
No VM was started, no workload/database/configuration mutated, and no permission
or flag changed. Private raw evidence remains outside Git under the existing
operator evidence directory; this record contains no subscription/principal IDs,
network addresses, secrets, account data or database content.

| Check | Observed result | Limitation / next gate |
|---|---|---|
| Authoritative source | develop `eff1bd491e5ac03d76248430652f09997cba9dbc`; M1-03 approved HEAD `bd43c9d3fafda83acece0b2a2701b78e953c89f8`; main `b58ebf414dcf399957d6abd69062488ea418393b` | Follow-up needs independent Gate 1/2 and its own merged source |
| S2 pair | Both App and Judge `VM deallocated`, provisioning Succeeded | Guest readiness, installed hashes, journal/recovery and data still unverified while off |
| S3 pair | Both App and Judge `VM deallocated`, provisioning Succeeded | Same guest checks require approved startup window |
| Native shutdown | S2 both Enabled, 11:00 UTC; S3 both Enabled, 18:30 UTC; notifications Enabled | Configuration is not proof notification delivery or scheduled execution |
| Actual power history | Target-scoped seven-day activity reads succeeded; latest successful S2 deallocation App 2026-12-03 15:29:46Z / Judge 15:29:41Z; S3 App 2026-11-30 08:11:29Z / Judge 08:11:31Z; no later successful start in returned history | More than 12 hours off at observation; repeat immediately before any startup and check intervening actions |
| Protected delivery environments | S2 and S3 exist; two designated reviewers each; native admin bypass disabled | Native exact-release review is still required; M0-13 owner-only exception is inapplicable |
| Publication/delivery variables | Both false | R01: protected Admin publication action and verified canonical receipt remain pending; no flag changed |
| S4 approved receipt account | Correct approved resource read succeeded; provisioning Succeeded; shared-key and public-blob access false | Profile's default subscription differs from approved S4 scope; initial default-scope lookup was inconclusive and superseded, not evidence of missing storage |
| S4 blob read through this CLI | Denied for existing identity | No role expansion/shared-key fallback; use existing protected reader/publisher/App receipt identity |
| R02 source | Schema reconciliation immediately precedes group activation, no content provenance checkpoint | Installed enforcement not claimed; requires reviewed issuer/operator change |
| R03 source | Whole App group activated before readiness/Problem contract; private probe checks GetTestCase only | Needs Problem-first issuer-bound capability proof; no new public RPC field |
| Additional bounded cache mismatch | Source ACL grants only `problem:submission:v1:*`; M1-03 service uses v2 | Include exact namespace replacement in follow-up; actual installed ACL awaits guest preflight |

Commands used: `az vm list -d` for each approved slot, target `az resource show`
for its two shutdown schedules, per-target `az monitor activity-log list`,
approved S4 `az storage account show --ids`, denied Entra-only blob list, and
GitHub Environment/variable/read-only PR metadata APIs. Raw commands used private
scope bindings, never guessed scopes or account keys. An initial Azure profile
S4 default was wrong; the protected original resource binding resolved the correct
subscription and account. No default-profile inference will be used for startup.

## Approved windows and cleanup

The Orchestrator explicitly approved in this session:

- S3 Testing: **2026-12-06 12:00–14:00 UTC** (19:00–21:00 Vietnam).
- S2 Staging: **2026-12-07 02:00–04:00 UTC** (09:00–11:00 Vietnam).

No extension is authorized. Existing daily shutdown schedules remain unchanged.
Observe off-time, window configuration, mount/node safety and emergency authority
before power; keep admission closed until reviewed installation/native exact
release approval/inventory gates pass. Verify host lease/deadline fits the earlier
session end, close/drain early enough, confirm both deallocated by that end and
retain evidence. If review or startup prerequisites miss the window, remain off
and request a fresh window; never spend approval waiting with compute running.

## Parallel sources inspected

- #84 M0-14 draft `0a3ca4429c68e9a7ca66409125f09b90502879e2`: preserve correlation/observability and M1-03 admission guards.
- #88 M1-06 draft `a7743a5890d01892a3545b0502ff5743448e1ff8`: unapproved contracts remain separate; no producer imported.
- #89 M1-13 draft `db21357d0f661e6ba4d6a6668a0a5498c3f4f111`: shared outbox bounded work, separate owning-version/wiring integration; no import.

Original M1-03 remains merged/unarchived and is not fully delivered. No live
inventory, owner provenance approval, backup verification, canonical receipt,
deployed source/image/schema, application assertion or shutdown exercise is
claimed by these control-plane reads.


## Round 1 correction context (repository reads only)

Develop remains eff1bd491e5ac03d76248430652f09997cba9dbc. Refreshed heads:
M0-14 #84 `7ba7b59d0beeb17f35566aa36f1f989bc14ab618`,
M1-06 #88 `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d`,
M1-13 #89 `f2b46a3a524d3dc0a07118cf31277d36c70ad352` (advanced beyond the
reviewer's 8e13b47 checkpoint; its baseline reconciliation imports merged M1-03
normally, shared outbox remains separate, 3/13 tasks). No branch/worktree import
or modification here; preserve M0-14 correlation and existing permit/probe tests,
M1-13 ownership and M1-04 containment.

The Orchestrator subsequently allowed an earlier start **only when scheduling is
the sole remaining blocker**, through the existing protected window mechanism.
Shutdown deadlines, off-time and cost controls do not change. This exception is
not exercised: independent Gate 1 is still pending, and this review correction
explicitly authorizes no startup, installation, publication, dispatch, data
mutation, apply, merge or deployment. Azure observations above remain historical;
no new guest, database or power-state assertion was executed in this correction.
