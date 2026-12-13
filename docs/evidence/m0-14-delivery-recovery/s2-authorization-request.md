# One consolidated final S2 operation — REQUEST ONLY

No new S2 operating authority has been granted. This is the concrete request
after the separately authorized V1 publication. Task6.2 remains7/8. A focused
independent review of PR115's host corrections and the actual B forward binding
must precede live use; no technical PASS or formal GitHub approval is fabricated.

The consolidated owner decision may also extend the existing M0-14 administrative
merge delegation to **PR115 → develop at the exact checkpoint supplied with this
request**, conditional on focused independent technical PASS and all required
exact-head CI passing. That is a requested delegation, not authority inferred
from the earlier PR84/105/106 exceptions. Preserve protections; no self-approval
or canonical C republication. No new protected-main change is needed for this
delivery path because the exact new package bootstraps its reviewed installer.

## Exact frozen inputs

| Purpose | Identity |
| --- | --- |
| Protected main | `ec92d937f024acf8a7858a2a72ab4a3fcb72edbb`; existing first-attempt-only `staging-deploy.yml`, native `s2-delivery` Environment |
| Retained A, recovery only | Source `a72fb5ba40162e6bdba34276846125b90d73c131`; bundle `sha256:7c6b2602128242e68ab15f5e86e3017d5b1cf199090dcc5a5654e876cc612179`; schemas1/1/1 |
| New canonical B, V1 bridge/fallback | Source `0855e6bb8cf66af1484294952048c0170c427dc7`; bundle `sha256:b79f0f041eb1a6d86015d546371cdd552c5c381e4a2ea63bfd9b040fecd3ad78`; receipt509392bytes/SHA256 `828a29223ad0b12dd8d6e671588f49796ca9958cc0602b4d2dec8eefaf997955`; schemas1/2/1 |
| Accepted canonical C, V2 target | Source `55d867396df0a3d3a1d5d6f961d7ed1f860d9214`; bundle `sha256:21ed38e2b8d33414d1edabed2b19f3bc169e4f69ead6fdcae486d436da1bdb6e`; receipt615276bytes/SHA256 `5aa2a9c00d024e35cb48eab3ecf5455a995bd7076c0c663707208cbc76a54e97`; schemas1/2/1 |
| Exact new reader package | Source `1a8bebcc5e8214e9a048244e06bdd44ccfe9d307`; archive SHA256 `79cd19a0d54d553c611828967086ac0fec611f8bdfeab2e4e1fd89fba90f585f`,389120bytes; only installer and storage helper inputs differ from historical8967 package |
| Executor, unchanged | `sha256:203df472ee2db09f46b1c8f90085e0bb52aa0c998565d7c84bb509c22d4f6f0e` |
| C Grafana/plugin, unchanged | Grafana `sha256:f186e7fe0860df158f6699dcc35d2fe1225bf669c5e0602b7fa420096fe2a63e`; plugin0.35.0 ZIP SHA256 `feac5315721788cb7985018c84e2d5ce777d354eac8697cbc76431e467760688` |

Full real B image inventory/configuration/SQL evidence:
[bridge-publication-verification.json](bridge-publication-verification.json).
B's complete migration package/catalogs match C byte-for-byte; actual B is accepted
by both frozen historical V1 readers. B is published, **not yet runtime verified**.
Candidate C needs no rebuild or republication. No new reader downgrade is proposed.

## Requested window and financial bounds

Approve **December9,2026 17:00–19:00 UTC** (December10 00:00–02:00 Vietnam),
at most **two pair-hours**, with **USD1 incremental spending ceiling**.
Existing App `Standard_B4s_v2` and Judge `Standard_B2ls_v2` in Korea Central only.
Current Linux VM retail rates verified offline areUSD0.208/hour plusUSD0.052/hour:
USD0.26/pair-hour, approximatelyUSD0.52 for two hours. This is a compute estimate,
not actual billing, and excludes existing retained-resource charges; see
[dated rate proof](retail-cost-preflight.json).

Independently verified last deallocation was04:48:53.359347UTC. No startup before
**16:48:53.359347UTC**, and only after fresh continuous12-hour off-time, activity,
same-resource/disk eligibility and remaining-budget checks. Both VMs were still
deallocated at10:46:40UTC. No early start, replacement pair, automatic retry or
extension is requested. Stop if preparation no longer leaves safe delivery,
900-second observations and at least20 minutes for cleanup.

