# Learning runtime

## Local browser demo

For the optional Premium access check, run `python3 -B scripts/learning-membership.py`
from the repository root after seeding. Use the combined local gateway with
Membership enabled. This creates a synthetic learner and a published reading
on the local server, exercises grant, revoke and simulated checkout, then
signs the learner out of every session. It uses only the loopback mailbox.

Use a fresh local Docker project named learning. Requires Go 1.25.8, Docker
Compose, OpenSSL, setfacl, Python with PyYAML and requests, and Node 22.
The standard Judge sandbox still requires privileged execution. Run at the
repository root in a dedicated checkout with the default local environment.

```bash
export GOTOOLCHAIN=go1.25.8
scripts/learning-local.sh prepare
scripts/learning-local.sh build
scripts/learning-local.sh start
python3 scripts/learning-seed.py
cd website
npm ci
NEXT_PUBLIC_API_BASE_URL=http://127.0.0.1:8180 npm run dev -- --hostname 127.0.0.1 --port 3100
```

Open http://127.0.0.1:3100/library. The mode-0600 file
`environment/.learning/accounts.json` contains synthetic logins. Use
`lesson_user` for the first journey and `lesson_guest` for a fresh second
account. Staff can edit the roadmap at /admin/learning. The script uses local
Auth and MailHog, promotes only the fixture author and publishes a real
Problem and roadmap. The Quiz setup uses the Problem test fixture with
synthetic admission and an owning moderation transaction. It creates no
answers, verdicts or progress.

For a fresh lesson_user, run the browser check in a second terminal. It submits
a solution to the isolated Judge. Screenshots stay under environment/.learning.

```bash
npm install --prefix environment/.learning/browser playwright@1.57.0
environment/.learning/browser/node_modules/.bin/playwright install chromium
NODE_PATH="$PWD/environment/.learning/browser/node_modules" node scripts/learning-browser.cjs
```

Use `scripts/learning-local.sh down` to stop this project while retaining data.
Prepare creates isolated, 30-day local test identities. Run it only with the
project stopped. No staging credentials or managed deployment are involved.

## Runtime profiles

Schema 1 runs reading only. Schema 2 adds the shared completion outbox and
practice consumer. The local helper stages the optional migrations-learning
files with each owning Goose chain on a fresh database. Use Problem 10,
Submission 3 and Learning 2 together. Existing registries require a quiesced
cutover before adopting the practice profile. See the
[owner contract](../../openspec/changes/archive/2026-12-15-add-learning-roadmaps/contracts/submission-practice.md).
The local broker is isolated. Private owner histories use mTLS and supply all
solved-item authority. Managed use requires separate authenticated Kafka
configuration, workload authorization and release integration.

Build from the repository root:

    docker build -f services/learning/Dockerfile -t <registry>/learning:<immutable-tag> .

Context is the repository root; Dockerfile is services/learning/Dockerfile. The
existing pinned Go1.25.8/scratch pattern produces /app/learning and /app/healthcheck,
running UID/GID65532. Codex2 owns image publication/registration and GitOps.
Supply the existing VERSION/COMMIT_SHA/BUILD_TIME/SOURCE_DATE_EPOCH build arguments.
Release uses the same immutable CI image digest verified on staging; a local
review tag is not a release artifact.

Schema 2 also requires LEARNING_PRACTICE_TLS_DIR, LEARNING_SUBMISSION_HISTORY,
LEARNING_QUIZ_HISTORY and KAFKA_BROKERS. Both owners pin LEARNING_HISTORY_CALLER_URI
and bind LEARNING_HISTORY_LISTEN on the private network.

Required process inputs

| Environment name | Requirement |
|---|---|
| LEARNING_DATABASE_URL | Owning learning_db, DML-only runtime login. Remote primary/fallbacks require verified TLS; mount the database CA referenced by the DSN. |
| LEARNING_SCHEMA_VERSION | Pin 1 for reading or 2 for practice after the matching Goose migrations. |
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
[learning.openapi.yaml](../../openspec/changes/archive/2026-12-15-add-learning-roadmaps/contracts/learning.openapi.yaml).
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
- Schema 2 also waits for initial owner recovery before readiness.

Migration and rollback:

Apply the official Learning Goose chain before starting the image. Verify the
target version and grants on the actual database. The credit storage draft is
excluded from the reading process.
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
real PostgreSQL and Redis. Use `--credit` for the separate mixed-practice
fixture. Deployment still requires managed schema, route, history, outbox and
browser checks with actual owner inputs.

