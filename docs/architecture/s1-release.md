# S1 operator guide

## Routine release

Use the protected release checkout with Git, gh, jq, kubectl, Python and PyYAML. Use an operator context with TLS verification and a previously recorded kube-system UID. Keep private inputs outside Git. The one-time platform gates below must already be satisfied.

1. Record the reviewed canonical source, its protected publication receipt, and the commit selecting it under `infra/kubernetes/gitops/staging`. Both staging applications must have reconciled identical files. A newer observed develop commit is valid only if all three files are byte-identical. Preserve the completed migration and Kafka initialization pod image IDs before hook deletion.
2. Run `python3 scripts/release/smoke.py s2`. Separately exercise authorized synthetic learner and admin sessions on the selected revision. Check free and Premium access, Learning and Design credit, Quiz, one accepted Judge submission, Contest isolation, Inbox, administrator access, all eight ledgers, fences, resource saturation and error counters. Verify the release profile and collect the observations below. A page returning HTML alone cannot establish a functional journey.
3. Have the authorized release operator bind the reviewed semantic tag to the exact canonical **source** after staging acceptance. Do not tag the selection or an arbitrary branch tip. Verify tag authority and immutability independently. Prepare the PR with the following single entry point.

```bash
bash scripts/release/prepare-production.sh v1.0.0 /private/acceptance.json
```

The staging verifier submits the run. The authenticated repository owner may explicitly approve their own dispatch through the protected `promotion-eligibility` environment. A different designated reviewer may also approve. Dispatch alone grants no approval. GitHub must record an approval on this run, with no conflicting decision. The validator checks the designated IDs, GitHub repository owner ID, account type and repository login. The promotion record binds the run, environment, reviewer ID and mode (`owner-self`, `owner` or `independent`). Keep the native review history. Cancel obsolete runs and submit fresh evidence against updated main. It reads S4, verifies publication and any later receipt adoption, checks the Contest freeze and builds only desired state. No image is built. The command creates a PR from `release/production` to main. A concurrent or conflicting branch stops the operation. Retire the merged branch through normal repository housekeeping before the next release. If interrupted, inspect the existing PR and run artifact before retrying.

4. Compare the four files against the exact eligibility artifact. Check the PR head, main base, tag target, staging evidence age (under 24 hours), source, selection, observed revision, bundle, all 22 images, migration package, executor, receipt and schema map. Verify the branch is still current and the two approved PodTemplates sets match the actual deployments. Recompute if any input changes. Require normal CI and verify the recorded eligibility decision against the GitHub review history. The owner may perform exact-head technical review and use the authorized PR approval exception. Record that use separately. Record the merge SHA separately. Do not launch without the owner's launch decision.
5. At that exact main revision, take a verified recovery point, close affected admissions and drain impacted producers, Judge work, consumer groups and outboxes. Hold both applications. Check that the release is outside a freeze and older hooks have terminated. In Argo CD manually Sync the whole `astracode-production` application at that SHA with prune off. Wait for hooks and readiness, then Sync `astracode-production-notification` at the same SHA. Keep Notification held during maintenance of its dependencies. Never selectively activate a Deployment or use force, replace, skip-hook or automatic prune.
6. Run the checks below and repeat the authorized journeys. Inspect both Argo histories, hooks, schema ledgers, runtime image IDs, restart counts, queue lag, disk headroom, 5xx and latency. Reopen admission only on success. Keep simulated checkout, external mail, reminder admission and deferred consumers at their reviewed settings.

```bash
python3 scripts/release/cluster_check.py --context "$S1_CONTEXT" --cluster-uid "$S1_UID" --main "$MERGE"
python3 scripts/release/smoke.py s1
```

### Acceptance input

The designated verifier uses the full Git checkout containing the observed commits. Send only non-sensitive aggregates to the workflow. Set `selection` and `observed` to full SHA values, `bundle` to the canonical digest, `verified_at` to the actual UTC acceptance time, and `hooks` to the two verified full image references keyed by `migrate` and `kafka-init`. Use `profile` equal to `production-compatible` only after parity checks. Record unresolved items in `limitations`. The checks object must contain the exact keys in `scripts/release/production.py` (ACCEPTANCE). Any missing result, limitation or result other than PASS blocks promotion. The verifier attests functional and hook results. The collector checks cluster identity, both Applications and running containers directly.

```bash
umask 077
python3 scripts/release/staging-evidence.py "$SELECTION" /private/observations.json \
  --context "$S2_CONTEXT" --cluster-uid "$S2_UID" > /private/acceptance.json
```

## One-time platform gates

