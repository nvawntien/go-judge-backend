# S2 operations during the final sprint

[ADR-0017](adr/0017-s2-on-demand-and-application-gitops.md) records the current owner-directed policy. Historical windows, minimum off-time, session approvals, maximum duration, mandatory shutdown schedules and ordinary emergency timers are superseded for S2. S3 Azure Testing is deferred until features and production are complete; software tests continue.

## Start and stop

In Azure Portal, select the S2 subscription and resource group `astra-s2`. Authorized operators can **Start** `astra-s2-app` and `astra-s2-judge` whenever needed. Use **Stop** to deallocate them when no longer needed and check both power states. Retain the VMs, disks and databases. S2 may run 24/7 within available credits and budget. Check Cost Management and existing budget alerts; retain the existing emergency deallocation role. No session grant or timer is required.

Both native shutdown schedules must remain Disabled. Terraform retains their identities with `enabled = false` for S2. Never apply an old saved plan that re-enables schedules. Preserve resource identities, state lineage and locks; reject replacement or unrelated changes.

## Application delivery

S2 App alone accepts public TCP443. Team source-IP allowlists, mandatory browser client certificates and tester-session leases no longer gate public HTTPS. Other ports, internal services, Judge and other environments retain their restrictions.

GitHub Actions validates/builds/publishes immutable images; Argo CD reconciles staging automatically from `develop`, production manually from `main`. Preserve release tags and exact staging-tested digests. Roll back compatible applications through Git revert and Sync, retaining applied schemas.

Staging now uses Argo automatically from `develop`, with pruning disabled. PR130/149 and publisher registration PR146 are merged. Canonical publication run48829641254 produced source4995517b; updater48835522876 committed its18 pinned image identities in staging-only commitfc5aa179. The first native forward migration completed at auth2/problem2/submission1/notification3. PostgreSQL TLS and migration fences remain enforced. The GitOps App private key exists only in the branch-restricted canonical-publication Environment; the repository copy was deleted and Environment-only authentication48827365246 passed. No per-run reviewer gate applies.

Legacy guest managers remain stopped and boot-skipped with the persistent GitOps marker. Direct staging CD and obsolete reconciliation workflows are disabled; `ARGOCD_ENABLED=true` and `M013_DELIVERY_ENABLED=false` retain the workflow guards. Historical journals and receipts remain untouched. Native background deletion permits completed migration/dependency hooks to be replaced under admission controls; it does not enable pruning. Retain old generated ConfigMaps with `IgnoreExtraneous` for compatible rollback. Subsequent automatic publications and schema-compatible Git-revert/restore were demonstrated (revert24e77ce6); database histories were retained. Current verified monitoring baselineb8c8d343 includes the portable storage helper. Revert compatible full desired-state snapshots; do not point active monitoring init containers at pre-helper images.

After overnight deallocation, both VMs were started on2026-12-12. Argo recovered Synced/Healthy without a legacy release ceremony. Current budget readback was15.54/80USD with alerts enabled. An inventory read found no S1 VMs; production must use a separately verified destination, never S2. Production is not released.

Dashboard: **https://staging.astracode.app/argocd/**. Public HTTPS/UI200 and anonymous API401 are verified. Use the `deployer` account; its generated password is kept in the operator's private local credential file and must be delivered through the team's existing secure secret channel. Anonymous access and default `admin` are disabled. The deployer can read status/logs and Sync only the AstraCode project, with no interactive exec permission. Authenticated login, settings/application readback and anonymous denial were verified. The password file is `/home/vantien/.cache/astracode/codex2-final-sprint/session/argocd-deployer.password`; access it only through the authorized operator account and existing secure secret channel.

Website: **https://staging.astracode.app/** returns200 with normal public TLS validation (2026-12-12 resume). Public `/api/v1/problems?limit=1` returns200; unauthenticated `/api/v1/me` returns401. Argo is Synced/Healthy. This verifies deployment/recovery, not every unfinished business journey. Notification activation still requires its owning integration acceptance. The interrupted legacy B journal remains historical; never revert upgraded databases to incompatible canonical-A schema1 images. See [progress](../../openspec/changes/simplify-application-cd/progress.md).

## State and access

Grafana uses **https://staging.astracode.app/grafana/** with native authenticated roles and session revocation. Datasources and metrics stay private. Its existing middleware retains eight concurrent upstream requests, 1 MiB request/4 MiB response limits and 2s dial/5s header/idle timeouts. S2's existing Traefik HelmChartConfig advertises eight HTTP/2 streams per connection so a cold browser queues its asset burst instead of receiving 429s. This cap covers the shared S2 HTTPS entrypoint, including the website and Argo; it does not change authentication, TLS or the Grafana middleware limit.

