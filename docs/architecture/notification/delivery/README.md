# R10 — Disabled Foundation delivery implementation

Historical M0-13 V1 and merged M0-14 V2 releases retain their exact accepted contracts. The earlier,
unmerged R10 source used the V2 media type for a different Notification-only inventory; that provisional
meaning collides with M0-14 and is **not** the merged V2 contract. The Orchestrator explicitly reassigned
V3 Platform compatibility and Foundation reconciliation to Codex1 and authorized source-only runtime Apply
at Foundation checkpoint `823d6243c160ac4ad94ae26244809b5cd42cf99a`.
[Accountable technical disposition](https://github.com/nvawntien/astracode/pull/95#issuecomment-7592242984)
accepts the existing independent technical-PASS direction `33ddf57a`; implementation requires its own exact-source
independent review and protected Gate 2. Historical manifests, receipts and resource authority remain unchanged.
The Notification-owned [Dockerfile](../../../../services/notification/Dockerfile) and exec probe are prepared;
[staging-only workload](../../../../infra/kubernetes/overlays/staging/notification.yaml) is registered only in
the existing protected staging render. It remains inactive and must never be applied through a separate path. Normal Foundation staging remains mandatory.

<a id="proposed-v3-compatibility-contract--review-required"></a>

## V3 compatibility contract — source Apply authorized

Baseline: merged develop `55d867396df0a3d3a1d5d6f961d7ed1f860d9214`, plus the reviewed R10 intent.
This is a **NON-BREAKING extension** for existing V1/V2 readers and artifacts: their validation branches,
exact inventories, capability proofs and immutable receipts remain unchanged. V3 is a new explicitly selected
format, not reinterpretation of provisional Notification V2, monitoring V2 or a historical source manifest.
The ten PR95 runtime conflicts are reconciled under this source-only authority. PR104 adoption remains its own
source-pinned integration operation; no migration promotion or managed activation follows from reconciliation.

| Contract | Media type | Exact image inventory | Exact database owners | Verification |
|---|---|---|---|---|
| V1, historical | `application/vnd.astracode.release.v1+json` | Existing 13 images / six applications | auth, problem, submission | Existing V1 checks/receipt semantics unchanged |
| V2, merged M0-14 | `application/vnd.astracode.release.v2+json` | V1 plus alloy, victorialogs, prometheus, grafana: 17 images | Same three | Existing monitoring lock/plugin, reader, CI and native acceptance semantics unchanged |
| V3 | `application/vnd.astracode.release.v3+json` | Exact V2 inventory plus notification-service: 18 images / seven applications | Same three plus notification | All V2 verification plus Notification module/contracts/image and fourth-owner catalog/schema/disabled-stage evidence |

V3 rules for the existing Python policy/catalog implementation, not a parallel schema framework:

1. Dispatch on the explicit OCI `artifactType`/layer media type. Preserve OCI `schemaVersion: 2`.
   V3 requires exact integer `payload.contract_version: 3` and matching CI `contract_version: 3`.
   Reject missing/boolean/string/future version, descriptor/layer/payload/CI mismatch and attempted downgrade.
   Do not infer a format from filenames, image count, installed database count or inventory contents.
   V1/V2 missing-field/validation behavior remains exactly as merged, rather than retroactively imposing V3 fields.
2. V3 images are exactly website, auth-service, problem-service, submission-service, judge-worker, go-judge,
   envoy, postgres, redis, kafka, kafka-init, minio, migrate, alloy, victorialogs, prometheus, grafana,
   notification-service. Preserve every existing digest/source/executor/derived-Grafana/plugin-lock check.
   Mixed Notification-only V2, partial monitoring, missing/extra images or mismatched source/provenance reject.
3. `versions` and catalog evidence have exactly auth/problem/submission/notification. Notification retains
   database schema **2**, frozen Goose00001/00002 and their source/prefix/catalog hashes. Release format V3
   is unrelated to the unpromoted Moderation schema3 candidate. Migration/runtime identities, TLS, serialized
   coordinator, writer fence and all historical owner-prefix validation remain mandatory; no runtime DDL.
4. V3 CI receipts bind the exact source/run/attempt and the existing V2 check set plus `notification-contracts`.
   The Go check includes Notification; image evidence includes its immutable image. Existing observability
   checks remain inside their owning jobs, with pkg-only wire composition unchanged. Legacy success cannot
   satisfy V3 merely by appending a version field. No placeholder hosted review, build or migration evidence.
5. Preserve all V2 monitoring configuration, workload and admission predicates. Add Notification only to the
   existing **S2 staging** workload inventory; its image/catalog remain explicit in V3 metadata. No Notification
   workload in S3/testing or production, no public Service/Ingress/route, business listeners or managed worker.
   A V3 S3 metadata/render must retain its existing non-Notification workload set and fail execution admission
   if its required four-owner migration/security prerequisites are unavailable. Nothing here grants that execution.
6. Reuse the protected reader-package/capability mechanism. Current package manifest/capability **format 2**
   explicitly lists V1/V2/V3 and the exact combined file inventory. Retain the existing format1 V1/V2 validation
   path and historical package identities; do not globally change `FORMATS` so old exact manifests fail.
   Old V1/V2-only executors reject V3 before mutation. V3 admission requires independently verified installed
   App/Judge reader files, capabilities and complete transition evidence; no partial installation or stale cache.
7. Publisher, reconciler, catalog, activation/rollout, promotion and rollback must agree on that dispatch.
   Preserve OIDC, immutable source/main workflow pins, human environments, permit/lease fencing, S2/S3
   separation and monitoring readiness/retirement. New main executor/publisher pins require their own protected
   review and transition authorization; this proposal neither supplies a new pin nor activates a flag.
8. A V3-capable executor continues to validate historical V1/V2 artifacts exactly on their eligible
   three-owner targets. This does not authorize deploying a three-owner artifact on a four-owner target.
   V3 uses a separately reviewed **V3 fallback with the same exact four-owner target map**, including the
   first V3 deployment. Direct mixed-format V2-to-V3 fallback and V3-to-V2/V1 rollback are unsupported and
   reject before mutation. Recovery to older business behavior must use a newly reviewed V3 release retaining
   the fourth owner, not relabel an old receipt. The admission/recovery sequence below is mandatory.

| Reader / action | V1 target | V2 target | V3 target |
|---|---|---|---|
| Historical V1 executor | Existing eligibility | Existing rejection | Reject before mutation |
| M0-14 V2 executor/capability | Existing eligibility | Existing exact eligibility | Reject before mutation |
| V3 executor with verified capability | Same historical validation | Same monitoring validation | Exact 18-image/four-owner/V3 receipt and admission checks |
| Four-owner V3 target rollback | Reject direct three-owner target | Reject direct three-owner target | Exact four-owner fallback, compatible histories, existing fencing |

### First V3 admission, failure recovery and backward boundary (V3-R01)

The existing activation_record candidate/fallback equality and managed coordinator rollback/target/package
checks cannot accept a three-owner V2 fallback for four-owner V3. **Keep those equality protections.** The
smallest compatible transition uses the existing separately reviewed forward-fallback mechanism rather
than adding synthetic versions, receipt conversion or a permissive mixed-owner branch.

1. Prepare two real immutable V3 releases: candidate and independently reviewed fallback. Both have the
   full18-image/four-owner inventory, exact own-source CI/provenance and approved executor identity; both
   keep Notification disabled. The fallback may preserve the prior business behavior but is a new V3
   build/receipt, never the old V2 bundle with an added field. Its eligibility must come from actual verified
   history or the existing explicit reviewed_forward_rollback authorization. First-V3 startup must not claim
   it was previously deployed. Candidate/fallback have identical exact four-owner schema target maps and
   SQL-file/prefix/catalog bindings. At initial transition the original three owners' versions/bytes remain
   unchanged; Notification targets actual reviewed schema2. Require the identical migration package where
   the existing S3 rule requires it; nothing here authorizes S3 deployment.
2. Before admitting the operation, independently authorize the existing managed bootstrap for notification_db
   and its owner/runtime/control roles/TLS. Missing database/control state rejects admission; the migration
   coordinator must not silently provision it. Observe all four real databases, target system identity,
   advisory locks, role grants, retained markers and prefix/catalog hashes under the existing fencing rules.
   A new Notification database may report actual empty prefix0 only after its empty catalog/control/history
   is verified. That observation belongs to the current operation; it is never appended to the V2 release's
   three-owner map or receipt, and absence is not fabricated as version0 or2.
3. Bind the operation's candidate target map and rollback map to the two V3 manifests: both equal the four
   migration-package targets. Keep prior V2 history as immutable prior verification, not an eligible fallback
   for this operation. The observed pre-migration four-owner map may differ only along verified package
   prefixes (for example Notification0 to2); all existing marker/source/lease/epoch/deadline checks apply.
   The serialized coordinator migrates and verifies every owner before any candidate or fallback startup.
   No migration is deemed complete merely because all three historical services remain healthy.
4. If admission or preflight fails before mutation, keep the previous verified release/history intact and
   grant no new startup. If migration outcome is uncertain or Notification is at an intermediate prefix,
   retain markers and closed admission; reconcile the exact attempt/observed histories under the existing
   separately authorized recovery action and confirmed old-Job termination. A non-target recovered map
   remains forward-required. Neither an old V2 startup nor a fabricated four-owner success can clear it.
   After all four targets/catalogs/grants are verified and migration writers fenced, failed candidate startup
   may select only the approved same-map V3 fallback through normal rollback admission. The fallback must
   independently pass current readiness/no-effects/monitoring checks; selection is not success evidence.
5. After the first successful V3, retain the real fourth database and its history even during rollback or
   emergency shutdown. Direct V3-to-V2/V1 deployment is denied because its owner map differs; disabling
   Notification or merely retaining its database does not make a three-owner receipt compatible. Roll back
   via an eligible same-map V3 fallback, or separately review a new V3 recovery release retaining all owners
   and backward-compatible shared schemas. No Goose Down/drop, altered historical V1/V2 validation, or
   automatic legacy fallback. A future genuine cross-owner transition would require separate focused
   architecture/Platform authorization and is outside this correction.

Required tests in the existing activation_record/coordinator suites: V2 candidate+V2 fallback unchanged;
first V3 candidate+V2 fallback rejected; two exact V3 maps admitted only with actual fallback review;
missing Notification database rejected; verified empty prefix0 versus missing/forged history;0-to2 success;
partial prefix1/uncertain commit retaining forward-required state; failed rollout selecting only the approved
V3 fallback after complete target verification; V3-to-V2 denial despite a retained database; new same-map V3
recovery eligibility; changed shared-owner SQL/version/catalog or mismatched fallback rejected. Historical
V1/V2 receipts remain byte-identical. Explicitly test that BOTH a requested legacy candidate and its
requested legacy fallback can each have matching three-owner maps while the actual retained target has
four: admission still rejects. Pairwise equality of the requested artifacts cannot replace verification
of the retained target's owner set/history. These are required future tests, not executed acceptance.

### Single approved executor and monitoring-retirement invariants

The release OCI digest, privileged `go-judge` image digest, reader-package SHA256 and pinned main workflow
revision are different identities. V3 changes no authority by equating them. `release_catalog.Catalog` keeps
its **single** configured `approved_executor` comparison for every format; neither a reader upgrade nor
an old verified receipt authorizes a second privileged image digest. Preserve the existing canonical
`reusable_executor` path: verify the original source/receipt/registry identity and byte-equal sandbox
Dockerfile, reuse that approved image rather than rebuilding/relabeling it, and require candidate AND
rollback releases to match the currently approved digest. Historical releases with another digest retain
their existing rejection; V3 does not make every old release eligible. A required digest transition is a
separate Platform approval through existing protections, never a digest allowlist or catalog exception.

Preserve M0-14's distinction between core readiness, logical telemetry retirement and physical detach:

- Exact media dispatch identifies V2 and V3 as monitoring-bearing. Update all owning telemetry/operator
  format consumers consistently after review; a forgotten `!= V2` branch must not retire valid V3 monitoring.
- Core verification becomes durable before telemetry activation. Monitoring failure cannot revoke verified
  core permits, change authoritative drain, block emergency shutdown or create a new core dependency.
- Closing admission drops telemetry renewal/operator authority through existing bounded control; signed
  telemetry permits expire within the existing five-second maximum. A format switch, zero replicas or
  logical `retired` status is not physical quiescence/detachment evidence.
- Retain the separately authorized root `telemetry_retire` maintenance protocol: durable retiring marker,
  closed templates/operator grants, zero Pods and non-exited CRI containers (including Grafana init), permit
  expiry, verified mount identity, ordinary unmount and independent loop-detach/absence. Uncertainty keeps
  the marker and requires reconciliation. Retain backing image/UUID/data; no forced/lazy unmount or deletion.
- Physical detach remains separate maintenance, never inserted into ordinary core startup/drain/emergency
  paths. Preserve the current identity/mount/permission/operator restrictions when preparing format2 readers.
  New monitoring readiness needs fresh current-operation image/config/container/storage evidence; old V2
  readiness or a retirement receipt does not attest V3 activation. All actual maintenance/staging stays gated.

Add focused tests for same approved executor reuse across V1/V2/V3, candidate/fallback mismatched digest,
reader capability versus executor identity confusion, preserved non-monitoring core progress during telemetry
failure, V3 monitoring dispatch, old operator-session invalidation and retired-versus-detached uncertainty.
The exact-source CI/review evidence below distinguishes executed regressions from separately gated native and staging acceptance.

### Implementation and verification surfaces

These are the accepted implementation boundaries. The candidate diff and exact-source verification record identify
which files changed; unchanged transitive consumers retain their tests. Keep one shared version dispatch and
existing runner/pipeline; do not patch each feature branch with divergent policy.

| Obligation | Exact existing files for the focused correction |
|---|---|
| Explicit format sets, producer and consumer agreement | `infra/azure/lifecycle/release_profile.py`; `scripts/release/policy.py`, `build.py`; `infra/azure/lifecycle/release_catalog.py` |
| Catalog/reconciler/delivery/promotion admission | `scripts/release/catalog.py`, `delivery.py`, `promotion.py`, `verify_receipts.py`; `infra/azure/lifecycle/activation_record.py` (retain exact owner-map/fallback protections); `.github/workflows/reconcile-releases.yml`, `release-candidate.yml`, `promotion-eligibility.yml` (update only where immutable execution/receipt dispatch requires it) |
| CI source/format and full required check inventory | `.github/workflows/ci.yml`; preserve the independent shared-CI handoff3e16d2f0 and all protected checks |
| Verified executor package/capability transition | `infra/azure/lifecycle/reader_package.py`, `reader_capabilities.py`, `reader_install.py`, `package-app.sh`, `activation_record.py`, `app_rollout.py` |
| Monitoring dispatch, retirement and operator boundaries | `infra/azure/lifecycle/telemetry_runtime.py`, `telemetry_retire.py`, `telemetry_storage.py`, `operator_access.py`, `observer_proxy.py`, `node_agent.py`; audit existing logical/physical retirement separately and change only required format dispatch |
| Guarded combined workloads and separate secret delivery | `infra/azure/lifecycle/authority.py`, `kube_rollout.py`, `permits.py`, `runtime_secrets.py`; never make monitoring credential delivery a prerequisite for core secret delivery |
| Fourth owner, prefix/catalog and managed admission | `infra/postgres/managed/bootstrap-host.py`, `coordinator.py`, `package-prefixes.sh`; `infra/azure/lifecycle/configuration.py`, `migration_job.py` are audited consumers, changed only if a discriminator is needed. Frozen SQL/migrations are not rewritten |
| Staging render/disabled Notification and monitoring preservation | `infra/kubernetes/overlays/staging/kustomization.yaml`, `infra/kubernetes/tests/check-render.py`; existing `notification.yaml` stays inactive and existing monitoring patches/resources remain |
| Existing regression suites to extend | `scripts/release/test_policy.py`, `test_package.py`, `test_delivery.py`, `test_verify_receipts.py`, `test_observability.py`, `test_notification_release.py`; `infra/azure/lifecycle/test_reader_install.py`, `test_observability.py`, `test_rollout.py`, `test_activation_record.py`, `test_migration_job.py`, `test_notification_foundation.py`, `test_telemetry_retire.py`; existing managed/Kubernetes checks |

Required focused cases: unchanged V1 and V2 positive/negative artifact and receipt fixtures; V3 complete
canonical/rehearsal metadata with exact target-specific workloads; each missing/extra image/owner/check;
wrong media/layer/payload/CI version and source/run; forbidden Notification-only provisional V2; old-reader
V3 denial; partial/stale/tampered format2 capability denial; package containing complete monitoring plus
Notification files; preserved monitoring-secret independence; migration-before-start and wrong catalog/schema/
role denial; zero-replica/default-disabled render; safe compatible rollback and unsupported backward transition.
Test historical receipts as immutable fixtures, never regenerate them to fit integrated source. The separate
Codex1 synthetic-CI fixture correction must preserve its real runtime source guards and historical bindings.

Independent ChatGPT technical contract review **PASS** at33ddf57a50c85560b220e9945e6bebb4836a4e4d,
supplied by the Orchestrator, resolves V3-R01 within this scope. The explicit legacy-pair/retained-four-owner
negative case above is required during implementation. This is not a formal GitHub review or Platform
acceptance. Accountable Codex1 Platform/release-owner review remains mandatory before shared runtime Apply.
Historical V1/V2 artifact validation/receipts and all execution/managed/lifecycle gates remain unchanged.

### Focused review and execution boundary

Orchestrator approval covers this V3 direction/preparation only. Codex1 as M0-14/Platform release owner and
an independent technical reviewer must review this exact contract and file scope before shared runtime Apply.
No owner agreement or PASS is supplied here. Keep PR95/104 runtime conflicts unresolved meanwhile; members
may independently adopt Codex1's reviewed common CI-fixture correction without importing R10.

After source authorization, implement/test the shared dispatch once, reconcile the ten conflicts against the
verified develop baseline, inspect all actual changed paths and obtain focused implementation review.
Historical successful SQL/image receipts remain historical: assess changed executable/catalog/build inputs
before reusing any evidence, and request only genuinely needed new bounded resources. All normal Foundation
Gate2/merge/staging/archive/postmerge/F-READY gates, protected executor transition and activation controls remain.

## Exact approval scope

The bounded Platform/release-owner contract extension is authorized within F08/F09, coordinated with M0-13 and M0-14.
It changes no business behavior, topology, delivery plan, feature-child ownership or managed activation policy.
The Orchestrator independently accepted the bounded scope at b058120 and now authorizes source implementation:

| Owning surface | Required reviewed change and acceptance |
|---|---|
| `scripts/release/policy.py`, `build.py`, release tests and CI image matrix | Add `notification-service` to exact image/application inventories; exact Git-archive source build, Go1.25.8/amd64, pinned base, OCI revision/source/created identity, reproducibility check and registry digest verification. Add owning Notification schema2 and catalog fingerprint; reject missing/extra/incorrect image or migration evidence. Do not reinterpret a six-image receipt as seven-image evidence. |
| Protected `release-candidate.yml` reusable CI/OpenSpec references | Advance to a reviewed main commit that actually checks/builds Notification; preserve required checks, human review, OIDC, immutable provenance, publisher identity and release-admission rules. No bypass or mutable workflow reference. |
| `infra/postgres/managed` bootstrap/owner/runtime-login, prefix packager/coordinator/catalog | Add `notification_db`, non-login `notification_owner`/`notification_runtime` groups and scoped migration/runtime login provisioning through existing secret workflow. Package Goose00001+00002 with exact source/catalog hashes. Runtime has only reviewed DML/read-version grants, no CREATE/DDL/Goose mutation, owner membership, cross-service grants or public access. Preserve existing three owners and writer fencing. |
| Notification startup-role verifier | Reviewed extension to recognize the managed `notification_service` login's exact `notification_runtime` membership, while preserving all current privilege/version checks and isolated local fixture identity. Current `notification_app` equality is intentionally insufficient for the managed role model; do not silently relax it. Test unexpected membership/owner/DDL grants fail closed. |
| `infra/kubernetes` staging overlay, jobs, node permits/launch guard, connections/network policy, release configuration inventories | Register staging-only disabled workload on existing app node; one replica only during separately authorized staging, no base/production activation. Integrate existing suspended migration Job and writer lease before startup. Supply guard/permit mounts and admitted source/digest/identity, no bypass entrypoint. Nonroot/read-only root, 50m/64Mi requests, 1CPU/512Mi caps, no service token. No public Service, Ingress, gateway route or business listeners. DB-only restricted egress plus existing platform necessities. |
| Platform secrets/identity | Secret references only, approved runtime-role credential injection and verified PostgreSQL TLS/CA/hostname. No credentials or fixture passwords in image, YAML, argv, logs or evidence. Distinct migration/runtime identity. No new SMTP/Kafka/Auth/Contest/Problem credentials or permissions needed for this disabled stage. |
| Protected staging/lifecycle, rollout/smoke/rollback tests | Extend existing immutable release/render/bundle inventories and guards. Run the Notification assertions below with an explicitly authorized environment/window; record actual result, source, release digest, migration prefix/catalog, pod imageID and scope. Retain all existing service smoke assertions. |

This is the explicitly authorized bounded source extension through the existing protected release pipeline. No standalone kubectl/Compose
Notification staging route or additional unmanaged publisher is proposed. M0-13 tests must reject stale exact
inventories and validate Notification-aware release/rollback behavior. Other agents' worktrees are untouched.

## Offline package verification now

`python3 scripts/notification/check-packaging.py` validates Dockerfile/candidate safety and performs two clean
CGO-disabled executable builds with byte equality, including the schema+health exec probe. It does not start a
container, access a database, publish an image or validate managed readiness. The Go base index is pinned to
`sha256:8e02eb337d9e0ea459e041f1ee5eece41cbb61f1d83e7d883a3e2fb4862063fa`; registry metadata was read with
`docker buildx imagetools inspect golang:1.25.8-alpine --format '{{json .Manifest}}'`. No image was run in the original correction window.

Prepared image check, to run in approved hosted build verification after release-owner review:

```sh
# Use a clean git archive of the reviewed exact source, never a dirty local context; do not push.
docker buildx build --platform linux/amd64 --push=false \
  --build-arg VERSION=sha-<source-sha> --build-arg COMMIT_SHA=<source-sha> \
  --build-arg BUILD_TIME=<source-commit-UTC-time> --build-arg SOURCE_DATE_EPOCH=<commit-epoch> \
  --file services/notification/Dockerfile --output type=oci,dest=<temporary-oci-path> <sealed-source-directory>
```

Verify the OCI config entrypoint/nonroot user/labels, amd64 executable and trust-store presence, source tree
hash, migration bundle identity and reproducible config/layer identity for fixed source/time/toolchain. Hosted
publisher adds its existing provenance and verifies pushed immutable digest; a local binary match is not that
proof. Actual current source build evidence is recorded in the Foundation progress/verification checkpoint. No migration or image registration is inferred.

## Authorized future staged smoke

1. Verify admitted immutable release contains the Notification image and owning migration catalog at schema2;
   verify actual running pod imageID, protected source identity, rollout writer lease and guard permits.
2. Existing migration-before-start Job succeeds with Notification-only reviewed migration credentials. Runtime
   schema2 check succeeds; reject wrong version, owner/extra-grant identity and unverified TLS. Exec health probe
   checks local `/healthz` plus current read-only schema/role readiness within4s; no public route exists.
3. Assert all business capabilities disabled and no consumer/scheduler/SSE/SMTP/reminder goroutines, exposed
   API listeners or outbound business connections. Record sanitized baseline/after counts and recipient-version
   sums for all11 owning tables over a bounded observation interval. No synthetic business effect is injected.
   No table effects or email attempts; existing Auth/Submission smoke remains successful. Health alone is insufficient.
4. Exercise SIGTERM under admitted shutdown window: application budget5s, pod grace10s, no force-kill, no effects;
   verify failed readiness after schema/role invalidation using controlled isolated staging evidence only.
5. Preserve exact release/source/schema, health/no-effects/shutdown and existing-service regression receipts;
   independent staging acceptance is required before archive and F-READY. Fixtures are not staging receipts.

## Rollback and cleanup

Use existing protected rollout/writer-fence/rollback workflow only. Quiesce and scale Notification to zero,
revoke launch permits, verify no running attempt/effect worker, restore admitted previous workload/config and
leave owning data/migrations intact. Old schema1 binary must refuse schema2; do not force it to start or auto-run
Goose Down. A reviewed forward fix or compatible image is required. No database destruction, role deletion,
credential rotation or shared-service scale change is implied. Clean only authorized temporary smoke artifacts;
retain sanitized lifecycle evidence. No Azure resource startup, provisioning, deployment or activation authorized.

## Focused dependency review packet

Historical decision: **Review this dependency first**. The subsequent independent scope PASS and Orchestrator
resume instruction authorize implementation within F08/F09. R09/R11 remain accepted; no local SQL window is renewed.
Architecture/source review does not constitute actual staging, certificate, managed-role or readiness acceptance.

Concrete files with hard-coded inventories/bindings that need coordinated modification under that approval:

- Image/release: `.github/workflows/ci.yml`, `.github/workflows/release-candidate.yml`,
  `scripts/release/build.py`, `scripts/release/policy.py`, `scripts/release/test_package.py`,
  `scripts/release/test_policy.py`, `infra/azure/lifecycle/release_catalog.py`.
- Managed owning DB/migrations: `infra/postgres/managed/bootstrap.sql`, `owner.sql`, `runtime-login.sql`,
  `package-prefixes.sh`, `coordinator.py` (all in that directory), plus owning-role/catalog tests in
  `infra/postgres/managed/tests/check-fence.py`. Keep official Goose versioned sources in
  `services/notification/migrations/`; no runtime DDL. Extend the existing prefix/catalog, not a second Job.
- Runtime secrets and guarded workload: `infra/azure/lifecycle/runtime_secrets.py`, `permits.py`, `node_agent.py`;
  `infra/kubernetes/base/node-permits.yaml`, `admission.yaml`, `connections.yaml`; staging overlay
  `infra/kubernetes/overlays/staging/kustomization.yaml` and a new staging-owned Notification workload/ServiceAccount
  manifest there. No Notification object in testing/production overlays, no public Service/Ingress.
- Owning verifier: `services/notification/internal/adapter/outbound/persistence/postgres/schema.go` and its tests,
  adapting exact managed role membership without weakening current local or managed privilege checks.
- Rollout/smoke evidence: `infra/azure/lifecycle/app_rollout.py`, `smoke.py`, `test_rollout.py`, `test_smoke.py`,
  `test_migration_job.py`; `scripts/release/test_delivery.py`, `test_verify_receipts.py` and
  `infra/kubernetes` admission/render/guard tests as identified by the platform owner.

Dependency review must additionally inspect existing `infra/postgres/managed/Dockerfile`, `catalog.sql`,
`bootstrap-host.py`, `drain-login.sql`, `fencer-login.sql`; `infra/azure/lifecycle/configuration.py`,
`migration_job.py`, `authority.py`, `kube_rollout.py`; `infra/kubernetes/base/jobs.yaml`, `kustomization.yaml`,
network-defaults and node-guard bindings; `.github/workflows/staging-deploy.yml`. Some consume inventories
dynamically and may need only regression evidence. Do not edit them merely because they appear here. Final
review must distinguish exact modifications from unchanged transitive contracts before implementing.

M0-13 compatibility: retain the same immutable source/OCI catalog, protected main reusable executors, release
admission, app node, launch-guard/permits, writer lease and protected staging workflow. Existing application
images, public routes and executor topology remain unchanged. M0-14 compatibility: add a fourth **owning**
prefix/catalog/identity through the same serialized migration coordinator, schema fingerprints and restricted
runtime-role protocol. Preserve writer fencing, drain and catalog rollback checks for existing owners; an
additive owner must not silently invalidate an old release receipt or authorize a schema1 image against schema2.
The platform review must decide backward compatibility/receipt-version transition explicitly.

Committed-ref conflict assessment (read-only, no other worktree entered): develop
`0855e6bb8cf66af1484294952048c0170c427dc7`; open M1-13 PR89 head
`3ce3892b413344bd6d76ca0122c281afe1d70165` owns relay/publication scheduling and may alter owning migration
assumptions; its runtime implementation is not taken over. M1-03 PR92 head
`06e83ee637bf62e40c770d76bb17528cd64280ab` owns guarded staging content activation. Observability PR84 head
`0117fddb05f1fde2bb357d7fc60fc9146899cf45` may overlap shared lifecycle/config/logging surfaces. Coordinate shared
platform files and resource windows before writing/running anything; absence of a textual conflict does not
prove migration/release compatibility. Current committed file-list comparison finds no shared platform file in PR89, an actual
`infra/postgres/managed/tests/check-fence.py` overlap with PR92, and `.github/workflows/ci.yml` overlap with PR84.
Re-fetch and compare exact committed file lists at approval/implementation.

Scope review has passed. Source acceptance requires review of the bounded file/inventory and receipt-compatibility changes, one accountable
platform integrator, validate offline exact-source image build/catalog/role/render/guard/smoke/rollback tests,
then independently review those changes and exact-head CI. Only a later explicitly authorized staging window
can produce the health/schema/no-effects/shutdown and existing-service evidence above. Source evidence is recorded separately from those future runtime results.
Foundation staging/archive and F-READY remain pending. DEV-READY has separate limited local approval.

## Verified V3 source and historical transition notes

Reconciled source `5060de6ca718474ac9f20cfd253e99fe3b06f3cc` passed actual
[CI48591974646](https://github.com/nvawntien/astracode/actions/runs/48591974646) and
[strict OpenSpec48591974850](https://github.com/nvawntien/astracode/actions/runs/48591974850).
The tested merge is `856170d4aa934442888da31b0107a5b37b0471ae` into develop `9b3c1f7c`.
Actual hosted `make test-quick`/`make test`, V3 release checks and lifecycle/reader regressions pass.
Ten protected-filesystem tests are explicitly skipped on the unprivileged runner; this is not native
installation acceptance. [Independent Codex10 technical PASS](https://github.com/nvawntien/astracode/pull/95#issuecomment-7592830408)
closes QA01–QA03 at this exact source. Required cross-tool/human Gate2 remains separate.

Current reader encode/build and `reader_install.py build` default to complete **format2**. Explicit
format1 emission rejects current source that requires unavailable V3 dependencies. Genuine historical
format1 packages retain exact validation/decoding; the archived actual package and current format2 both
pass isolated packaged-module imports. This neither installs readers nor promotes protected executor pins.

The Notification-only V2 prose below records the earlier R10 checkpoint. It is historical and is superseded
by the explicit combined V3 contract above; it must not be used to reinterpret the merged monitoring V2.

## Version transition and execution gates

v1 has no contract_version field and keeps its original OCI media type, six images/three owners, nine CI
aggregates and both original environment inventories. v2 explicitly declares contract_version2 in CI and
release, uses application/vnd.astracode.release.v2+json, requires the Notification contract aggregate, image,
schema2 files/catalogs and a staging-only runtime inventory. Mixed profiles, extra/missing images/owners,
unknown versions and Notification in S3 workload inventory fail closed. Old immutable receipts are unchanged.

The existing protected-main reusable CI/OpenSpec pins remain unchanged: this instruction does NOT activate
a new executor. An old pinned CI cannot emit v2 evidence and the new publisher refuses Notification source
with v1 CI. Promotion of the reviewed platform package/main executor and its immutable workflow pins is a
separate Orchestrator action; no mutable ref or alternative publisher is introduced.

Managed preparation uses bootstrap-host --contract-version2, the existing serialized coordinator/one-use Job,
exact runtime grants and verified TLS. Staging references postgres-server-tls and postgres-public-ca; certificate
issuance/secret delivery and libpq service bindings are not provisioned here. Notification login must inherit
only notification_runtime, own no tables and have no owner/DDL/Goose mutation privilege. No external SQL/FK.
Migration image builds generate catalog prefixes using PostgreSQL; that additional resource-sensitive build
requires its own authorized window and is NOT implied by the Notification application OCI build.

First v2 staging requires an explicitly reviewed schema-compatible v2 fallback. A historical three-owner v1
release is not a valid rollback after four-owner migration. Existing fallback/schema/writer-fence protection
remains in force; no automatic Goose Down or database destruction.

The staged smoke uses only the fixed read-only exec command, protected by CONNECT admission, exact Pod/
source identity and restricted poller authority. It compares counts/fingerprints for all11 owning tables, then
exercises Kubernetes SIGTERM while retaining the existing launch guard's stricter one-second child grace.
Revoking before SIGTERM would prove only forced fencing and is therefore not used as clean shutdown evidence.
Positive CRI exit0, bounded shutdown, restart and unchanged state are required; any failure closes admission.
The ordinary existing Auth/Problem/Submission/Judge smoke still runs first. Offline fixtures prove none of this
against a real API server, certificate, managed database or physical process; actual staged receipts remain mandatory.

## Actual application-package and managed-role evidence

At source `44923851af385232a2c67440828286413dcae732`, the application image passed two exact-source
OCI exports with identical manifest/config/layers, nonroot amd64 executables and trust store. See the
[application image receipt](../evidence/add-notifications-core/notification-image.json). No image ran or was
published. The later source8467baca migration-image/catalog-prefix build passed in95s under its separate authorized
window; see [actual image receipt](../evidence/add-notifications-core/migration-image-verification.json). Historical application-image evidence is unchanged.

The separately authorized corrected managed-role run passed the valid grant case and eleven negative cases
in11.395983s including independently verified cleanup; observed one1CPU/512MiB/tmpfs-only container. See
[the receipt](../evidence/add-notifications-core/managed-sql-run-2.json). It used local SET ROLE and does not
prove managed login/TLS, secret provisioning or migration-coordinator operation. The subsequent ADMIN OPTION guard is covered separately by source8467baca
[managed run3](../evidence/add-notifications-core/managed-sql-run-3.json):13/13 cases PASS in25.676989s
including independently verified cleanup. Earlier source receipts are not reused for changed source. Frozen member schema2/interfaces/REST r1 remain unchanged.

The Orchestrator released M0-14 for the completed bounded Notification window. All successful Foundation
resource authorizations are consumed; cleanup and lock release were independently verified. Do not rerun
them. Formal protected review/merge, executor/package promotion and actual staging/managed acceptance remain
separate; DEV-READY continues under its existing limited approval.

## Prepared bounded staging session — not execution authorization

The accepted technical Foundation checkpoint is f437e1b6; receipt-only metadata updates require exact-head CI.
The protected develop ruleset still requires an eligible independent approval including last-push approval,
resolved review threads and required technical checks. Cross-tool review provenance must be recorded honestly.
No merge authorization or formal GitHub approval is implied by the accepted technical closeout.

After protected merge/postmerge CI, request release-owner approval for the reviewed immutable V3 main
executor/package transition and a schema-compatible V3 fallback (subject to the focused contract review above). Require actual image digest/source,
migration catalog2, runtime/migration identities, TLS and secret availability before staging admission.
Use only the existing main-bound staging-deploy workflow and environment protection. Proposed bounded
execution is15 minutes with at most one Notification replica,50m/64Mi requests,1CPU/512Mi limits,60s
read-only no-effects observation and admitted shutdown proof. Approval must identify the immutable release,
fallback, environment/window, resource owner and cleanup scope; no Azure startup is implied.

Run existing-service smoke first, then the five Notification assertions above. Stop on failed admission,
wrong image/schema/role/TLS, changed owning business state, forced shutdown or failed existing-service smoke.
Rollback through the existing protected writer-fenced path to compatible reviewed state; scale Notification to zero,
revoke permits after shutdown proof, preserve data and never automatically Goose Down. Record actual staged
receipts before separately authorized official archive and postmerge/F-READY publication. This plan does not
authorize deployment, provisioning, publication, merge, archive or managed activation.
