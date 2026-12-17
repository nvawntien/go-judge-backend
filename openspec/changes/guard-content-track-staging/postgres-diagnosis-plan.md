# Targeted PostgreSQL diagnosis — approved attempt closed, readiness STOP

## Executed result (December 6)

The Orchestrator approved amended digest
`d953d747879b819234e643d5c5a8daf689218564b3022cfe050a7372d3a83aa3`
at HEAD `6e3ff1802979d53eb8164549c97f635b94b230c9`, preserving all bounds below.
The exact private approval/window record was installed before startup. Fresh
identity/off-time/budget/schedule/operation/independent-cleanup checks passed.
Dispatch was **15:04:21 UTC**. ARM and protected guest access passed. The600s
backing phase ended with **K3S_NOT_ACTIVE**; first and final protected service
checks returned exit3 with empty stderr. This proves the expected unit did not
pass is-active, not whether it was missing, failed, dependency-blocked or inactive.
No Kubernetes topology, PostgreSQL connection, pg_isready or SQL authority test
ran past that gate. No database privilege denial or platform fault is established.

Bounded private evidence export/integrity verification passed. Cleanup began
**15:19:12**; both actual VMs were deallocated and every operation terminal at
**15:21:04 UTC**, before target15:40/hard16:00. The initial nonterminal observation
and final PASS are retained separately. No repair/restart/scaling/installation,
activation, SQL mutation or permission change. This attempt is consumed; task1.1
and all ten tasks remain unchecked. See [live result](live-preflight-result.md).
The remaining narrow investigation is protected K3s unit/load/enabled/dependency
and last-boot evidence, before another database probe. A new power operation
requires a new exact bounded approval; the remaining window is not retry authority.

The following sections retain the approved preparation and bounds as history.

## What changed in the diagnosis

The Orchestrator accepts ARM/protected guest access PASS and PostgreSQL authority
STOP with final deallocation14:22:52 UTC. Startup timing is resolved for that
attempt. Status2 alone proves neither a privilege denial nor an Azure fault.
**Azure Support/contact/entitlement is conditional, not a prerequisite.** The earlier
contact request no longer blocks this investigation. Its private packet is retained;
no support purchase, invented contact, case submission or new grant.

Offline inspection found three concrete omissions in the prior diagnostic:

1. It checked agent/root access but not K3s or PostgreSQL backing readiness.
   PostgreSQL is a Deployment with a Service, a retained PVC and a startup probe
   allowing120×5s. Agent/cloud-init completion is not readiness of that chain.
2. It selected a common/Auth bootstrap profile and overrode dbname for all owners.
   Existing bootstrap-host.py uses astra_bootstrap on postgres plus distinct
   astra_bootstrap_auth/problem/submission profiles. Retained operator scripts
   derive PostgreSQL connection targets from the Service ClusterIP. The revised
   probe verifies each existing binding without rewriting or substituting it.
3. Individual psql stderr was discarded. The revised probe saves full stderr
   privately and classifies SQLSTATE/client results, retaining unknown failures
   as unknown instead of attributing them to database permissions.

These are observed diagnostic gaps and testable hypotheses, **not a live root-cause
claim**. Preparation used offline repository/source and retained evidence reads.
The subsequent approved execution is recorded above; topology/profile values
remain unverified because K3s readiness failed. Previous evidence remains immutable.
No completed disposable verification was repeated.

## Fixed improved probe

Review `diagnostics/pg_connectivity_probe.py` and its synthetic offline tests.
It runs only through existing protected S3 App root access and the existing root
K3s configuration. It adds no role or credential and reads no Kubernetes Secret
values, environment dumps, table content or testcase payloads.

| Stage | Fixed observation / outcome |
|---|---|
| K3s | Service active and API reachable; existing App Node Ready |
| Backing intent | PostgreSQL Deployment desired replicas; **zero=>BACKING_INTENTIONALLY_QUIESCENT STOP**, never scale/start |
| Storage/Pod | PVC Bound and PostgreSQL Pod Running/Ready; pending states remain readiness failures |
| Service/endpoints | Exact PostgreSQL Service, ready EndpointSlice owner/Pod UID/address agreement; mismatch fails closed |
| Profile/credential binding | Existing protected mode/owner, immutable profile-byte hash during diagnosis; named control and owning profiles, expected db/user/host/port and credential presence; no password output/rewrite |
| DNS/TCP/server | Resolve only the bound Service target, bounded TCP and pg_isready; no alternate Pod IP, loopback proxy or credential fallback |
| Authentication/identity | Separate fixed read-only psql sessions; actual database/role/cluster identity and enforced read-only status |
| Existing authority | Metadata-only superuser/control/read/history observations; never exercise writer controls or locks |

A known, natural pending startup state can be polled inside600s. Missing Deployment,
intentional zero replicas, missing/wrong profile, mismatched identity or denied
existing access yields a diagnostic STOP; waiting or mutation cannot turn it into
PASS. No restart, scale, apply, DNS/hosts/network edit or admission change.