## Execution ordering and reserve

| UTC budget | Order |
| --- | --- |
|17:00–17:25|Startup, quiet reader/storage maintenance, preload reviewed B setting, root K3s/API preparation, exact zero-replica public platform/RBAC, scoped certificate renewal and actual receipt checks; only then start the scoped services and open the Journal window.|
|17:25–18:10|Fresh protected recover A → real verified B → C deployment. Do not restart activation between operations. Stop new deliveries if the remaining workflow/observation/cleanup budget cannot fit.|
|18:10–18:35|Actual C browser/resource observations for≥900s, real correlation/metrics and grant-expiry denial.|
|18:35–19:00|Normal drain, restoration, safe shutdown and independent deallocation; native/host cutoff18:50 and absolute off19:00.|

The items below define the requested scope; the table defines execution order.

## Requested concrete operational delegations

1. Start only the same pair once. Revalidate current-state fragments/boot-unit
   graph, mounted App disk identity/reserve, retained PostgreSQL histories and
   journal before admission. Reuse successful prior graph/receipt/MinIO/storage
   evidence within its dated scope; do not assume PR92's S3 defect. No recreation,
   database reseed, new disk, telemetry reformat/resize or generic local-path fallback.
2. During quiet/stopped protected services, verify/decode and install the exact
   new reader archive on both roles through existing guest management. Its code
   manifest source is1a8bebcc…, while its repository transport blob exists at
   immutable commit46de835ca4656e63fb2a96685db09dd7f609a117:
   `docs/evidence/m0-14-delivery-recovery/host-readers.tar`. Do not fetch that
   archive path from1a8bebcc (the package was committed after its source). Reuse
   the existing bounded chunk transport and verify complete archive SHA before
   any extraction/execution. Bootstrap
   the reviewed installer from verified archive bytes, preserving private modes.
   Verify both capability/source/package/roles, selected bytes, no pending marker
   and service-user traversal. Initialize corrected storage control parent before
   K3s dependence; verify retained telemetry UUID/LUN/loop/mount/attestation/reserve.
3. **Before starting activation/opening a window**, add only actual B digestb79f…
   to existing `/etc/astracode/activation.json` `reviewed_forward_rollback`,
   preserving other entries and private original bytes/modes. Settings load once;
   do not restart activation or mutate its journal between A/B/C. This grants
   reviewed forward eligibility, never fabricated verified history. Restore the
   original settings after protected services stop during cleanup.
4. Apply only the existing reviewed named-observation GET rule to the two
   `release-rollout` Roles if absent, **before recovery/client positive tests**:
   core `configmaps`, `resourceNames:[node-observation]`, `verbs:[get]`. Use the
   version/rules-tested additive patch; no RoleBinding, list/watch, arbitrary
   read/write, Secret or IAM grant. Verify positive named reads and existing
   named Deployment reads, plus negative unrelated ConfigMap read/list/watch/
   patch, Secret access and RoleBinding creation. The canonical B/C Role manifests
   already contain this rule; it is the required retained-host prerequisite.
5. Renew only the five existing scoped Kubernetes client certificates using the
   existing CSR signer/approval mechanism: astra-node-app, astra-node-judge,
   astra-activation, astra-poller, astra-secret-loader. Preserve each private key
   on its owning host, entire original subject/CN/organizations/groups, client-auth
   usage, issuer/trust root, endpoint/context, RBAC and kubeconfig owner/mode.
   Use the prepared AST-checked existing-method templates under
   `/var/tmp/m014-delivery-recovery-20261209`, unique CSR prefix
   `m014-final-20261209-1700-`, and expiry bounded by18:50UTC;
   require actual issued expiry to cover drain and be no later than18:50UTC
   before installation/use. Verify all five scoped positive/negative cases;
   remove only owned CSRs and restore original kubeconfigs after clean drain.
   No admin credentials substituted into scoped clients and no CA/IAM changes.
6. Retrieve **actual A/B/C receipts and exact selected images** using existing
   App receipt-reader/runtime registry credentials before workload admission.
   B publisher conditional S4 creation succeeded; a separate post-write GET was
   not performed by that existing workflow. Actual App retrieval remains a live
   prerequisite, not an offline PASS. Any denial blocks deployment; no keys,
   new roles, token-scope expansion or alternate artifact is authorized.