- Use independent S1 and S4 credentials. The optional S4 managed state operator is unbound until a dedicated protected workload federation is approved. It cannot be used via the backup operator's CLI. Never attach it to staging, application or Judge nodes. Verify backend authentication and native leases before saving a real environment plan. Submit the exact reviewed digests and cost for authorization. Keep ingress closed. Check the regional and family quotas, budget alerts and cost forecast before compute creation. At 730 hours the Korea Central pair, three E6 disks, two IPv4 addresses, private endpoint and zone are estimated at USD 219–221 plus usage. Verify actual rates and storage growth at launch.
- Initialize only the approved new disk and UUID. Verify retained mounts, host firewall, App and tainted Judge placement, service DNS and private transport. Use independent production key material, per-workload grants, Entra registry access where applicable, private GHCR pull credentials, Redis users, Kafka literal ACLs, private buckets, JWT, OAuth callback and exact public origin. Never copy S2 credentials or data. Inspect the production projection and the complete set of Secret references before admitting pods.
- Install the reviewed `infra/kubernetes/argocd-production/control-plane` on the independently identified S1 cluster. Bind operator credentials out of band and use authenticated private TLS access. Run the cluster check above without `--main` before registering `infra/kubernetes/argocd-production/applications`. Reject any staging app, reused UID, legacy deployer or competing reconciler. Logical app and Judge namespaces exist only in that distinct cluster.
- Bring up storage and dependencies from approved platform configuration with all product admission closed. On a pristine writable primary use the protected bootstrap services and private credential directory with `bootstrap-host.py --contract-version 14`, expected system identifier and distinct generated login files. Reject existing databases or repeated login provisioning. Capture a verified pre-install backup before Goose. Override the legacy image entry point with `python3 -B /platform/first-install.py` for this isolated provisioning operation only. Provide private writable tmpfs at `/tmp`, set `PGSERVICEFILE=/run/astra/control/pg_service.conf` to the protected fencer services, and mount the same PostgreSQL CA read-only at `/etc/astracode/postgres-ca.crt` and `/run/astra/pg-ca/ca.crt`. Supply the independently verified identifier at `/run/astra/control/system_id` and read-only `/run/astra/provision/s1-first-install.json`. This operation binds slot s1, action bootstrap, contract_version 14, UUID id, deadline within 600 seconds, system_id, verified recovery_point, receipt migration_files and identical target_versions and rollback_versions from the selected package. Remove this mount before any ordinary Sync. Keep SQL credentials off the command line. Confirm all ledgers including Notification 10 and 11, least-privilege logins and absence of fences.
- Initialize an approved administrator through the Auth owner only. Use the closed first-administrator procedure below. Disable launch until that access has been verified. Use staff authoring to publish approved catalog tags, reviewed problems with verified testcases and Judge references, quizzes, readings, roadmap and Design exercises. Verify fixed-duration simulated membership. The separate 52-node DSA package at 387e052a is a local preview with draft quizzes. Require publication approval, real practice bindings and reviewed content before any import. Exclude all learner history, demo users and synthetic fixtures.

## Recovery and monitoring

A single App node is a failure domain. Keep admission closed on partial migrations, bad image evidence, unauthorized access, failed private TLS or data inconsistency. Preserve the journal and fences. A failed pull requires digest and registry verification. Never substitute a tag. A failed optional Notification rollout can stay held while healthy core continues if the schema and producer boundary is compatible. For a clean application rollback, require identical schema prefixes, grants, event formats and compatible runtime secrets. Revert the reviewed selection in Git, validate again, then manually Sync at the approved revert. If incompatible, recover forward. Never downgrade or edit Goose history. On an interrupted virgin install restore the verified pre-install copy to a **new** isolated volume, quarantine the original and verify the identity before starting a fresh approved attempt. Never use this shortcut once traffic has been accepted.

- Prepare a daily drained consistency set. Coordinate writes and retain the exact cutoff across pg_basebackup with WAL, versioned MinIO data, Redis AOF, Kafka logs and offsets, K3s datastore and recovery token, runtime configuration and encrypted key recovery material, and release files. Use separate directories named postgres, objects, redis, kafka, k3s, runtime and release. Keep signing authorities outside the set. Verify the PostgreSQL backup manifest with matching server tools. Place release.json, promotion.json and consistency.json (slot s1, UTC completed_at, drained and sealed booleans) under release. Mount the completed private set read-only.
- On the approved backup operator only, stage the scripts in `infra/azure/recovery` under the user library path specified in the unit. Set the four referenced environment values in the private EnvironmentFile. Pin the independently verified GPG encryption subkey. Keep decryption off the source. The user timer expects a fresh set within one hour before 02:00 UTC. Check the firewall, role and disk space before enabling. The failure unit requires an attended desktop. Monitor missed timers independently and alert if no verified backup within 24 hours. Keep original versions and 30-day deletion retention. Do not automate deletion without a retention decision.
- Restore a downloaded ciphertext verified against its independently retained SHA-256 into a new offline destination. Check archive paths before extraction, then SHA256SUMS, pg_verifybackup, application schema compatibility, object versions, offsets and idempotency. Isolate all outbound effects. Prove restart and registry outage behaviour before declaring recovery targets. Only local encrypted fixtures and database-only restoration have been exercised. RPO and RTO remain unmeasured on S1.
- Verify domain ownership before issuing TLS. Use an approved ACME renewal binding and monitor the public certificate independently. Stage the workload expiry timer on the protected App only after approval with the verified snapshot, Python YAML and cryptography dependencies. Route nonzero results to operational alerts. BLOCKED requires public certificate evidence from the issuer inventory for non-PEM stores. Renew before the 12-hour threshold with the approved issuer, same role and SANs. Verify trust, private connectivity and a controlled restart, then retire superseded leaves. Never mount a CA signing key in a pod. Unattended issuance and public DNS changes need separate authorization.

