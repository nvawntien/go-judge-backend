# S3 installed boot-unit reconciliation — independent review requested

## Executed authority and result

The Orchestrator confirmed HEAD `788bed3888894b5032ecc92c5674bcafde786e25`
and exact private plan SHA256
`9d71720d9edd92cfa6e04ace2b6b6d7d7972c633166acd448ac3db848ab28431`.
Approval/window was recorded privately before fresh checks/power. This records
external operator authorization, not a GitHub human review or author self-approval.
One existing single attempt, no retry/additional attempt: December6 16:00–17:00 UTC,
dispatch16:00–16:04; phases300/120/120/600/180/240s, overall1560s including overhead.
Cleanup by16:30, off target16:40, hard17:00/30min reserve and120 VM-minute cap.
Managed activation600s remained unopened. Native18:30 schedules unchanged.

| Actually executed | Result |
|---|---|
| Fresh prechecks | PASS: exact approved source/assets, original deallocated pair, daily off-time>=12h, budget controls, no pending conflict, schedules/notifications and existing independent cleanup authority |
| Startup dispatch | **16:02:55.811 UTC**, inside approved interval |
| ARM / protected root-S3-node access | **PASS / PASS**, within300s/120s |
| Immediate dependency diagnostics | Both nodes **K3S_LEGACY_ORDERING_REQUIRES_REVIEW**, within120s; no passive600s poll |
| PostgreSQL readiness / authority | **NOT RUN**; no TCP/pg_isready/SQL connection beyond failed K3s gate |
| Private evidence retrieval | **PASS**, App6/Judge5 chunks; part order/count, hashes, bounds/filenames verified within240s; first/final records retained |
| Cleanup began | **16:11:10.313 UTC**, immediately after evidence |
| Final independent cleanup | **PASS16:11:51.366 UTC**, both actual VMs deallocated and all operations terminal |

No repair, reload/restart, helper execution, grant/credential/DB/admission mutation,
scaling, candidate installation, publication, deployment, merge or archive. Driver
exit0 means evidence retrieval/cleanup complete, not authority/task PASS. Task1.1
and all ten tasks remain unchecked. S2 untouched. Support remains conditional.

## Current installed evidence

All **four installed units** exactly match the old provisioning hashes below;
raw exported unit content hashes were recomputed locally after retrieval.
Their reviewed replacements are obtained by removing one token from one After
line per file; replacement hashes match the accepted source correction
`2e5281ed1a47cee4599fd9e9394ca6e7cb04283a` and current reviewed source.

| Node / fixed installed unit | Observed installed SHA256 | Proposed reviewed SHA256 |
|---|---|---|
| App / astra-k3s.service | `6825afe6cca4c65a722887ad77d3569d75f55fe018b3e7dd5b8eb3dc4cfa1a39` | `454de739c25da1601125037423d6c71a47e810f1a8e7ca056e9a0fc06da5c96d` |
| Judge / astra-k3s.service | `722fb0a7166a382970dcfd3a5bcbf1d57a878b8a909c8eb50f85fea498f297a4` | `b381e8e6af2da459b3217b2c98c405f2c5720d4426f067d186e9ad6bfb311920` |
| App / astra-host-firewall.service | `33869d0113fdfa18d654342af85645ebdfc83db91b208e3f0077b43828d1a193` | `37f4c84ea5c94caf198df20ab648794a44d3eedc6e5fca7159fd43fd8e5755af` |
| Judge / astra-host-firewall.service | `33869d0113fdfa18d654342af85645ebdfc83db91b208e3f0077b43828d1a193` | `37f4c84ea5c94caf198df20ab648794a44d3eedc6e5fca7159fd43fd8e5755af` |

| Actual observation | App | Judge |
|---|---|---|
| K3s LoadState / ActiveState / SubState / Result | loaded / inactive / dead / success | loaded / inactive / dead / success |
| K3s enablement | enabled | enabled |
| Firewall state/result | active / exited / success | active / exited / success |
| Observed drop-ins | none on captured units | none on captured units |
| Failed-unit listing | empty | empty |
| Credential file protection/shape | PASS; no credential values exported | PASS; no credential values exported |
| Epoch file | **missing**, metadata FileNotFoundError | **missing**, metadata FileNotFoundError |
| App retained LUN0/UUID/ext4/mount | **PASS** | not applicable |
| Effective firewall table read | PASS, existing table readable | PASS, existing table readable |
| Installed disk/firewall/credential/epoch helpers | all applicable hashes match source | all applicable hashes match source |