## Combined local stack

After starting the isolated Learning project and seeding fixtures, run
`scripts/contest-local.sh --with-learning` from the repository root. This
selects standard builds, a separate local competition network and the same
Learning project on port 8180. It keeps one Submission result consumer,
one Judge worker and the v2 registry. The independent Contest project on
8080 is unaffected. The combined helper refuses legacy streams, outstanding
publications or pending submissions. Never manually edit mapping versions.
Use the owner drain and mapping procedure before adopting a retained registry.
The local combined profile leaves reminder delivery disabled.

Explore /library/algorithm-paths and /admin/learning/edit/algorithm-paths.
Preview a fork, select an eligible branch and complete both prerequisites to
open the practice node. The title names the intended level and goal. Staff
can edit them in the existing definition. Problem verifies public references
over the private workload channel before interactive writes.

## Retained Contest migration

The optional managed migration image uses `RELEASE_PROFILE=5`. It preserves
the four previous formats, adds Learning 2 and appends Problem 10 and Submission
3 from the Practice History profile. S2 selected v5 in PR #270.
The v5 Job requires the scoped GitOps
runner, protected operator bindings and an approved Learning Deployment at zero
replicas. The legacy host entry point refuses v5.

Use the Learning scope for the three participants. Stop admission and drain
the existing Judge queue, jobs and verdict relay before quiescence. The Job
rechecks the drained Submission inventory before preparing writers. A pending
operation requires draining on the current release. The migration writer
advances only compatible Contest streams, retaining all prior facts. A lost
response requires the normal operator fence recovery and a forward deployment.
When Goose 3 is already durable, the next deploy checks the mapping separately
and can finish it without reapplying SQL. A normal restart permits pending
v2 deliveries. Keep old runtimes closed after the first forward-only change.

## Managed candidate

The v5 package includes Learning schema 2 and the Practice History owners.
Publication leaves automatic selection on hold. Render Learning at zero replicas
until the owner upgrades, connection identities and migration checks are complete.
The runtime secret supplies LEARNING_DATABASE_URL with verified PostgreSQL TLS
and LEARNING_REDIS_URL for the read-only logout check. The gateway uses a
dedicated client certificate. The Learning workload uses its service identity
for both history RPCs and its separate Kafka identity for practice ingestion
and completion publication. Broker TLS is mandatory for the S2 gateway URI.
Neither rendering nor publication verifies live event delivery.

## System Design Studio

Use a fresh checkout with the local prerequisites above. The design fixture
uses the learning-design project, gateway 9180 and website 4100. It leaves
the Judge stopped. The browser script needs Playwright and Chromium and
submits the short-link exercise once on a fresh lesson_user account.

```bash
LEARNING_DESIGN_LOCAL=1 scripts/learning-local.sh prepare-activity
scripts/learning-local.sh build
scripts/learning-local.sh start
python3 -B scripts/design-local.py
(cd website && npm ci && NEXT_PUBLIC_API_BASE_URL=http://127.0.0.1:9180 npm run dev -- --hostname 127.0.0.1 --port 4100)
```

In a second terminal run the following from the repository root.

```bash
node scripts/design-browser.cjs
python3 -B scripts/design-acceptance.py
ASTRA_LOCAL_GRADE=1 bash scripts/test-discussion-postgres.sh
```

Open /system-design as design_demo for an unused whiteboard, lesson_user
for feedback or design_reviewer for the grading queue. Use lesson_staff
for roadmap authoring. The existing private accounts file holds these
synthetic sessions. The browser fixture uses the real Auth and Learning
services. The last command reads a local grade from Kafka without committing
offsets and passes it to the Notification consumer in an isolated PostgreSQL
fixture. It checks deduplication and malformed input without activating mail.

For managed rollout, update Analytics and the web readers first. Notification
requires schema 11 over 9. The managed package retains the existing step
10 table for contiguous Goose history. No runtime grants are assigned on
premium_mail and its synthetic-only worker stays off. Give the existing Notification group read access to
astracode.learning.events before enabling this consumer. Confirm group
readiness before Learning writes new facts. Learning 4 adds the design
migration after activity. Its runtime requires SELECT and INSERT on
design_challenges and design_answers and UPDATE limited to brief, status,
reviewer_id and reason on challenges and reviewer_id, grade, score and
graded_at on answers. Enable Envoy --learning --system-design last.
On failure close the route, retain committed outbox work and roll forward
with compatible readers. Do not run a schema downgrade.
