# M0-14 delivery recovery — offline checkpoint

**7/8. Task6.2 OPEN.** After the initial offline checkpoint, the owner explicitly
authorized one exact-source V1 publication, now completed below. No protected
merge, VM startup, guest execution, NSG mutation, deployment or archive occurred. Accepted V2 source55d867396df0a3d3a1d5d6f961d7ed1f860d9214,
its bundle21ed38e2…, the accepted rebaseline and native evidence are frozen.
This checkpoint prepares the remaining delivery dependencies; it is not staging
acceptance or an owner approval of the corrections.

## Historical attempt and actual current state

Read [PR113](https://github.com/nvawntien/astracode/pull/113), its complete body,
comments, reviews/checks and all29 JSON evidence files at committed head
`c35ca4a70ae80cff12d7f28cbe93c6fe148209aa`. The actual CI-tested merge was
`772164965ec1801035d39a41b52524458dcb6ffa`. Preservation hashes are in
[preserved-pr113-evidence.json](m0-14-delivery-recovery/preserved-pr113-evidence.json).
No historical failed/deferred status, source seal, receipt, old reader archive
or native execution evidence was replaced.

Both VMs were independently deallocated at **2026-12-09 04:48:53.359347 UTC**.
The last journal observation was operation
`aff6bb4c-0b5f-4104-9877-c0769d10f66a`, verified old V1, `in_flight=null`,
`clean_drain=false`, admission closed. Owning histories were1/1/1. These are
dated observations, not current guest reads. The new read-only ARM lookup at
10:08:16UTC confirms both deallocated; no guest command was run.
Earliest possible startup is **16:48:53.359347UTC**, subject to continuous
12-hour off-time/activity/resource verification and new owner authority.
Current flags arefalse. Existing owner/startup and independent emergency
profiles remain separate; no scope expansion was performed.

## Initial inventory and source proof (before the authorized publication)

[Release inventory](m0-14-delivery-recovery/release-inventory.json) distinguishes
workflow success from actual publication. Only a72fb5ba…(V1/schema1/1/1) and
55d86739…(V2/schema1/2/1) have successful emitted canonical publication jobs.
The complete inventory includes skipped callers and the synthetic initial
reconciler. Source0855e6bb…/PR93 is a V1/schema1/2/1 source, but its publication
job was skipped; no actual compatible bundle is claimed. Local package-listing
is403 and S4 absence is not verified. The existing protected publisher can
adopt a verified prior receipt if one exists, otherwise publish exactly this
one source. [Concrete approval request](m0-14-delivery-recovery/publication-request.md).

[Actual OCI readback](m0-14-delivery-recovery/oci-readback.json) verified the known
old and V2 manifests, payload blobs and config descriptors against real receipts
using anonymous **pull-only** access. This does not prove private image access
or S4 authority. [Source proof](m0-14-delivery-recovery/source-compatibility.json)
and [reproduction](m0-14-delivery-recovery/verify_offline.py) establish:

- Owning SQL bytes/hashes exactly match V2: Auth1/Problem2/Submission1, including
  Problem00002_add_content_tracks.sql. Dockerfile, migration executable, catalog
  SQL and prefix-generation inputs are identical at0855 and55d, with pinned
  PostgreSQL15.6/Goose3.30.0. Existing V2 catalog fingerprints are retained;
  comparison to the **actual new package** remains mandatory after publication.
- Both production Kustomize renders pass. Strict V1 has13 images/eight controlled
  workloads and no monitoring expansion. Its public configuration is checked
  against its own hashes; S2 aggregate iseb92ff19…, not the V2 aggregate.
  Exact public dependency pins, including the private MinIO identity, agree.
- Production executor reuse verification accepts byte-identical pinned inputs
  from the actual old canonical receipt and returns203df472…. Existing protected
  publication Environment source/digest match. No privileged executor rebuild.
- New fallback bundle, receipt and built application image digests remain
  **UNKNOWN/PUBLICATION_REQUIRED**. They are not inferred from matching SQL.

## Actual compatible V1 publication — dependency resolved

Owner response **“Approve this exact publication scope”** authorized one all-jobs
rerun of47650595178. Actual attempt2 used compatible main ec92d937…; its21 jobs
succeeded with two intentional skips. Actual owner-delegated canonical-publication
Environment approval was recorded, not an independent technical review. A local
observer initially rejected those intentional skips, restored both flagsfalse,
and was corrected to continue the same pending attempt without a second workflow
invocation. The original observer failure remains recorded.

Actual B source: `0855e6bb8cf66af1484294952048c0170c427dc7`; bundle
`sha256:b79f0f041eb1a6d86015d546371cdd552c5c381e4a2ea63bfd9b040fecd3ad78`;
receipt-body SHA256 `828a29223ad0b12dd8d6e671588f49796ca9958cc0602b4d2dec8eefaf997955`
(509392bytes). Actual V1 has13 images/eight controlled workloads, versions1/2/1.
Its complete SQL/version/catalog package matches C byte-for-byte; historical A
initial SQL and catalog prefixes also match, with only Problem target1→2.
The frozen historical V1 policy **and host reader** accept this actual receipt.
Executor203df472… is reused; canonical C remains unchanged.

[Verification](m0-14-delivery-recovery/bridge-publication-verification.json),
[frozen-reader result](m0-14-delivery-recovery/bridge-legacy-reader-verification.json),
[actual publisher/main/source provenance](m0-14-delivery-recovery/publisher-provenance.json),
and [independent anonymous OCI readback](m0-14-delivery-recovery/bridge-oci-readback.json).
The publisher verified every image and acknowledged conditional S4 receipt
creation. A **separate post-write S4 GET is not claimed**; existing publisher
code uses PUT acknowledgment on new creation. Local S4 data-read authority remains
restricted, and actual App managed-reader receipt retrieval is a genuine live
pre-admission requirement, as for C. No new IAM or token scope was introduced.

Both flagsfalse were read back10:40:22UTC. Both VMs remain deallocated by fresh
read-only ARM inspection10:46:40UTC. B is canonically published and compatible;
it is **not runtime verified** until its future real staging operation passes.
Initial source-proof null fields above are historical, not the current receipt.

## Forward, recovery and rollback sequence — proposed for focused review

Name A=actual a72fb5ba…/7c6b2602… V1(1/1/1), B=actual0855 canonical V1(1/2/1)
after publication verification, C=accepted55d V2/21ed38e2…(1/2/1).

1. Once exact B is independently reviewed, preload only its actual digest into
   `/etc/astracode/activation.json` → `reviewed_forward_rollback` during the quiet
   maintenance, **before starting activation or opening the window**. Preserve
   other entries/fields and original private bytes/modes. `host_services.py` loads
   settings once at process startup; do not edit/restart activation between A/B/C.
   Restore the original file only after stopping activation during final cleanup.
   Quiet-host reader maintenance also precedes opening a new Journal window, while
   retained `in_flight` is stillnull. Preserve all bytes of the old journal.
   A false clean marker does not authorize restart or journal clearing.
2. Before recovery, install only the named poller observation GET rule below;
   establish fresh scoped clients and App/Judge observations on the new boots.
   Opening the window converts the unclean prior operation into required
   reconciliation. Read/bind exact retained operationaff6… and actual owner
   histories. Dispatch fresh protected **recover A, fallback A**, never C for
   that interrupted operation. Confirm old Job termination and unchanged owner
   histories. Expected result is verified A; if actual histories/markers differ,
   stop and inspect. An actual sealed forward-required result requires its own
   separate exact-A forward step on those epochs; do not invent it in advance.
3. Use the exact B binding preloaded under owner authority in step1.
   This records reviewed forward eligibility,
   **not successful runtime history**. Dispatch protected **deploy B, fallback B**.
   Existing Journal supports this same-digest source binding and rejects
   unreviewed B or fallback A. The owning coordinator advances only Problem1→2
   using official Goose and requires matching target/rollback1/2/1. After real
   schema/image/config/readiness/smoke success, the production complete transition
   records B as verified. Do not fabricate that transition or call B a verified
   rollback before it occurs. No down migration to A after Problem2.
4. Dispatch fresh protected **deploy C, fallback B**, using B's genuine verified
   history. C has identical owning SQL/target versions; apply C's own exact
   public templates/config/images and monitoring path. Require actual staged
   output and release-bound operator authority before acceptance.
5. If C fails, close admission and preserve diagnostics/operation. The existing
   explicit reconciliation rules still apply; rollback is a **separately approved
   action** to actually verified B at1/2/1, after required recovery. Retire
   monitoring/operator authority while retaining the telemetry filesystem and
   V1/V2-capable readers. A is no longer schema-compatible. If B fails during
   forward migration, preserve fences/markers and use authorized recovery /
   forward repair at target2; no automatic replacement, down migration or C
   bypass. No rollback drill is added to milestone closure.

The new production-Journal regression proves schema mismatch rejection,
unreviewed B rejection, reviewed admission without fabricated history, and
verified eligibility only after real complete-transition evidence in the unit
fixture. Existing recovery, forward-seal and compatible-rollback suites remain.
It does not claim a live migration or independently reviewed B.

## Minimal host dispositions

| Known blocker | Prepared correction / executable disposition | Remaining live evidence |
| --- | --- | --- |
| Cold boot storage ordering | `telemetry_storage.locked` safely creates root-owned0755 `/run/astracode` before its0600 lock, independently of K3s reset-epochs. It creates/resets no epoch or permit. No unit dependency cycle, fallback mount, reformat or core gate added. | Start corrected unchanged storage unit before protected admission; verify actual UUID/LUN/loop backing, mount ID, attestation≤5s and reserve≥8GiB. |
| Public reader paths under umask077 | Explicit0755 only for public code generations/unit drop-ins. Caller umask and private configuration/data modes unchanged. Reject unsafe roots/symlinks/unknown private generation entries. Quiescence/pending-marker/exact-byte checks retained. | Quiet-host install the new exact archive on both roles and require equal source/package capability with correct role. Existing main installer is not silently changed; bootstrap using the exact reviewed installer from the new archive with its reviewed local imports. |
| Five expired scoped clients | Existing successful CSR/key-preserving method prepared; reuse only each owning host's original private key, entire subject/CN/groups, client-auth EKU, issuer/CA, endpoint/context, RBAC and original file modes. Before submission, render the approved UTC expiry and unique CSR prefix; validate actual issued NotAfter≤approved maintenance cutoff, and verify all five scoped positive/negative cases before use. | Existing originals expired Dec4 and were restored after the attempt. Fresh issuance/install is **REQUIRED**, not PASS. Stop if existing signer cannot honor the bound; no administrative kubeconfig substitution for scoped services. Delete owned CSRs and restore original kubeconfigs after drain. |
| Poller node-observation denial | Source0855 and V2 already contain exact `get` on named `configmaps/node-observation` in App/Judge `release-rollout` Roles. Prepare only an additive same rule **before recovery** with [version/rules-tested JSON patch helper](m0-14-delivery-recovery/poller_observation_rbac.py). Preserve all other rules/subjects/bindings. | Explicit owner authority for this narrow RBAC maintenance is required. Actual GET both named records and existing named Deployment reads must pass; arbitrary ConfigMap GET/list/watch/patch, Secret reads and RoleBinding creation remain denied. Record any already-held creation privilege separately; do not mislabel it as newly granted. |
| Retained unconfirmed drain | Exact new-boot recover A and observed histories; no clean-marker synthesis. Reader install occurs before window opening changes in-flight state. | Actual retained history/Job exit must still match; new recovery run ID, attempt1 and protected approval. |
| Normal shutdown | Fix poller observation prerequisite first, keep scoped clients valid through drain; close admission, authoritative Worker/Submission termination, migration absence, retained Kafka/DB work and real drained marker through existing path. Telemetry flush is not a core drain gate. | Actual normal drain and independent deallocation. Emergency fallback never proves clean drain. |

No new RoleBinding, list/watch, IAM privilege, CA rotation, pipeline redesign,
VM, paid service, monitoring port, NSG range expansion or observability change.
New reader source is `1a8bebcc5e8214e9a048244e06bdd44ccfe9d307` and archive SHA256 is
`79cd19a0d54d553c611828967086ac0fec611f8bdfeab2e4e1fd89fba90f585f` (389120bytes,42unique inputs,51archive members).
[Exact provenance](m0-14-delivery-recovery/reader-provenance.json) records a second
identical rebuild, strict decoding and only the two intended unique production
input changes (each packaged for both roles). The historical8967…/796f1f62…
archive stays byte-identical; no host installation is claimed.

## Complete offline delivery preflight and honest live boundary

| Prerequisite | Offline status / evidence | Before workload admission or acceptance |
| --- | --- | --- |
| Candidate | PASS real V2 receipt validation and OCI readback; original receipt body hash5aa2a9c0… | Read same receipt and exact images using existing authorized App identity/registry credential; no scope widening. |
| Compatible fallback | **PASS actual publication** B/b79f0f04…; strict V1/frozen readers, complete SQL/catalog/config/executor and OCI verification above | Independent exact-B review; actual App receipt/private-image credential check before admission. |
| Migration/rollback | PASS byte-for-byte SQL/build inputs, retained catalogs and production admission regression; proposed B-first sequence | Independent exact-B review and explicit reviewed-forward digest binding; actual DB histories/fences/system ID/recovery point. |
| Host package | PASS installer/storage regressions; deterministic archive/provenance separately retained | Approved quiet-host install; same App/Judge capability, no pending marker, public traversal. |
| Storage / boot graph | Reuse successful actual S2 graph and UUID evidence from PR113; no S3 assumption | Fresh identity/unchanged fragment checks and corrected cold storage start, no allocation/fallback. |
| Certificates / credentials | Five exact existing subjects/owners, CSR workflow and scoped permission cases known; original expiry known. Dedicated browser/server certs remain valid untilDec10 04:11:14UTC. | Renew bounded five clients; actual NotAfter/key/subject/CA/permissions checks. Existing browser CA/key/roster stay private; no new credentials in repository. |
| Poller RBAC | PASS additive patch tests and source-manifest rule identity | Authorized named GET patch before recovery; actual positive and negative checks, no new RoleBinding. |
| Network / browser | Existing corrected App-only TCP443 priority103 source/destination `/32` shape retained privately; same dedicated mTLS and SAN. Actual egress source is volatile and cannot be marked current from the earlier attempt. | Freeze current source hash/rule-plan hash in new owner request, compare exact fields; remove only owned rule and restore original inventory. |
| Protected workflow | Actual main `staging-deploy.yml` has exact JSON `request`, first-attempt-only, native S2 Environment, delivery flag and serialized ownership. Request schema verified offline. | Fresh request/source/fallback/run/action/recovery identities; actual owner approval under new delegation; no reused workflow attempt. |
| Smoke fixture | Existing unchanged protected smoke completed on A in run48230147416, including owning login/catalog/submission/rejudge/RunCode/SSE path. Fixture fields and CLI interfaces inspected. | Reuse designated synthetic fixture and owning APIs; verify current IDs/testcase version and real new C submission-to-persisted-verdict chain, without exposing official cases. |
| Browser script | New [passive S2 script](../../tools/observability/staging-browser.mjs) reuses accepted sign-in/Explore logic without native Docker/grant controls; input/frame regression and JS syntax PASS. Native script is not misrepresented as S2 executable. | Real Editor/non-admin login; both dashboards; exact returned Line and correlation/submission/attempt/event; anonymous datasource query denial; retained cookie and navigation403 after actual grant expiry. Save screenshots/private raw frames, sanitize before commit. |
| Resource/query observation | [Read-only bounded App sampler](../../tools/observability/staging-resource-snapshot.py) uses installed reader mount verification, actual CRI/cgroup/kubelet values, real HTTP/gRPC counters, series and store ingestion. No synthetic workload/proxy controls. CLI/syntax and frozen metric-name checks PASS. Existing browser module import and executable hashes are verified without launch in browser-inputs.json. | Collect start, every≤60s and final samples spanning≥900s, with actual browser views/query timings over the same interval; report component CPU deltas, RSS/working-set, storage/UUID/reserve, OOM/restarts/readiness, series, ingestion progression and per-view query p95≤5s. Missing values fail the corresponding evidence; no capacity claim or deferred30-minute threshold campaign. |
| Shutdown | Exact prior cleanup/deallocation roles and restore set known; original NSG/native11:00 schedules/0700–1100 host policies/flagsfalse retained | Keep ≥20min attended cleanup reserve, fresh scoped clients through normal drain; restore access/certificates/schedules/flags and independently verify both deallocated before cutoff. |

Resource sampling uses one bounded management session that spools private JSONL on App; retrieve complete bytes/hash in bounded chunks after capture, rather than relying on Azure Run Command's truncated stdout. Record actual first/last timestamps and gaps; a missing tail or partial file cannot prove900 seconds. Browser/raw resource artifacts stay private until sanitization.

The sampler/browser are preparation only and have **not** run on S2. Their unit
checks do not establish endpoint availability or acceptance. Prepare future
commands with absolute private paths and parse them before startup:

```text
python3 -B .../reader_install.py build --repo <repo> --source <committed-fix> --output <new-archive>
python3 -B .../reader_install.py install --package <new-archive> --sha256 <new-hash> --source <committed-fix> --role app|judge
python3 -B .../reader_install.py verify --role app|judge
python3 -B .../poller_observation_rbac.py --input <observed-role.json> --output <tested-additive-patch.json>
python3 -B .../staging-resource-snapshot.py --receipt <actual-canonical-C-receipt>
node .../staging-browser.mjs <private-meta.json> <existing-playwright-module> <existing-browser> <private-output>
```

Browser metadata contains exact C source/bundle, actual App IP/SAN/private cert
directory, actual persisted submission/attempt/correlation/message,900 seconds,
actual grant expiry and approved shutdown cutoff. Production persisted message
is `Submission verdict persisted`, not the native synthetic message. Start the
grant only after current C monitoring/observations/roster/proxy checks pass.
Do not run original dated dispatch/CSR scripts with stale deadlines/operationIDs.

## Next bounded operational request — prepared, not authorized

The actual B identities are frozen. Once B and host correction pass review, propose **December9 17:00–19:00UTC**
(December10 00:00–02:00 Vietnam), maximum two pair-hours/USD1 incremental ceiling,
subject to owner choice and fresh rates/current prerequisites. No startup before
16:48:53.359347UTC. Plan: first25min quiet maintenance, up to45min across three
protected recovery/B/C deliveries,25min actual browser/resource/expiry observations,
and final25min normal shutdown/independent cleanup. Stop new deliveries if≥15min
observations plus20min cleanup no longer fit. No automatic replacement session.

[Concrete consolidated request](m0-14-delivery-recovery/s2-authorization-request.md)
now includes actual B/C receipts/images, exact new
reader archive, narrow RBAC patch, five certificate deadline/subjects, current
source-restricted443 plan, old operation/history binding, protected Environment
delegation, bounded operator session, temporary schedules/window, normal drain
and separate emergency deallocation. Request a certificate maintenance cutoff
that leaves restoration/deallocation time; remove only owned CSRs. Do not use
expired previous operational approvals, infer billing from retail estimates, or
claim current eligibility from the dated power read alone.

## Verification

Baseline `make test-quick` PASS at93dd209e… and final full `make test` PASS (all module tests/vet/race, JWK, website typecheck/tests/build, Compose and strict OpenSpec). Original two regressions fail before
the corrections and pass afterward. Complete lifecycle suite97 tests PASS with
one intentional container-only skip; release suite40 PASS; browser input/frame
and prior browser-completion tests2 PASS; strict OpenSpec15/15. Actual command
outputs/exit statuses, final source-bound package and exact-head hosted results
are retained alongside this report. Runtime/native/container/cloud tests were
not run. Scope does not close Task6.2 or any historical M0-13 failed/deferred
obligation. No archive until genuine canonical S2 acceptance and required review.

Exact-source implementation checkpoint46de835ca4656e63fb2a96685db09dd7f609a117 has19
hosted successes/three intentional skips and17/17 required passes. Actual checkout
log confirms tested merge3f1c5dcd5dfb577dd006b37d20499caaac08dcca. Subsequent
publication evidence/operating-request reconciliation changes documentation only;
current exact-head hosted status is separately recorded in the PR.

Original0855 attempt1 CI artifact ID15988067016 returnedHTTP404 when read after
the explicitly approved all-jobs rerun. Its original metadata/hash remain retained;
no original ZIP-byte backup or guaranteed GitHub artifact preservation is claimed.
No manual artifact deletion occurred. Current attempt2 provenance is preserved
separately; all committed accepted native/PR113/reader evidence remains intact.