Firewall readability is an observation, not comprehensive new policy acceptance.
Credential shape is not database authentication. Missing epoch is not SQL privilege
failure; no epoch was manually initialized. Protected fixed-file reads rejected
symlinks/non-root/group-or-world-writable assets; exact ownership/mode must be
re-attested during any future authorized installation.

The loaded `systemctl show` properties on **both nodes** establish these actual
ordering relations (including systemd's target ordering):

- K3s **Before multi-user.target**.
- cloud-final **After multi-user.target**.
- K3s **After cloud-final**, and **Requires/After firewall**.
- firewall **After cloud-final**.

Projecting those observed After/Before relations onto these four named units
produces a cycle on both nodes, reproduced offline from those captured relations with graphlib. Thus S3
still has the exact historically corrected configuration, not merely old Terraform
inputs. No direct cycle/deleted-job text appeared in the captured bounded journals;
K3s journal returned no entries. The limited two-unit `systemd-analyze verify`
returned0. These results **do not validate the full multi-user boot transaction**
and do not contradict the cycle in the loaded target dependencies. Do not claim
observed job deletion or successful K3s startup. A future corrected boot/resume
must verify actual readiness, epoch creation and PostgreSQL separately.

## Exact smallest proposed correction — NOT APPLIED

On each affected node, only `/etc/systemd/system/astra-k3s.service`:

```diff
-After=cloud-final.service network-online.target astra-host-firewall.service
+After=network-online.target astra-host-firewall.service
```

And only `/etc/systemd/system/astra-host-firewall.service`:

```diff
-After=cloud-final.service network-online.target nftables.service
+After=network-online.target nftables.service
```

Four files/two changed lines per node; every other byte preserved. Proposed exact
replacement artifacts/manifests are prepared privately, **not installed**. No helper,
App disk/UUID/mount binding, network/firewall requirement, credential/epoch gate,
permit, lease, executor, recovery or service database configuration changes.

Independent infrastructure review must assess the private current-node evidence,
exact old/new hashes and these four diffs. Then any installation needs fresh exact
Orchestrator/operator authority and an approved operating window/cost/cleanup bound.
Recheck live identities/old hashes/no drop-ins and file protection, retain protected
backups and use only the exact reviewed replacements. Changed/unknown inputs stop;
no blanket host-package update. Even daemon-reload and controlled service resume
are outside the current diagnostic permission. No manual epoch reset/initialization,
reset-failed, unmask, grant/credential edit or recovery clearing to make checks pass.
Future verification must include full target ordering, unchanged guards, actual
K3s/epoch readiness, then PG identity/authority; no success is assumed from this diff.

This is a **narrow remediation evidence review**, not Gate2 approval of unfinished
issuer/keeper/Redis work. No installation/startup is authorized by this record.

## Private handoff, checks and parallel coordination

Canonical private executed-evidence digest:
`f60ed04304d71e33bf5e3fb93afdb93457202fad32e12343ec9095e46b14e181`.
The protected packet binds approved plan/source, actual node contexts, validated
streams, unit/hash/state/guard/journal observations,92 hashed execution files,
loaded-graph projection and independent final cleanup. Full identities, raw
journals/metadata and credentials remain outside Git/chat. The digest alone is
not independent review, release provenance or deployment authorization.

Exact executed-head hosted CI47668860263/OpenSpec47668860278 SUCCESS. Existing
22 diagnostic tests/session Go1.25.8 quick baseline passed before execution; not
rerun for this documentation-only closure. Strict change/all OpenSpec and whitespace
validate this update. No completed disposable suite repeated or live feature
acceptance claimed. Actual driver/scope commands and detailed failures remain private.

Refreshed develop0855e6b unchanged. M0-14 advanced76cef8e→d282638 in observability
tooling/CI; targeted diff has zero infra/Submission/shared-schema/proto changes,
no code imported. An initial broad doc-only classifier flagged those unrelated
files; targeted interface inspection confirmed no material authority/interface
change. Final refresh #84 0117fdd adds no shared interface changes. M1-13 remains3ce3892; M1-06 merged269e27c. Infrastructure-owner coordination
is in PR84 comment7459924411; no reply or review assumed. Preserve all original
M1-03 containment, observability/correlation/issuer, owning schema/outbox and
M1-04 no-gap requirements. Both VMs remain off; task1.1 remains STOP.
