# Learning reading runtime handoff

This process reuses the accepted NewServer, PostgreSQL/application/HTTP stack and
Auth revocation reader. It starts no seeding, publication or practice consumer.
Demo A source fixtures are separate from official migration and deployed/browser
acceptance. Task2.1/2.2/2.3 remain open until their full evidence exists.

Build from the repository root:

    docker build -f services/learning/Dockerfile -t <registry>/learning:<immutable-tag> .

Context is the repository root; Dockerfile is services/learning/Dockerfile. The
existing pinned Go1.25.8/scratch pattern produces /app/learning and /app/healthcheck,
running UID/GID65532. Codex2 owns image publication/registration and GitOps.
Supply the existing VERSION/COMMIT_SHA/BUILD_TIME/SOURCE_DATE_EPOCH build arguments.
Release uses the same immutable CI image digest verified on staging; a local
review tag is not a release artifact. No shared workflow, Compose, Kubernetes,
gateway or Terraform file is changed.

Required process inputs (no production defaults):

| Environment name | Requirement |
|---|---|
| LEARNING_DATABASE_URL | Owning learning_db, DML-only runtime login. Remote primary/fallbacks require verified TLS; mount the database CA referenced by the DSN. |
| LEARNING_SCHEMA_VERSION | Exact official version allocated/promoted by Codex1. Official00001 and enrollment were accepted and merged through PR202/544521e8. Supply1 only after the owning official chain is applied operationally. |
| LEARNING_REDIS_URL | Existing Auth revocation Redis/database; read the existing logout-all namespace. No alternate TTL or writer. |
| LEARNING_LISTEN_ADDR | Codex2-assigned private business TLS bind host/port. |
| LEARNING_HEALTH_ADDR | Separate literal loopback host/port; no business API is mounted here. |
| LEARNING_GATEWAY_URI | Pinned gateway certificate URI, matched against a verified client chain. |
| LEARNING_TLS_CERT_FILE | Mounted server certificate/chain, readable by UID65532. |
| LEARNING_TLS_KEY_FILE | Mounted private key, read-only and readable only by the runtime identity. |
| LEARNING_CLIENT_CA_FILE | CA bundle for verified gateway client certificates. |

Schema/version/columns, DML-only role and revocation-store readiness must succeed
before listening. Runtime role needs SELECT/INSERT/UPDATE/DELETE on the three
Learning tables, SELECT only on Goose history, no ownership/schema creation,
TRUNCATE, history writes or elevated server-role membership. Provisioning stays
with Codex1/Codex2; runtime executes no DDL or grant.

Business transport requires verified client certificates and TLS1.2 or newer.
Use the unchanged13 operations in
[learning.openapi.yaml](../../openspec/changes/add-learning-roadmaps/contracts/learning.openapi.yaml).
Public Guest-only catalog/roadmap/node paths are /api/v1/learning/roadmaps;
personal reads/follow/reading/Continue are /api/v1/me/learning; staff template and
explicit create/update/publication are /api/v1/admin/learning. No solved-fact
endpoint or plaintext identity-header fallback exists. Codex2 owns exact gateway
route/cluster/certificate adoption; Codex3 owns learner/staff UI.

Health and readiness:

- Exec /app/healthcheck for readiness. It contacts only loopback /readyz with a
  two-second limit, no proxy or redirects. Kubernetes probes must use exec, since
  this listener is intentionally unreachable from another Pod.
- GET /healthz on the same loopback address is process liveness, independent of DB.
- GET /readyz checks the owning version, runtime grants and Auth Redis under a
  two-second deadline; failures return generic503. No sensitive details are sent.
- Startup dependency/listen deadline is5s; business header/read/write limits are
  3s/10s/10s, request context5s. SIGTERM/SIGINT drains both servers within5s then
  forces connection close. Allow a platform termination grace greater than5s.
- Readiness currently establishes reading-runtime availability, not Practice/Demo B.

Migration and rollback:

Promote the existing Goose candidate only after Codex1 allocation and run that
official chain before this image. Repeat-up and actual allocated-schema readiness
must be verified separately. The local process fixture stages the candidate under
a synthetic filename and is explicitly **not** that official evidence.
Retained definitions/progress/solved facts make Down refuse atomically. Roll back
only to a source/image compatible with the retained allocated schema; keep the
database and use a forward migration fix when needed. For the first rollout, if
no compatible prior Learning image exists, withdraw its route activation and stop
the process while retaining the database; rollback never invokes Down. Do not reset, downgrade
retained data or start an incompatible image to obtain readiness.

Source smoke:

    python3 services/learning/scripts/test-postgres.py

The disposable fixture verifies the unchanged HTTP journey and R01–R03, DML-role
rejection, and a running-process mTLS reading journey/restart/revocation using
real PG/Redis. Its explicitly synthetic candidate ledger is not official
allocation or production activation. Source tests do not establish browser/S2
acceptance. Deployed Demo A and full mixed-practice Demo B must be recorded
separately with owners' actual schema/routes/events/history/outbox and real IDs.

HTTP diagnostics use the shared request metadata, completion logger and recovery.
The executable configures shared release logging with the existing optional
LOGGER_ENVIRONMENT and LOGGER_LEVEL conventions. No new required runtime input
is added. Embedded callers may inject container.Config.Logger. Bodies, query
values and private content are excluded by the shared logging policy.

The HTTP graph follows the existing Auth/Problem application ports, named
user/admin handlers and pinned Wire provider sets. Shared request metrics use
the actual registered13-route inventory and expose only the shared registry's
handler on `/metrics` of the existing literal-loopback administrative listener.
No metrics route is added to the business router and no extra port is opened.
Remote database TLS/fallback validation, owning role checks, readiness, bounded
shutdown and verified gateway/session checks remain unchanged.
