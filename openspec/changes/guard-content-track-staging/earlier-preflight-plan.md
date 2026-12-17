# Earlier S3 preflight — fresh exact approval required

## Eligibility correction and actual evidence

Accepted ADR-0013 requires at least twelve hours of **observed daily** deallocation;
NFR-F03 says “Staging deallocated ≥ 12 h/day”. The previous plan added a new
continuous twelve-hour wait after the latest shutdown. That additional wait was
an overly conservative interpretation, not an approved requirement. Correcting
it waives no daily off-time, cost, shutdown or security requirement. Canonical
specifications, NFR and ADR documents are unchanged.

Fresh actual Azure reads at approximately **December 6, 14:04–14:06 UTC** prove:

- Both original bound VMs are deallocated, provisioning Succeeded; independent
  target reads agree and existing emergency deallocation authority is available.
- Prior deallocation before midnight and complete returned history show no
  intervening start before today's first start at approximately 12:25:36 UTC.
  Both therefore already have **44,736 seconds = 12h25m36s** of verified daily
  off-time. That observation alone satisfies today's 43,200-second minimum.
- Counting entire start-request-to-successful-deallocation intervals conservatively,
  App has at most 494s allocated today; Judge at most 555s. Observed elapsed off-time
  is at least 50,168s / 50,106s respectively at capture. A replacement forty-five
  minute attempt and otherwise-off remainder leave projected daily off-time of
  at least **83,145s = 23h05m45s** for the pair. Projection is not future proof;
  recheck actual activity before dispatch and verify actual final deallocation.
- No unresolved current operation is identified. Both native schedules are still
  Enabled, bound to the exact pair, UTC 18:30 with notifications Enabled.
- The current positive monthly budget is active and below its configured limit;
  50/80/100% alerts are enabled. No budget, resource, credential or schedule changed.
  Budget state is not a substitute for the existing funding/credit controls.

**An earlier start today is eligible after fresh exact approval and immediate
prechecks.** Existing retained 07:00–18:30 daily policy already contains this
slice. No protected policy or native schedule change is proposed. Actual installed
host state remains subject to the approved read-only inspection; no serving window
is opened or recovery journal initialized/reset.

## Exact proposed replacement

**December 6, 2026, 14:15–15:00 UTC (21:15–22:00 Vietnam).** The proposed 14:15
start allows preparation, explicit approval and fresh checks; it is not an extra
off-time waiting rule. If approval/checks miss 14:20, do not start under this plan.
The closed December 6 12:00–14:00 window remains closed. This is a fresh earlier
replacement for the approved December 7 07:00–07:45 window, effective only after
approval of this exact new digest. It does not add another attempt or make the
old window an automatic fallback. Use one shared consumption marker for the one
remaining approved preflight attempt.

| Boundary | UTC, December 6 |
|---|---|
| Read-only eligibility/preparation reads | Authorized now by the scheduling-investigation decision |
| Operational prechecks | From 14:05, only with exact new plan approval |
| Startup dispatch | **14:15–14:20 only** |
| ARM completion | **300s** maximum |
| Guest agent/protected access readiness | **Additional 120s** maximum |
| Read-only guest authority attestation | **180s** maximum |
| Overall preflight including transitions | **600s**, also bounded by 14:30 |
| Cleanup starts | Immediately on completion/failure, **no later than 14:30** |
| Confirmed-deallocation target | **14:40** |
| Exclusive cleanup reserve | **14:30–15:00: thirty minutes** |
| Hard end | **15:00** |

The separate managed activation deadline stays **600 seconds**. No activation,
publication, deployment, candidate installation or entitlement operation is created.
The same frozen protected-readiness and authority probes are retained. The private
plan also binds the local attended operator executor and its approval/time/asset/
single-attempt gates. The executor is not installed on either VM, starts no timer,
and makes no Azure call in plan-only or missing-approval modes.

## Preserved authority and safety conditions

Freshly verify actual daily off-time, original resource instance identities,
platform operations, enabled exact schedules, current cost controls and independent
cleanup authority. Record new approval/window through the existing protected
operator mechanism. Both VMs stay off until approval and passing checks. Unknown
history, changed bindings, unavailable cost/authority, or a missed dispatch cutoff
is STOP. All calls obey phase, overall and absolute UTC deadlines; time cannot be
borrowed to extend another phase.

This replaces the prior attempt's timing, preserving its **45-minute pair-on /
90 VM-minute maximum additional compute** allowance. No resource, alert threshold,
funding limit, native cutoff or security policy is widened. Existing App/Judge
admission, leases/epochs/session controls and retained recovery state remain closed.
No new credential or grant; no official testcase payload read; no database write,
login freeze, session termination, disruptive lock, migration or fixture import.

Cleanup uses the existing independent exact-pair authority, records uncertain
readbacks and reconciles terminal operations before PASS. On failure, remain
attended, use the existing emergency cleanup path and escalate the retained private
support packet through the authorized Azure operator. No automatic startup retry,
repair or resource replacement. No early claim of guest proof, task completion,
Gate 2 readiness, release or staging acceptance.

Task 1.1 stays incomplete until genuine authority evidence and every remaining
prerequisite pass. Already authorized tasks 1.2–3.2 can then resume without another
approval round. All ten implementation/operation tasks remain unchecked here.
S2's existing approval and all independent technical/deployment gates are unchanged.

## Canonical private plan and validation

SHA256:
`a4e8b6228c84ec4c5e9fa9ee7d2621cdca36d3998525ced4a177e5f5e2b822fb`

The canonical full plan, target identities, source/probe/executor hashes and raw
budget/power evidence remain private. Canonicalization uses UTF-8 sorted compact
JSON, ASCII escaping and no non-finite numbers, excluding the storage newline.
This is not independent provenance approval or deployment authority. The v3 plan
is PROPOSED and has no approval file. The old private plan/approval stay immutable;
new approval explicitly replaces that window for the same remaining attempt.

Static source/binding, budget arithmetic, unchanged 300/120/180 phases and 600s
activation, thirty-minute reserve, AST and missing-approval denial checks pass.
Missing approval was tested without any Azure call; this is not guest evidence.
Strict OpenSpec and whitespace checks validate only this documentation revision.
No completed disposable suite was repeated; no runtime repository source changed.

Develop remains `0855e6bb8cf66af1484294952048c0170c427dc7`; source review remains
`4304cbf1fbe387b0ec145dcc2bd044136c5a6422`. Refreshed #84 `067b049`, #88 merged
`269e27c`, #89 `3ce3892` (documentation/contracts baseline merge only since f0d191a).
No import or other worktree edit. Preserve issuer/correlation/observability,
separate owning schemas/outbox and M1-04 no-gap containment.
