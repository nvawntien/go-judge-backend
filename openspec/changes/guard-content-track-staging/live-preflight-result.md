# Live read-only S3 preflight result — task 1.1 STOP

## Exact approved attempt

Orchestrator explicitly approved replacement plan
`a4e8b6228c84ec4c5e9fa9ee7d2621cdca36d3998525ced4a177e5f5e2b822fb`,
documentation HEAD `a99a1fa2b7028b0153432240a59429f6b86ff5a0`.
The exact private approval/window record replaced the December 7 window for the
same single remaining attempt; it is consumed. No automatic fallback or retry.
Actual operating slice: December 6 14:15–15:00 UTC; dispatch 14:15–14:20,
ARM300s + guest/access120s + readonly authority180s, overall600s; separate managed
activation600s unchanged. Cleanup immediate/by14:30, targetoff14:40, hardend15:00.

Fresh prechecks passed at **14:14:37 UTC**: original deallocated instance identities,
actual >=12h daily off-time, cost controls, no unresolved operation, exact enabled
18:30 UTC native schedules/notifications and existing independent cleanup authority.
Both already had12h25m36s off before the first startup today. No off-time waiver,
new grant, resource, native schedule or budget change. The earlier daily-policy
correction is documented in earlier-preflight-plan.md; no canonical policy edit.

| Executed check | Actual result |
|---|---|
| Startup dispatch | **14:15:20 UTC**, inside approved bounds |
| ARM completion | **PASS** within300s; both Running/provisioning Succeeded |
| Guest agent/protected read access | **PASS** within120s after ARM; both agent success and expected root/S3/node-role replies |
| Read-only guest authority | **STOP**; no successful owning-connection/authority evidence |
| Existing protected inputs | Retained App mount, S3 slot, root-owned bootstrap profile and expected section verified |
| Owning PG probes | Each of Auth, Problem, Submission returned **psql status2**, without verified DB/system identity, superuser/control/read/history results |
| Cleanup began | **14:20:13 UTC**, immediately on failed attestation |
| Final cleanup | **PASS at14:22:52 UTC**: both actual VMs deallocated and all operations terminal |

The approved fixed probe retained status2 for each connection but did not return
individual psql stderr. That evidence cannot distinguish endpoint readiness,
connectivity, credentials or another connection error; it does **not** prove a
SQL permission denial or justify a grant/repair. No successful authority, migration,
inventory/provenance PASS, live content assertion or overall staging acceptance
is claimed. Protected access PASS does not complete task1.1.

No operator DB write/freeze/termination/disruptive lock, migration/import, new
credential/grant, candidate install, publication, deployment, merge or archive.
Existing admission/leases/epochs/recovery and premium guards were not changed.
Official testcase payloads were not read. No completed disposable suite repeated.

## Operator escalation and precise remaining input

The private packet contains bound targets, actual stage outputs, retained original
correlations, current evidence hashes and cleanup result. It is routed into the
existing protected operator handoff record; no raw evidence or credentials is
published. The remaining action is existing-operator read-only diagnosis of why
all three configured bootstrap connections failed, not an automatic restart.

Existing S3 operator permission read lists Support ticket write; current Support
service catalog was read using that same profile and a matching Linux VM service
was found. No privilege or CLI extension was installed. **No Azure Support ticket
has been submitted:** no explicitly approved native support contact profile was
available in the protected operator records, and applicable existing support-plan
entitlement remains to be verified. Do not fabricate contact data, repurpose alert
recipients, buy a support plan or widen authority to fill that gap.

