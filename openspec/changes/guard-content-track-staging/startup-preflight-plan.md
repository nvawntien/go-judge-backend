# Revised S3 read-only preflight — proposed, not authorized to start

## Decision and evidence

The Orchestrator records the third 150-second startup as failed with successful
cleanup, prohibits another attempt under that limit, and authorizes read-only
investigation plus preparation of a revised single-attempt plan. The proposed
limits below are **preflight only**. No startup, repair, installation, database
mutation, grant, deployment or merge is authorized by this document.

Actual target-scoped Azure reads on December 6, approximately 13:24–13:30 UTC:

- Both original bound VMs remain deallocated, provisioning Succeeded; no start or
  restart follows their last successful deallocation.
- Extension list and retained managed Run Command list each return zero resources
  on both VMs. This does not prove guest-agent handler readiness. Off-state
  instance views expose no current agent status; guest `/var/log/waagent.log` and
  protected access cannot be inspected while off without another approved start.
- The historical November 29 managed-command Accepted record has a later
  successful delete for the exact same resource, and the current command list is
  empty. It is not treated as a current pending operation. Current target-scoped
  activity and resource states expose no unresolved active operation; recheck
  before any dispatch rather than treating an old snapshot as current proof.
- Last App boot serial evidence shows cloud-init completed at 13:06:07 UTC with
  15.27s uptime, and an agent-service start marker. No matched kernel panic,
  mount failure or agent-start failure appears. These are narrow observations,
  not proof of guest readiness or a diagnosed root cause. The retained live
  samples still show App Updating/no agent through 121s versus Judge ready by 61s.
- Both exact native shutdown schedules remain Enabled at 18:30 UTC, notifications
  Enabled. The retained reviewed infrastructure inputs and protected host-window
  snapshot start at 07:00 UTC. Installed host configuration remains unverified.

No concrete repair is justified. No resource was repaired/replaced and no support
ticket was filed. A private support packet binds actual targets, correlations and
serial evidence for the existing authorized Azure operator if the revised limits
still fail or any platform operation cannot be reconciled. Guest errors and
missing authority must be diagnosed, not converted into wider permissions.
A local read-helper filename initially shadowed Python's standard `inspect`
module; it was renamed and the read-only capture rerun. No mutation resulted.

## Next eligible proposed window and off-time

**S3 Testing: December 7, 2026, 07:00–07:45 UTC (14:00–14:45 Vietnam).**
This is a fresh window requiring approval; December 6's 14:00 end is not extended.
There is insufficient room today: ten minutes of proposed preflight plus thirty
minutes of cleanup required a start no later than 13:20, already past at the
Orchestrator decision. No extra attempt is made while preparing this plan.

| Node | Last successful deallocation UTC, Dec 6 | Earliest 12h-off point UTC, Dec 7 | Off-time at Dec 7 07:00, rounded down |
|---|---|---|---|
| App | 13:08:25.9293332 | 01:08:25.9293332 | 17h 51m 34s |
| Judge | 13:08:26.2834501 | 01:08:26.2834501 | 17h 51m 33s |

The pair's minimum at 07:00 is **64,293 seconds**, exceeding 43,200 seconds by
21,093 seconds. Its physical 12-hour threshold is approximately 01:08:26 UTC;
the retained 07:00 earliest-start policy is the later constraint. This proposal
preserves that policy rather than assuming a protected configuration change.
Recompute against actual intervening activity immediately before startup. Any
unknown state, start/restart, replaced identity or conflicting operation stops
dispatch. Approval of an earlier policy/window would be a separate recorded step.

## Proposed single-attempt sequence

Read-only prechecks may begin at 06:50 UTC while both nodes remain off. Record the
fresh exact plan/window approval through the existing protected operator path;
verify original identities, existing independent cleanup authority, actual off-time,
no pending conflict, schedules, cost controls and frozen probe/source hashes.
Do not open a serving/lease/activation window or initialize/reset retained state.
If the approved bound cannot be represented with existing authority, STOP.

Power dispatch is **07:00–07:05 UTC only**. The exact private plan binds both
original VM IDs/instance identities, existing profiles and fixed probe artifacts.