## Incremental publication

Application eligibility and private deployment use the protected application
receipt and staging evidence. Public launch requires verified production
readback of the approved launch catalog. Other batches can follow separately
after their own moderation and target checks.

For v1.0.1 add `--scope v1.0.1-dsa-250` to the preflight inputs below and
set the same `scope` in the private production profile. This approval binds
Candidate 6 by archive digest to the exact application source, 250 staff DSA
definitions and 59 referenced tags. Verify the original local and staging Judge
receipts before import. Use only tags, bounded drafts and publish-staff, with
existing plan, review digest, target ledger and readback checks. The parent
archive remains held. Never select reserved tasks, interviews, quizzes, design
or roadmaps under this approval. Unscoped imports require full approval.

## Paired application and content preflight

Run in a reviewed checkout with current origin/develop, a separately authenticated canonical receipt, and an independently pinned private content archive. Keep the report and its inputs outside the checkout. The preflight reads the content inventory without executing archived code. The content owner must separately verify the importer, provenance, protected payload recovery and independent decisions.

```bash
umask 077
inputs=("$VERSION" "$SELECTION" "$RECEIPT" "$PACK" "$ARTIFACT_SHA256")
# For a final pair, append --acceptance "$ACCEPTANCE" before creating the plan.
python3 -B scripts/release/s1_preflight.py plan "${inputs[@]}" > "$PRIVATE/plan.json"
# Review the report and pin its digest independently before the next steps.
python3 -B scripts/release/s1_preflight.py rehearse "${inputs[@]}" --expected-plan "$PIN"
python3 -B scripts/release/s1_preflight.py verify "${inputs[@]}" --expected-plan "$PIN"
```

Use a full Git selection SHA and a `sha256:` prefix for both digest arguments. Rehearsal permits a held candidate so that database recovery can be tested before the final content exists. It checks every migration file inside the digest-selected image, runs clean, interrupted and partially completed installations in isolated containers and exercises encrypted file recovery. Verify rejects missing acceptance, unmatched content application source and outstanding moderation. Any changed input requires a new plan. The result is an offline compatibility check only. The protected eligibility workflow must authenticate the release again. Never send private content or this report as workflow input.

On the offline recovery operator, use a fresh private destination on encrypted storage. Pin the ciphertext SHA-256 from the independent backup record as 64 lowercase hex digits. Run `python3 -B infra/azure/recovery/restore.py "$CIPHERTEXT" "$SHA256" "$NEW_DIRECTORY"`. The recovery key stays with the operator. Check the verified subdirectory with matching PostgreSQL tools, review ownership before mounting, and keep services and outbound effects isolated. On failure quarantine the destination, preserve the source and use a new empty path for the next attempt. A restored directory does not prove application recovery.

### First administrator on a closed installation

Use only after separate authorization of the account and independent review.
Keep public ingress closed. Verify the cluster UID, primary system identifier,
TLS peer, release, recovery point and all ledgers against the approved S1 record.
The Auth owner must supervise. No SQL here grants operator privileges. Never
package the provisioning connection, approval or credentials in the release.

1. Admit only the intended owner on private HTTPS. Register through Auth, verify
   mailbox ownership through the approved Auth channel and wait for the signup
   and verification publications. Stop if mail is unavailable. Never set an
   activation flag or create a synthetic production identity.
2. Close private writes and drain Auth. Pin the exact verified account UUID,
   SHA-256 of the stored UTF-8 email and the exact UTC update timestamp with
   the account owner. Check no migration or other registration is in flight.