7. Apply the prepared **single App-only TCP443 source/destination `/32` rule**,
   priority103. Current private plan:
   `/var/tmp/m014-delivery-recovery-20261209/operator-https.private.json`;
   SHA256 `04e676941340a32d829b1987e43bb0a9f8126ebfb0225200aa3ca806706cf09d`.
   Current verified source CIDR SHA256
   `a88475fa67057cd596c8c8a7ebc3e366b52bb569475a8772eeffc8cd69c4fed9`.
   Current source was confirmed by two HTTPS endpoints; other rule-body fields
   match the previously approved shape. Actual rule is currently absent. Recheck
   source equality and destination identity before startup; a changed binding
   is not silently approved. Preserve original NSG inventory; remove only the
   owned rule at exit. No SSH/API/direct-monitoring/public unrestricted rule.
8. Temporarily align native shutdown/host window with this operation: proposed
   host cutoff/native shutdown18:50UTC, absolute independently verified off19:00UTC.
   Preserve original0700–1100 host policy and enabled11:00UTC schedules/targets/
   notifications for exact restoration after safe shutdown. Publication staysfalse.
   Enable delivery only for the exact protected requests and restorefalse on exit.
9. Use the existing owner account for the actual native **S2 Environment** approval
   of three fresh first-attempt workflows: **recover A**, bound to retained
   operationaff6bb4c-0b5f-4104-9877-c0769d10f66a and freshly verified1/1/1 histories;
   **deploy B/fallback B**, controlled forward Problem1→2; then **deploy C/fallback B**
   only after B's actual image/config/schema/smoke success records verified history.
   Exact parser-checked requests are [actual-delivery-requests.json](actual-delivery-requests.json).
   Approvals are owner-delegated operational approvals, not independent reviews.
   Preserve explicit recovery/new-boot/fence/termination requirements. No journal
   clearing, fake clean marker, down migration, arbitrary fallback or extra startup.
10. Prepare/apply the existing exact C public platform partition with protected
    workloads at zero replicas and runtime Secrets/migration Jobs excluded, under
    quiet-host maintenance before admission. Preserve backing data and closed
    templates. B/A select their own exact immutable configurations/images through
    the existing rollout; no C process may run on a B/A permit. Provision only
    the approved operator runtime inputs before C activation: existing SAN
    `grafana.staging.astracode.app`, dedicated mTLS CA/leaf roster/source Middleware,
    private non-admin Editor account, Grafana authentication and separate expiring
    C-operation/release/epoch-bound grant. Verify the actual pinned Traefik proxy
    and fresh App/Judge observations. Reuse local certificates valid untilDec10
    04:11:14UTC; no new VM, VPN, reverse SSH, paid infrastructure or public backend.
11. Run actual canonical submission-to-persisted-verdict/App–Judge correlation,
    structured central records and HTTP/gRPC metrics; both real Grafana dashboards
    and authenticated Explore with the actual persisted message/fields, and actual
    anonymous-query and expired-cookie/navigation denial. Use the prepared passive
    browser and read-only sampler. Collect at least900 seconds of ordinary
    CPU/RAM/disk/series/ingestion/query observations with complete timestamps and
    existing limits, no OOM/restart/eviction and useful queries/p95≤5s. Preserve
    private raw results, retrieve complete resource JSONL rather than truncated
    Run Command stdout, then sanitize screenshots/records before commit. No new
    benchmark, capacity campaign, destructive storage pressure or M0-13 rehearsal.
12. Begin normal shutdown around18:35UTC, preserving at least20 minutes of cleanup
    reserve. Revoke/expire operator authority, close admission and obtain actual
    authoritative clean drain with valid scoped clients, no migration/in-flight
    operation and retained work recorded. Telemetry flush never blocks core drain.
    Restore original private settings/kubeconfigs/access/flags/schedules, delete
    owned CSRs/rule, retain DB/journal/telemetry and verify terminal deallocation
    through the separate existing principal. Authorize attended emergency
    deallocation only if normal power-off fails; it never proves clean drain.
    Stop on a genuine security/infra/acceptance blocker. No automatic extra session.

On genuine complete acceptance and independently verified cleanup, prepare the
Task6.2/8-of-8 evidence, specification synchronization and archive through the
applicable protected workflow and required review. This request does not grant
an unreviewed PR115 merge, self-approval, a production deployment or a protection
bypass. Any needed protected merge must retain its applicable exact-head review
and delegated owner authority; the canonical C release remains unchanged.
