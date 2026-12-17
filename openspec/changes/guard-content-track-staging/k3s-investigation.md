# S3 K3s investigation — retained evidence and proposed bounded diagnosis

## Executed follow-up — December6

The Orchestrator confirmed exact plan9d71720d.../HEAD788bed3. Dispatch16:02:55 UTC;
ARM/access PASS, immediate diagnostics confirmed legacy K3s/firewall bytes on both
nodes and their loaded cyclic ordering relations. No PG connection was attempted.
Private evidence/integrity PASS; cleanup16:11:10→16:11:51 UTC both deallocated/all
operations terminal PASS. The single attempt is consumed; no repair/restart.
See [actual evidence and exact remediation review](k3s-remediation-review.md).
The following findings/plan retain the pre-execution context; current installed
bytes are now verified as described in that result, not merely provisioning data.


## Findings and limits

The December2 [M0-13 fixture recovery correction](../../../docs/evidence/m0-13-phase-a.md#december-2-fixture-recovery-correction)
records a real Ubuntu ordering cycle, corrected in
`2e5281ed1a47cee4599fd9e9394ca6e7cb04283a`:

- multi-user startup requires K3s; the old K3s unit orders after cloud-final;
  cloud-final orders after multi-user.
- The firewall's old cloud-final edge independently creates the same cycle
  because K3s requires/orders after the firewall.
- Removing **only cloud-final from those two After lines** preserves network,
  required firewall, App disk identity/mount, credential and epoch initialization.

That historical live correction belongs to the S2 session; it is not evidence
that retained S3 received the correction. Reviewed source/develop already includes
it. Current S3 observations at executed source6e3ff180 establish only is-active
exit3/empty stderr, not current installed unit bytes or the underlying failure.

Private retained S3 Terraform state before/after November29 recovery contains
both nodes' original custom_data. Extracted provisioning units have exactly the
old edges. The only difference from current reviewed rendered units is removal
of cloud-final on each affected After line. This is **provisioning evidence**,
not an installed-file readback. Four provisioning helpers (app-disk, host-firewall,
k3s-credential, reset-epochs) match reviewed source byte-for-byte. The lifecycle
App package does not contain these boot units, so a later lifecycle-package
installation alone does not establish boot-unit reconciliation.

| Public source asset | Retained provisioning SHA256 | Reviewed rendered SHA256 |
|---|---|---|
| App K3s unit | `6825afe6cca4c65a722887ad77d3569d75f55fe018b3e7dd5b8eb3dc4cfa1a39` | `454de739c25da1601125037423d6c71a47e810f1a8e7ca056e9a0fc06da5c96d` |
| Judge K3s unit | `722fb0a7166a382970dcfd3a5bcbf1d57a878b8a909c8eb50f85fea498f297a4` | `b381e8e6af2da459b3217b2c98c405f2c5720d4426f067d186e9ad6bfb311920` |
| Shared firewall unit | `33869d0113fdfa18d654342af85645ebdfc83db91b208e3f0077b43828d1a193` | `37f4c84ea5c94caf198df20ab648794a44d3eedc6e5fca7159fd43fd8e5755af` |

No real target identities or private unit/journal payloads are public. The private
comparison retains original source evidence hashes and node bindings. Prior
boot-console scan found no conclusive fixed marker; absence is not healthy proof.
Current LoadState/ActiveState/SubState/Result/enablement, effective dependencies,
failed units, installed hashes, disk/mount/firewall/credential/epoch gates and
last-boot journal remain **unverified** until the protected observation executes.

Infrastructure-owner [coordination request](https://github.com/nvawntien/astracode/pull/84#issuecomment-7459924411)
asks for the latest S3 installation manifest/correction status and overlapping
operations through the existing protected path. No response/installation is
assumed. No other branch/worktree is edited or imported. Latest develop0855e6b,
M0-14 #84 76cef8e, merged M1-06 #88 269e27c and M1-13 #89 3ce3892 were refreshed.
Preserve observability/correlation/issuer, owning versions/outbox and M1-04 guards.

## Smallest conditional remediation proposal — NOT AUTHORIZED

If actual installed hashes match the legacy units above and no unknown drop-in
or helper drift exists, reconcile only these fixed files on the affected node:

1. `astra-k3s.service`: change
   `After=cloud-final.service network-online.target astra-host-firewall.service`
   to `After=network-online.target astra-host-firewall.service`.
2. `astra-host-firewall.service`: change
   `After=cloud-final.service network-online.target nftables.service`
   to `After=network-online.target nftables.service`.

This is two edited lines per affected node, at most four files for the pair.
Require independent infrastructure review of actual hash/diff, retained protected
backups/ownership/modes and fresh exact Orchestrator installation authority.
Only then would an approved operator copy the exact reviewed bytes and perform
reviewed daemon-reload/verification. Any controlled resume/start requires its own
explicit authority and existing closed-admission/recovery boundaries. No current
repair/reload/start permission is implied. Do not replace a whole host package,
remove dependencies, edit helpers/drop-ins, reset epochs manually, clear recovery,
unmask units or rotate credentials. Unexpected bytes/cause => STOP/review rather
than blindly applying the old fix. Current investigation performs none of these.

## One comprehensive proposed diagnostic

Canonical private plan SHA256:
`9d71720d9edd92cfa6e04ace2b6b6d7d7972c633166acd448ac3db848ab28431`.
It binds the original pair, schedules/cleanup authority, node-specific nonces,
retained findings, fresh read-only preparation, frozen observer/PG probe/executor
bytes and a fresh single-attempt marker. **No approval file/consumed marker exists.**
Both VMs stay off until fresh exact approval is recorded through the existing
protected operator mechanism. This is a new proposed window/additional compute,
not extension/reuse of the consumed plan or its16:00 hard end.

Proposed **December6, 2026,16:00–17:00 UTC (23:00–00:00 Vietnam)**;
read-only prechecks from15:50; dispatch **16:00–16:04 only**.

| Phase | Maximum / condition |
|---|---|
| ARM |300s |
| Agent/protected root/S3/node access |120s |
| Both-node immediate K3s dependency observation |120s, parallel across nodes only |
| PostgreSQL backing readiness |600s, only after both nodes satisfy reviewed health/gates |
| Separate PostgreSQL identity/authority |180s, only after backing PASS |
| Private evidence retrieval |240s, same-VM streams serial; nodes parallel |
| Overall from first dispatch |1560s including all transitions; absolute16:30 |
| Cleanup |Immediately after evidence or unsafe/transport failure, no later16:30 |
| Confirmed-off target |16:40 |
| Exclusive cleanup reserve/hard end |16:30–17:00,30min; hard17:00 |

The observer immediately captures unit LoadState/ActiveState/SubState/Result,
enablement, After/Requires/BindsTo/drop-ins and failed units; runs read-only
systemd-analyze verify; captures bounded current-boot manager and K3s/firewall
journal evidence privately. It hashes fixed installed units/helpers, checks App
LUN0/UUID/ext4/mount, reads effective nft rules and verifies existing credential
file protection/shape and epoch shape. Credential contents are never dumped;
initializer helpers are never executed. It records independent gate failures
without stopping diagnostic collection at the first missing input.

Missing/inactive/failed/cyclic units, known old unit bytes, unknown unit/helper
bytes/drop-ins or unverified guards stop immediately before PG, with private
underlying evidence retrieval. No passive600s is-active retry. Only a naturally
activating state with otherwise verified guards may be reobserved with underlying
diagnostics inside the separate120s bound. A failed cloud-final unit alone is
not falsely treated as a current required K3s dependency after its edges were
removed. A later K3s loss during PG readiness captures diagnostics and stops.

If both protected nodes are healthy with reviewed unit/helper bytes and gates,
continue using the existing improved PG probe: actual Deployment/PVC/Pod/Service/
EndpointSlice identities, zero-replica STOP, all effective libpq bindings including
hostaddr/ambient overrides, DNS/TCP/pg_isready, then separate exact control/owning
read-only identity/authority SELECTs. No alternate target/profile or grant. Existing
600s natural PG readiness allowance is separate from K3s diagnosis. SQL metadata
success is not automatic task1.1 completion; all prerequisites still need review.

Bounded private first/final records, command stderr and unit/journal metadata are
retrieved through the existing protected path with nonce/node/source, part order,
<=12 chunks/stream, SHA256, <=64KiB decompression/stream and filename validation.
Oversized, missing, truncated or unavailable evidence is explicit incomplete STOP;
no silent truncation/PASS or deadline extension. Preserve first uncertain cleanup
readback separately from final both-off/terminal confirmation. No same-VM RPC overlap.

Actual read-only Azure checks at **15:40:19 UTC** confirmed original pair off,
no pending conflicting operation, enabled native18:30 schedules/notifications,
existing independent cleanup authority and active budget below limit with50/80/100
alerts. Observed daily off-time already includes **44,736s=12h25m36s per node**,
exceeding43,200s by25m36s; no rolling12h wait or waiver is invented. Fresh exact
state/history/budget/credit/schedule/identity/cleanup checks remain mandatory before
dispatch; budget spend alone is not credit proof. Proposed maximum **120 additional
VM-minutes** requires new explicit approval. No cost-control setting changes.
**Managed activation remains600s and unopened.** No automatic retry, repair,
restart, scaling, guard bypass, credential/DB change, candidate installation,
publication, deployment, merge or archive. Azure Support remains conditional.

## Executed offline verification

- Go1.25.8 `make test-quick`: PASS at session baseline; no red baseline built upon.
- `python3 -B -m unittest discover -s openspec/changes/guard-content-track-staging/diagnostics -p 'test_*.py'`: **22 PASS**. Includes exact source/legacy hash reproduction, indirect ordering cycle, current healthy/failed/missing/inactive/activating distinctions, stale bytes even if verify misses the target cycle, helper/drop-in/gate failures, private evidence bounds and root/node/nonce guards.
- Frozen bundle/executor AST/assets,1560s phase sum and missing-exact-approval
  denial before any Azure call: PASS. New observer is **UNEXECUTED on a guest**;
  synthetic tests are not installed-state proof. Completed disposable suites were
  not repeated. Strict OpenSpec/scope/whitespace checks recorded in progress.md.
- Task1.1 and all ten tasks stay unchecked. Independent Gate1 and existing
  implementation authorization remain unchanged; no Gate2 request.
