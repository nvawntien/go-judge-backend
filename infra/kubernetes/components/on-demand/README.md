# Native on-demand application lifecycle

This component replaces legacy session launch wrappers with ordinary Kubernetes
Pods and finite Argo Sync Jobs. Approved PodTemplates, immutable image references,
Recreate, one Submission instance, runtime schema checks, private services and
judge placement/user namespaces/network/resource limits remain enforced.

Sync order is native waves: configuration, scoped RBAC and exact approved
PodTemplates (-5); retained backing services (-4); Kafka initialization (-3);
fenced migration (-2); application Deployments (0). The migration Job first
requires both nodes Ready, scales the named app/worker Deployments to zero and
waits for Pod termination. It then reuses coordinator.py and official Goose3.30.0,
including the exact V3 four-owner package/profile, TLS verify-full for Goose and Notification control connections, advisory locks, catalog/file fingerprints, one-use writers, short DB
leases, failure fences and post-migration history checks. No schema downgrade.
Job deadlines bound migration work; they are not VM/session operating timers.

Before first use, provision the existing fencer service configuration and retained
PostgreSQL system identifier into the private migrate-control Secret as
pg_service.conf and system_id (plus any existing referenced credential files,
with paths under /run/astra/control). Provision the existing postgres-public-ca and postgres-server-tls Secrets before selecting a V3 snapshot; use the existing trusted PostgreSQL CA, never disable certificate verification. The same CA is mounted at the coordinator and Goose paths. Notification remains inactive until its runtime dependencies are accepted. Never store values in Git/CI. Its only
consumer is the registered migration Job. The Job's explicit projected Kubernetes
token can read node/Pod health and scale only the named applications, with no
Secret, Pod-create, artifact-update or Azure permission. Normal deployments need
no per-session credential ceremony.

Keep libpq service files in `key=value` format without delimiter padding;
PostgreSQL 15 rejects `key = value`. Preserve credential values and TLS settings.
Staging uses native background hook deletion so completed Jobs can be replaced
without foreground finalizer updates conflicting with newer approved templates.
Pruning stays disabled. ConfigMaps use Argo's `IgnoreExtraneous` annotation to
retain previous configurations for compatible rollback without reporting them
as deployment drift. Desired ConfigMap differences are still reconciled.

The selected migration image must contain gitops-migrate.py; canonical publication
builds it from the existing managed Dockerfile. Do not switch the bootstrap
Application to this component until that image, control Secret and GitOps writer
are ready. An interrupted/unknown migration fails closed with its durable fence;
normal VM restarts after a successful migration use Kubernetes reconciliation.

The S2 API egress exceptions are only the existing Service and App-node API
addresses. Production uses its separately verified cluster/overlay; never apply
S2 configuration to production without its environment bindings.

## Native S2 monitoring activation

The four existing monitoring Deployments use native commands and retained static
PVCs. A rootless init container reuses the pinned migration image and verifies the
actual bound filesystem's FSID and size before any telemetry process or Grafana
plugin initialization. The exact init specification is admission-controlled;
missing identity, an OS-disk fallback or a different filesystem fails closed.
No session permits or new supervisor are used. Resource/retention limits remain.

Before first publication of this component, an authorized App operator runs
`python3 infra/kubernetes/argocd/prepare-observability.py` through the existing
private management path. It reuses the accepted full retained-mount verification,
never formats or resets storage, and provisions only the filesystem binding and
protected Grafana bootstrap secret. Existing database/credential ambiguity fails
closed; do not reset retained Grafana data. Deliver generated credentials only
through the existing secure channel. The bootstrap admin is for administration;
use a non-admin Editor account for dashboard/Explore acceptance.

Grafana uses existing HTTPS at `https://staging.astracode.app/grafana/`, its own
login, secure cookies and native role controls. Anonymous access/signup remain
disabled. The old operator-session ingress remains historical and is not used.
No monitoring port, database or Kubernetes API becomes public. The existing Alloy
API RBAC is reused with only the S2 Service/App API egress destinations.

Source preparation does not establish Task6.2 acceptance: centrally queried
App/Judge logs, the real submission/attempt chain, HTTP/RPC metrics, both dashboards
and Explore in a browser, access revocation, and15measured minutes remain required.

Grafana's native IngressRoute reuses the existing concurrency/buffer Middleware
and ServersTransport:8requests,1MiB request,4MiB response,2s upstream dial and5s
response-header/idle timeouts. Live/WebSocket routes remain disabled. This adds
resource bounds without restoring source-IP, client-certificate or session gates.