3. The protected provisioning operator supplies a single-use, read-only
   `/run/astra/provision/first-admin.json` on tmpfs with mode 0400 and one JSON
   string per approved value. Validate the protected input as data before
   mounting it. Allow only `slot` (s1), `operation` (first-admin), `system_id`
   (decimal), `account_id` (canonical UUID), `email_sha256` (lowercase hex),
   `observed_at` and `expires_at` (UTC ISO timestamps ending in Z, expiry within five
   minutes). Keep statement logging and query traces free of personal data.
   Use the existing protected Auth bootstrap connection with verified TLS
   and no psql startup files. From the reviewed checkout run once.

   ```sh
   python3 -IB services/auth/ops/first-admin.py
   ```

4. Remove the approval and provisioning access even on failure. Require exit
   zero and `auth-first-admin-committed`. Independently read back the approved
   account and role. After any interruption reconcile before another decision.
   Never automatically retry or promote another account. Restore private Auth,
   revoke old sessions, sign in afresh through the gateway and verify the admin
   user list plus denial for an ordinary user before public admission.
   A database rehearsal alone does not establish authenticated admin access.

### Operational checklist

- [ ] P1. Confirm protected backend readback, lineage, lease and cross-slot denials. Verify the separately approved S1 Reader grant before planning.
- [ ] P2. Review the live Terraform plan, cost, state lineage and exact digest before any paid apply.
- [ ] P3. Verify independent cluster UID, storage, placement and both manual Argo applications.
- [ ] P4. Prove live owner bootstrap, dependency ACLs, schema ledgers and first administrator access through Auth.
- [ ] P5. Verify independent secrets, private entry, certificate ownership, domain controls and closed public admission.
- [ ] P6. Restore a real monitored consistency set in isolation, measure recovery, verify services and alert routing.
- [ ] P7. Verify final canonical receipt, acceptance and both live snapshots before the existing protected release PR.
- [ ] P8. Verify the approved launch catalog and application pair, independently reviewed target importer and authenticated target readback.
- [ ] P9. Rehearse private journeys and repeat content import with no duplicated data or learner side effects.
- [ ] P10. Present the exact pair and recovery point. Wait for explicit launch authorization before promotion or public cutover.

### Auth account mail

Provision the shared provider fields independently in the S1 Auth runtime
Secret using the protected channel and encrypted S1 recovery copy. Use the
[same SMTP fields as S2](s2-operations.md#auth-account-mail), with
SMTP_FROM_NAME set to AstraCode and APP_FRONTEND_URL set to
https://astracode.app. The S2 policy is removed during promotion. On S1,
bind SMTP_DIAL_IPV4 to the single verified IPv4 in the reviewed Terraform
plan and install its matching s1_auth_smtp_policy output only after the
App NSG change. Keep SMTP_HOST as the TLS hostname. Check delivery via
private owner registration and mailbox verification before opening ingress.

## S1 Grafana access

The projection adds `https://astracode.app/grafana/` to the existing websecure
route using production-tls. Argo CD stays private. Before Sync, reconcile the
reviewed production AppProject permissions for Traefik Middleware and
ServersTransport through the protected management path. Verify the S1 cluster
UID and current recovery point. Compare the generated promotion to the running
revision. For this change alone expect two Middleware objects, one ServersTransport,
the production IngressRoute, Grafana Deployment and its approved PodTemplate.
Keep the immutable Grafana ConfigMap. The server environment overrides its
internal root URL. Expect a brief interruption while the single pod restarts.

Use a private administrator session to create a dedicated native presenter
login with a unique generated password. Deliver through the owner's credential
manager. Verify one organization with Viewer role, no team grants, no server
admin and no elevated folder permissions. Viewer can query the organization's
data sources. Restrict credentials to the trusted presenter, share only the
dashboard window and revoke sessions and disable the login after the demo.

Verify HTTPS hostname and redirects in a clean browser. Require anonymous
dashboard/API denial, successful Viewer login and live data on both dashboards.
Verify effective permissions exclude dashboard writes and administrative
access. Check login/logout and session revocation, private metrics scraping,
public denial of metrics and Live, the normal website and private Argo boundary.
For the HTTP/2 static asset fix on an existing S1 Grafana installation,
expect only the production IngressRoute and grafana-static-concurrency
Middleware to change. GET and HEAD under `/grafana/public/` have 64 slots.
Other Grafana traffic retains eight. Both use the same buffer and timeouts.
Verify cold-cache HTTP/2 navigation to both dashboards, panel rendering,
no asset 429s, data source responses and logout. On rollback retain the
previous route and check the unused static middleware with pruning off.

On failure revoke the presenter sessions, disable the account and use the
reviewed compatible Git revert and full manual Sync procedure above. Verify
the public route is gone and the previous pod is healthy. With pruning off,
check for unreferenced limits before approved cleanup and restore the previous
AppProject permissions once they are unused. Preserve telemetry storage.