Classifications distinguish DNS failure, TCP refusal/timeout, server not ready/no
response, TLS/protocol issue, password/certificate authentication failure, HBA
rejection, missing database, wrong database/cluster, SQL42501 authorization failure,
insufficient existing authority and unknown failure. pg_isready accepting is not
authentication or authority proof. A local file permission error is not mislabeled
as SQL authorization. Sources: [PostgreSQL15 pg_isready](https://www.postgresql.org/docs/15/app-pg-isready.html),
[psql exit/error handling](https://www.postgresql.org/docs/15/app-psql.html),
[SQLSTATE codes](https://www.postgresql.org/docs/15/errcodes-appendix.html).

Full stderr and allowlisted topology/identity metadata are stored in root-only
0700/0600 temporary diagnostic files; passwords/profile contents are never dumped.
First and final phase records are retained. The existing protected Run Command
path retrieves bounded compressed chunks into the private operator store; verify
part order/count,<=64KiB decompression, whole SHA256 and safe filenames. Only fixed
classifications enter chat/Git. Truncation, missing evidence or transport/integrity
failure is STOP/incomplete evidence, never a claimed complete capture.

## Approved single bounded follow-up (consumed)

**December6, 2026, 15:00–16:00 UTC (22:00–23:00 Vietnam)**. Exact approval was
recorded privately; all earlier attempts are consumed. This was one targeted diagnosis,
not permission to retry the old probe or reuse tomorrow's superseded window.

| Step | Maximum / boundary |
|---|---|
| Fresh read-only prechecks | From14:55 after exact approval |
| One manual startup dispatch | **15:00–15:05 only** |
| ARM completion | **300s** |
| Agent/protected access | **120s** |
| Backing readiness diagnosis | **600s** including passive polling and command overhead |
| Separate identity/authority | **180s**, only after backing readiness PASS |
| Private evidence retrieval | **120s**, including classified readiness/authority STOP outcomes |
| Total diagnostic lifetime | **1,320s including transitions**, also bounded by15:30 |
| Cleanup begins | Immediately after diagnosis/retrieval, unsafe identity/transport failure or phase exit; **no later than15:30** |
| Confirmed-off target | **15:40** |
| Exclusive cleanup reserve / hard end | **15:30–16:00:30min; hard end16:00** |

The extra readiness/export time belongs only to this read-only diagnostic.
**Managed activation remains600s**, no activation/deployment is opened, and unused
phase time cannot extend another phase. Classified STOP may perform only the
explicit bounded private-evidence retrieval before cleanup; no further authority
attempt or mutation. Unsafe/unverified guest or broken transport goes straight
to independent cleanup. No ongoing guest command is overlapped on the same VM.

Daily off-time remains>=12h/day. Both already had12h25m36s observed today before
the first start, but actual history/state must be rechecked. Preserve enabled
18:30 UTC native schedules/notifications and the existing protected mechanism.
The approved hour had a **120 additional VM-minute maximum**,30 more than
the prior45min slice; that cost/time bound was explicitly approved and the
unchanged budget/credit controls passed again. No resource or budget setting
was altered. The old15:00-ended attempt stays closed; this was a separate
window, not an extension of a running operation.

If backing desired replicas are zero or repair is indicated, report the smallest
missing readiness/authority capability for separately reviewed action. Do not
make that change. Retain conditional Azure Support escalation only if guest/
operator evidence points to a platform problem. Both VMs are again deallocated;
another startup needs new approval and fresh checks. No automatic startup, retry, repair, resource
replacement, database/grant/credential mutation, installation, publication, merge,
deployment, premium activation or archive.

## Private binding and verification

Approved canonical private plan SHA256 (consumed):
`d953d747879b819234e643d5c5a8daf689218564b3022cfe050a7372d3a83aa3`

It binds original VM/schedule identities, existing paths, exact phase/window/cost
bounds, the improved probe and local attended executor hashes, diagnostic nonce
and a fresh single-attempt marker. Prior plans/markers remain immutable. Full
bindings and retained evidence stay private; the digest is not provenance or
native deployment approval. Exact approval and closure records are retained privately.

Offline verification: **13 tests** with parameterized classification/binding cases
pass; detailed-stderr persistence/export integrity and root/nonce guards included.
Probe/executor AST, exact asset hashes,1320s budget, unchanged600s activation,
30min reserve and missing-approval-before-Azure guard pass. These synthetic checks
are not live readiness/authority evidence. Strict OpenSpec and whitespace validate
this change. All ten tasks remain unchecked; task1.1 is incomplete. Once genuine
all-prerequisite evidence passes, existing1.2–3.2 authorization remains available.
Gate1 PASS is unchanged; Gate2 only after all seven pre-merge tasks and verification.

Latest inspected develop0855e6b; #84 advanced toffdbc419 without infra/Submission/
shared-schema changes in the latestdelta; #89 remains3ce3892 (docs/contracts merge).
No imports/other worktree edits. Preserve schema/outbox/correlation/issuer boundaries.

## Effective-libpq guard addendum before execution

The Orchestrator approved92deef... at b0ec9e9 with an explicit all-effective-bindings
condition. Before power, inspection found hostaddr/unknown libpq overrides were
not guarded in that exact source. No VM was started. The amended probe rejects
unsupported/recursive service/options/host-selection keys, checks hostaddr against
the same ServiceClusterIP, rejects multi-host and ambiguous inherited/continuation
syntax, strips ambient PG variables and uses only fixed service arguments. Binding
checks precede TCP/pg_isready/SQL. Added hostaddr/override negatives pass. Phase,
window and cost limits are unchanged. The original approved plan bytes are retained;
the new canonical digest above required exact approval because executable pinned
probe bytes changed. That approval was obtained before dispatch; no execution
under the old digest is claimed.