The Orchestrator subsequently directed targeted PostgreSQL diagnosis instead;
**Support/contact/entitlement is conditional, not a prerequisite**. Only if evidence
justifies platform escalation should the existing authorized operator use its
approved contact/entitlement. Do not put contact/credentials or real infrastructure
identities in this public PR/chat. The API requires contactDetails:
[Azure Support create contract](https://learn.microsoft.com/en-us/rest/api/support/support-tickets/create?view=rest-support-2024-04-01).
No case number, repair or external response is invented. The packet explicitly
withholds additional diagnostic-access consent and is marked NOT_SUBMITTED.

Task1.1 and all ten tasks remain unchecked. The genuine owning DB identity and
existing freeze/lock/old-session capability prerequisite is unmet. Tasks1.2–3.2
retain their authorization, but cannot begin unsafe implementation past that STOP.
No Gate2 request. Any further power/diagnostic attempt requires a new exact bounded
authorization; neither the consumed replacement nor the old future window permits it.

## Evidence and verification

Private operator commands: pinned preflight_operator.py `--precheck`/`--execute`;
fixed existing protected readiness/authority probes; exact-target Azure instance,
activity, schedule, permissions and budget reads; scoped Support permission/catalog
reads. Raw stdout/stderr, approval/plan, phase-response timestamps, uncertain cleanup
snapshot, final result, support handoff and hashed index remain outside Git.
Private logs record the driver exit1 as the intended failed-attestation STOP,
not a test PASS. Delayed terminal-event readback was retained separately before
final cleanup PASS.

Exact source-head CI and OpenSpec at a99a1fa passed (runs47659405321/47659405318).
This result update changes documentation only. Strict change/all OpenSpec and
whitespace checks validate the update; no runtime or completed disposable suite
was repeated. Latest inspected develop0855e6b; #84 067b049, merged#88 269e27c,
#89 3ce3892 (documentation/contracts merge only in its latest delta). No imports or
other worktree edits; preserve schema/outbox, correlation/lifecycle and M1-04 no-gap
boundaries. Installed baseline hashes are private observations, not approval to install.

## Subsequent targeted diagnostic — approved and closed December 6

Exact amended plan SHA256
`d953d747879b819234e643d5c5a8daf689218564b3022cfe050a7372d3a83aa3`
at approved HEAD `6e3ff1802979d53eb8164549c97f635b94b230c9` superseded the
unexecuted92deef... plan after effective-libpq guard corrections. The Orchestrator
explicitly approved the changed digest with unchanged bounds. Approval/window
record and exact executable hashes were verified privately before startup.

Approved window15:00–16:00 UTC, dispatch15:00–15:05, ARM300s/access120s/
backing600s/authority180s/evidence120s, overall1320s including transitions.
Cleanup by15:30, targetoff15:40, exclusive30min reserve and hard16:00.
Managed activation remains600s and was never opened. Maximum120 additional
VM-minutes was approved. Fresh original-identity, actual daily>=12h off-time,
budget/cost, enabled native18:30 schedule/notification, no-conflicting-operation
and independent cleanup-authority checks passed. No control setting changed.

| Executed check | Actual result |
|---|---|
| Startup dispatch | **15:04:21 UTC**, within the exact approved interval |
| ARM | **PASS** within300s |
| Protected guest access | **PASS** within120s |
| Backing readiness | **STOP: K3S_NOT_ACTIVE**,600s budget exhausted |
| First/final service observations | Existing protected K3s is-active check returned exit3; detailed stderr empty in both |
| Topology/profile/PG authority | **NOT RUN** beyond failed K3s gate; no TCP/pg_isready/SQL connection attempted |
| Private evidence | **PASS**, bounded chunk retrieval, size/hash/filename checks and first/final records retained |
| Cleanup began | **15:19:12 UTC**, after classified STOP and bounded evidence retrieval |
| Initial cleanup observation | Both deallocated; App operation not yet terminal; retained separately, not claimed PASS |
| Final cleanup | **PASS15:21:04 UTC**, both deallocated and all operations terminal |

Exit3/empty stderr establishes only failure of the expected unit's active-state
check. The probe did not collect LoadState/SubState/Result/dependency/journal
diagnostics; missing versus inactive/failed/dependency-blocked is unresolved.
It does not prove PostgreSQL is stopped, SQL authorization is denied, or Azure
is faulty. A supplementary read-only boot-console scan found no conclusive fixed
K3s failure marker; absence of such a marker is not proof of healthy service.

Private result/closure records hash89 execution evidence files. Raw Azure output,
boot evidence, protected metadata and stderr stay outside Git/chat. Driver exit0
means evidence retrieval and cleanup completed, **not authority or task PASS**.
No candidate installation, service start/restart/enable, scaling, Kubernetes write,
DB mutation/freeze/lock, privilege/credential/network/admission change, publication,
deployment or premium activation. The single attempt is consumed; all ten tasks
remain unchecked, task1.1 STOP and no Gate2 request. No retry was dispatched.

The smallest next investigation is existing-operator read-only unit/load/enabled/
dependency and last-boot diagnostics for the protected K3s service, before any
further PG probe. It needs no database write or grant. Both VMs remain off; a new
power operation or repair requires its own exact authorization, not reuse of this
window. Support remains a conditional escalation path without a case or purchase.
Parallel heads and source-check CI are recorded in progress.md; completed
disposable verification was not repeated. This closure update is documentation only.


## Comprehensive K3s follow-up — December6 16:00 window

Approved source788bed3/plan9d71720d... dispatched16:02:55 UTC. ARM/access PASS;
both-node installed legacy-unit diagnostics STOP before PG; private evidence PASS;
cleanup began16:11:10 and both deallocated/all operations terminal16:11:51 UTC.
No repair/restart/DB operation. The consumed single attempt and exact four-file
remediation evidence are in [the dedicated review record](k3s-remediation-review.md).
Task1.1 remains incomplete; independent remediation review is requested, not Gate2.