For retained installations, reconcile the existing `kube-system/traefik` HelmChartConfig and `/var/lib/rancher/k3s/server/manifests/traefik-config.yaml` through the authorized operator path: retain existing values and add `--entryPoints.websecure.http2.maxConcurrentStreams=8` to `additionalArguments`. Let K3s's native Helm controller roll Traefik. Verify the actual argument, default-browser dashboard/Explore loading, website and Argo health. Do not apply a VM-replacement plan to update cloud-init. New S2 bootstrap renders the same argument; S3 is unchanged.

Preserve [ADR-0016](adr/0016-authenticated-public-state-endpoint.md): state reachable without IP maintenance, Entra authentication, private containers, existing scoped RBAC, Shared Key and anonymous access disabled, HTTPS, native leases and unchanged lineage. Backup restrictions remain. Keep secrets outside Git/logs, private management, gateway JWT handling, judge isolation, storage checks and workload limits.

## Owner planning updates

Suggested owner-maintained plan changes: Platform/CI/CD to Codex2; Notification integration/shared tooling to Codex1; on-demand S2 acceptance; S3 activation/acceptance deferred until features and production finish. Preserve historical outcomes. Argo/website recovery, subsequent automatic deployment and compatible rollback are verified. Task6.2 actual monitoring acceptance passed; production destination/release readiness remains open.

## Monitoring and feature activation

Grafana is available at **https://staging.astracode.app/grafana/**. Use an assigned
native account through the existing secure credential channel; ordinary querying
needs no server-administrator privilege. Native user administration revokes
sessions. Anonymous queries and public metrics are denied; datasources stay private.
[Task6.2 actual acceptance](../evidence/m0-14-native-gitops-acceptance.md) records
retained storage, the central submission8 chain, metrics and the overlapping
15-minute browser/resource interval. Finite observations impose no VM session rule.

[Issue94's activation inventory](https://github.com/nvawntien/astracode/issues/94#issuecomment-7644448093)
separates accepted/merged source, actual deployment and product-demo verification.
PR187 is accepted/merged and protected private-backend credentials are prepared;
its required publication currently needs Codex9's SMTP-test correction. Keep the
frontend flag and gateway profile unchanged until backend readiness is verified.
Codex1/8 retain paused consumer/migration/producer ownership. Production remains
manual and unreleased; S3 remains deferred. Do not restore legacy deployment or
weaken CI to work around a failed check.

### Notification gateway activation

After private backend readiness, the S2 overlay selects the existing generator's
Notification mTLS profile in `infra/kubernetes/overlays/staging/notification-envoy.prod.yaml`.
Regenerate that file from `python3 envoy/generate.py --notifications --output-dir <temporary-directory>`
when its accepted generator changes; copy only the generated production bootstrap.
The focused gateway regression checks exact generator equivalence, selected
published log identity, private credential mounts, approved templates and S3 isolation.
The default bootstrap remains off. Argo starts the backend at wave0 and Envoy at
wave1; the immutable receipt supplies the actual selected ConfigMap. Dedicated
upstream CA and gateway client Secrets are read-only and independent of the
loopback probe, ticket key and server key. Frontend build opt-in follows an actual
authenticated gateway/ticket/SSE smoke; Email and unavailable event consumers stay
disabled. No owning schema or business-event acceptance is inferred.

### Auth account mail

Use the same verified SMTP account as S1, provisioned independently into
`astracode-app/auth-service-runtime` in each cluster. Transfer only via the
protected operator channel. Never read the other cluster at runtime. Rotate
both copies together. Set SMTP_HOST, SMTP_PORT (587), SMTP_SECURITY (starttls),
SMTP_USERNAME, SMTP_PASSWORD, SMTP_FROM and SMTP_FROM_NAME (AstraCode Staging).
Set APP_FRONTEND_URL to https://staging.astracode.app. Auth uses that trusted
origin to label verification, resend and password reset with [STAGING].

Set SMTP_DIAL_IPV4 to the verified submission A record selected for the Auth
NetworkPolicy. Check the pinned address from the App subnet with STARTTLS,
hostname verification and AUTH before rollout. If DNS changes, verify the new
address first, then change the Secret, the staging overlay, render test and S1
projection guard together. Never allow all Internet SMTP. Roll out the
approved Auth image with the matching Secret. Confirm the old pod has retired
before testing. The SMTP budget uses Redis fixed windows shared across
replicas and purposes. Allow 3 attempts per minute, 12 per hour and 40 per
day total, at most 4 per recipient per hour. A denial or Redis outage blocks
dispatch. Existing IP and account limits also apply. Never retry uncertain sends.

Use a controlled mailbox. Check registration, resend after cooldown, activation,
reset and fresh login. Confirm the actual received subject and sender. Never
record tokens, links, recipients or SMTP diagnostics. A successful registration
response alone does not confirm delivery. Roll back egress before reverting
Auth. Keep Notification physical channels disabled.
