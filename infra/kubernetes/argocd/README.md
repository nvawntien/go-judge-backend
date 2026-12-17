# Argo CD on the retained S2 cluster

The minimal non-HA installation pins upstream Argo CD v3.6.6 at commit
`3d73af9026d331c8f939192cf76d7114dd39d8b7`. It removes ApplicationSet,
notifications and unused Dex components, pins placement to the existing App node
and caps controller resources. No application controller is replaced by custom
tooling. Installation uses the existing Kustomize approach:

```sh
k3s kubectl kustomize infra/kubernetes/argocd > /tmp/argocd.yaml
k3s kubectl apply --server-side -f /tmp/argocd.yaml
```

Run once through the existing authorized platform management path. This installs
the control plane and TLS ingress at `https://staging.astracode.app/argocd/`.
It does not make inactive application templates safe to synchronize. The default
admin and anonymous access are disabled. Create the `deployer` password verifier
in `argocd-secret` through the authorized private bootstrap path before exposing
ingress; plaintext credentials must remain in the operator's protected secret
channel. RBAC permits AstraCode Sync and read-only operations, with exec disabled.
The existing staging TLS certificate is copied within the cluster without logging
its private key; no certificate or credential belongs in source control.

Staging cutover is operational: the staging Application tracks develop with
automatic Sync and pruning disabled; obsolete guest CD is disabled. After
deallocation, native reconciliation recovered Synced/Healthy. Keep background
hook deletion and retain prior generated ConfigMaps for compatible rollback.
Never enable competing controllers. The production Application must reference a
verified separate destination and manual Sync; do not point it at staging's
namespaces. Production topology is not established by this installation.

[Current policy and actual verification](../../../docs/architecture/s2-operations.md).

## Notification backend preparation

The first S2 increment enables the accepted Inbox/Realtime backend on private
HTTPS8084. It uses schema3, existing migration ordering and the existing image.
The frontend build flag remains false and the gateway profile stays unchanged
until the backend is actually Ready. Private Auth, Email and moderation consumers
remain independently disabled.

Before merging this increment, the authorized operator must verify the prepared
`notification-server-tls`, `notification-upstream-ca`, `notification-health-tls`
and `notification-ticket-key` Secrets. Server TLS must cover
`notification-service` and `localhost`; the dedicated health client must be
separate from the gateway client. The ticket key is dedicated raw32-byte material.
Keys mount read-only with mode0440 and fsGroup65532. No secret value enters Git,
logs or issue comments.

Use the same Redis DB0 as Auth's logout cutoffs with a **distinct** Notification
credential. Preserve every existing `redis-runtime/users.acl` line/verifier;
append `user notification on #<SHA256-of-new-strong-password> -@all +ping +hello ~auth:logout_all_iat:* +get`.
Store its URL as `notification-service-runtime/NOTIFICATION_REDIS_URL`, preserving
the existing `NOTIFICATION_DATABASE_URL` and checking resource versions before
updating either Secret. Verify replay uses the same credential rather than
rotating it. Never share Auth credentials or grant token reads, writes, enumeration
or Redis administration. The S2-only volume projection explicitly selects `users.acl`,
letting the existing Redis Recreate strategy load the updated ACL; retained PVC/AOF,
existing users and keys remain intact. Do not reset Redis or telemetry storage.

After automatic publication/Sync, verify owning schema3, Redis ping/scoped read
and rejection of unrelated reads/writes, actual dedicated-mTLS health exec and
private Service readiness. Then deliver the accepted gateway mTLS profile and,
after actual forwarding readiness, build the frontend opt-in image. The real
business-event/SSE browser journey remains with Codex1/3 and the event owners;
an empty Inbox or seeded row is not that acceptance.