| Phase | Proposed limit | Required result; failure immediately enters cleanup |
|---|---|---|
| ARM startup completion | 300s | Both synchronous start operations succeed and exact identities, Running power and Succeeded provisioning are read back within the shared phase deadline. Async acceptance or late success is not PASS. |
| Guest agent and protected access readiness | Additional 120s | Both bound agents report success and the existing protected read-only operator path proves root, S3 slot and expected App/Judge role. All polling and replies fit this shared deadline. No guest extension or access method is installed. |
| Read-only guest authority attestation | 180s | Only the frozen App read-only probe uses existing bootstrap credentials to check exact configured cluster/owning DB identity and existing authenticated authority. Missing/unbound target, unavailable DB, role/control uncertainty or incomplete evidence returns STOP/UNVERIFIED. |

Maximum total preflight is **600s from first dispatch**, including transitions;
every call obeys the earliest of its phase deadline, that overall deadline and
07:15 UTC. Unused time does not extend another phase. This does not create a
managed activation operation: its separate **600-second deadline is unchanged**.

Attestation uses fixed metadata reads and existing scoped credentials only. Do
not freeze logins, terminate sessions, acquire disruptive locks, apply migrations,
write/import fixtures or data, install infrastructure, start a release, expose
credentials or infer unknown target/provenance is safe. Record observed versions;
do not require a candidate migration to obtain prerequisite evidence. Read-only
permission evidence is not a claim that a live write fence has been installed.
Task 1.1 stays unchecked until genuine evidence satisfies all its prerequisites.

## Cleanup, cost and failure boundaries

Cleanup begins on the first failed phase or immediately after the attestation,
and **no later than 07:15 UTC**. Reserve **07:15–07:45 (30 minutes)** exclusively
for independent exact-pair deallocation and verification; target confirmed off
by **07:25**, retaining twenty minutes of reserve if reconciliation is slow.
Stay attended, preserve failed/uncertain checks and confirm both power states and
terminal operations. Any uncertainty is escalated before the **07:45 hard end**;
there is no automatic retry, repair, startup after cleanup or window extension.

Retain existing native 18:30 schedules and notifications; they do not substitute
for the earlier operator-enforced end. Existing budgets remain authoritative;
45 minutes maximum pair-on time is a conservative 90 VM-minute upper bound, not
approval for additional cost, resources or prolonged operation. No production,
S2 power action, premium activation, publication or deployment is included.

The approved S2 December 7 02:00–04:00 window is unchanged. This proposed S3
window follows it and does not assert S2 prerequisites will be satisfied. A missed
S2 acceptance window needs a separate replacement approval after required gates;
no final acceptance or delivery completion is claimed.

## Private plan binding and approval checkpoint

Canonical private plan SHA256:
`8b74886b12a01761b42a0c2ce66e165befd2fcabecee5cf3e16e70ef29cf1b9d`

Canonical bytes are UTF-8 sorted-key compact JSON with ASCII escaping and no
non-finite numbers, excluding the storage newline. The full plan, real target
bindings, source/probe hashes and raw evidence remain private through the existing
operator path. Publish only this digest and the sanitized projection above.
This is an operational preflight-plan digest, **not independent inventory
provenance approval, a native deployment approval or permission to install**.

The private plan is explicitly PROPOSED and approved_to_start=false. Fresh
Orchestrator approval must bind this exact digest/window; changed targets,
commands, assets, deadlines or material integration state require reconciliation
before execution. No start occurs in this session.

## Integration refresh and validation

Latest develop: `0855e6bb8cf66af1484294952048c0170c427dc7`; reviewed base remains
`eff1bd491e5ac03d76248430652f09997cba9dbc`. That range is documentation/contracts
and notification archive work, with no runtime change; no branch import here.
Remote #84 `067b049f78e031fbce4d076beec706958d3dd2aa`, #88 merged at
`269e27ca119dee256f92bd31fc68041ccc472cb4`, #89
`f0d191aeb74f118ba9f61dafdff358164c10d306`. Preserve M0-14 issuer/observer and
correlation interfaces, M1-13 separate schema/outbox ownership and original
M1-03/M1-04 no-gap containment. No other branch/worktree modified.

Only operator evidence/planning documents change here. No completed disposable,
Go, PostgreSQL or lifecycle suite was repeated. Static plan checks verify the
canonical digest, frozen probe ASTs, arithmetic, overall/phase deadlines, off-time
and no-start state; strict OpenSpec and whitespace checks validate this update.
All proposed phases remain unexecuted. Task 1.1 and all ten tasks stay unchecked.
