# Notification Foundation

Foundation-only implementation for `add-notifications-core`, F01–F09. No inbox handler, moderation/digest
consumer, SSE endpoint, SMTP adapter, reminder client or managed worker is enabled. Those remain independent
single-owner child changes. Read the permanent [program](../../docs/architecture/notification/program.md),
[onboarding](../../docs/architecture/notification/onboarding.md), [authorization](../../docs/architecture/notification/authorization.md)
and [contract ownership](../../docs/architecture/contracts/notification/contract-management.md).

## Structure and commands

Domain owns Actor/tickets, safe entities/errors and typed native values. Application outbound ports define
Notification-owned use cases' boundaries; they are not external protobuf contracts. Inbound base validates
injected accepted event artifacts and fences partition offsets. Outbound PostgreSQL owns schema checks and
atomic receipt/disposition/SQL-writer transactions. Feature owners supply reviewed SQL mutations, never RPCs
inside a transaction. Testkit is synthetic and is never composed into the server. Container/cmd expose only
loopback health after runtime-role/schema validation; no business route is registered.

```sh
GOTOOLCHAIN=go1.25.8 go test -race ./services/notification/...
GOTOOLCHAIN=go1.25.8 make test-notification-unit SLICE=inbox
GOTOOLCHAIN=go1.25.8 make test-notification-unit SLICE=moderation
GOTOOLCHAIN=go1.25.8 make test-notification-unit SLICE=realtime
make test-notification-contracts
make generate-notification-contracts  # checks only; no external wire set is approved/generated
```

The three probes test shared policies, transactions/events and session/ticket boundaries. They do not prove
feature implementations, physical SMTP fencing, strict commit deadlines, remote services or managed readiness.
New shared-interface changes require a concrete compatibility reason, coordinated owner review, updated manifest
hashes/examples/tests and adopting contributor notice. `contracts.json` pins the reviewed REST r1/hash/source and
the implementation-candidate Go interfaces. Gate 2 has not been self-approved.

## Owning database

Only Notification owns `notification_db`; no external SQL/FK exists. Goose v3.30.0 migration 00001 creates the
11 reviewed tables. Corrective Goose00002 adds NULL-safe grant/launch, outcome and exact effect-origin constraints;
00001 and its original evidence remain unchanged. See [focused SQL evidence](../../docs/architecture/notification/evidence/add-notifications-core/sql-reproductions.md). Startup reads the owning Goose
version (2) and checks the nonowner, nonsuperuser runtime role has no CREATE or Goose mutation privilege.
Schema DDL runs exclusively through the migration identity. Fixture role grants are demonstrated in the owning
harness; actual deployment provisioning/secret injection remains separately approved platform work.

```sh
# Requires a separately granted local resource window; never use a production DSN.
NOTIFICATION_FIXTURE_ALLOW=1 NOTIFICATION_RESOURCE_AUTH_REF=approved-window-reference \
  GOTOOLCHAIN=go1.25.8 make test-notification-db SLICE=foundation
```

Harness: local default Docker engine only, cooperating fixture lock + active-fixture check, one PostgreSQL15.6
container, 1 CPU/512MiB/300s, tmpfs/no host data volume, loopback port, random transient credentials, immutable
source/fixture marker, restricted runtime identity, race-enabled tests and independent cleanup. Every public invocation uses one supervisor/lock/deadline;
inherited enrollment/state is rejected. Name and ownership are assigned before create/start. Failed tests still
produce cleanup/timing/resource receipts. The original resource window is consumed; modified SQL acceptance
passed in one newly authorized14.813992s run; see [corrected SQL receipt](../../docs/architecture/notification/evidence/add-notifications-core/owning-sql-corrected.json).
That window is consumed; no further run is implied. No automatic retry; a SIGKILL/host or Docker-daemon failure can
prevent cleanup and must be reported/escalated using the recorded name/owner, never treated as success. It tests migration
up/down/up, version mismatch, uniqueness, channel restrictions, atomicity, duplicate races and rollback. Ordinary
unit runs skip the SQL tests; that skip is never SQL acceptance. `scripts/test-postgres-integration.sh` registers
the suite but requires explicit resource enrollment before running it. No new cloud/remote resource is implied.

Goose source v3.30.0 requires Go1.26. The fixture instead verifies the checksum-pinned official release binary;
Go module tests remain on1.25.8. Protoc36.1 official archive/checksum and Go plugin versions are pinned; default
contract checks perform descriptor syntax and a deterministic temporary self-owned generator/compile probe only. Scoped external generation requires owner-approved source hashes
and promotion into `proto/`, then generation/compile evidence in the same reviewed changeset. No unapproved
external server interface is generated to make a probe compile.

## Ingress and disabled runtime

The actual platform owner approved bounded X-Token-Exp propagation and tests. Caller headers are stripped;
only the same credential's exact integer expiry matching native verified JWT metadata is forwarded. Existing
core authorization and route inventory are unchanged. Notification's header mapper requires a verified gateway
TLS certificate URI configured by trusted composition, canonical identity/timestamps, fresh expiry and revocation
evidence. Direct plaintext/forged headers are rejected. Actual certificate/listener wiring and public Notification
route activation remain integration/platform gates. The Foundation server does not wire this API adapter.

## Evidence and readiness

Permanent evidence: [Apply authority](../../docs/architecture/notification/foundation-apply-evidence.md),
[authorized SQL result](../../docs/architecture/notification/evidence/add-notifications-core/owning-sql.json).
F-READY stays unpublished until independent Gate2, normal merge/staging/archive/post-merge CI and accountable
publication. A later publication commit records a verified ancestor `ready_commit`; members branch from a verified
develop commit containing that record, checked by `scripts/notification/member-baseline.py`, not the earlier
pre-publication checkpoint. No deployment, activation, merge or archive is authorized by this README.

## Disabled staging dependency

The owning Dockerfile and local exec health/schema probe are registered in the combined V3 release
inventory and the protected S2 staging render. Notification remains at zero replicas, default-disabled,
with no public Service/Ingress/route or business worker. Historical V1 and M0-14 V2 retain their own exact
inventories; V3 adds Notification/schema2 as the fourth database owner and preserves monitoring behavior.
See the [release compatibility contract](../../docs/architecture/notification/delivery/README.md).

Reconciled source `5060de6ca718474ac9f20cfd253e99fe3b06f3cc` passed
[hosted CI](https://github.com/nvawntien/astracode/actions/runs/48591974646), including actual Go1.25.8
`make test-quick` and `make test`, release/reader/admission regressions and immutable image builds.
New packages default to complete reader format2; historical format1 artifacts remain readable, while
incompatible current-source format1 emission rejects. No host package or protected executor was installed.

F01–F09 historical source acceptance remains9/9; the new reconciliation has [Codex10 technical PASS](https://github.com/nvawntien/astracode/pull/95#issuecomment-7592830408).
Required cross-tool/human review and protected Gate2 remain outstanding. Actual managed identities/TLS, bootstrap, same-map V3 fallback,
reader/executor promotion, disabled staging, archive/postmerge and F-READY publication remain separately gated.
Source checks and image builds do not prove managed or staging acceptance. No old resource grant is reused.

## Effect-target repair schema3

The owning migration prefix now includes additive `00003_effect_target_insert_guard.sql`;
runtime expects schema3 and rejects schema2 or future versions. Frozen00001/00002 are
unchanged. The accepted write fence rejects late/concurrent ambiguous target origins;
its table/helper must remain owner-private, including effective column/group privileges.
Migration3 refuses Down and requires a reviewed compatible forward recovery release.
Local PostgreSQL regressions pass; managed grant/release bindings remain a Codex2
handoff and are not implied by source promotion. No business capability is enabled.

## Minimum Inbox and Realtime runtime

Integration source adds an explicit `NOTIFICATION_ENABLE_FEATURES=inbox,realtime`
mode. An unset selector retains disabled Foundation; other values fail startup.
This mode uses the existing Inbox persistence/use cases and Realtime version hub,
not a second implementation. It requires the owning Foundation migration promotion
and actual SQL acceptance before activation. No migration or DDL runs at startup.

Required configuration (names only; never commit values):

- `NOTIFICATION_DATABASE_URL`: owning runtime role/notification_db, existing schema gate.
- `NOTIFICATION_LISTEN_ADDRESS`: HTTPS listener address, normally `:8084`.
- `NOTIFICATION_TLS_CERT_FILE`, `NOTIFICATION_TLS_KEY_FILE`: server certificate/private key.
- `NOTIFICATION_GATEWAY_CA_FILE`: CA PEM used to verify mandatory client certificates.
- `NOTIFICATION_GATEWAY_URI`: exact verified gateway SPIFFE certificate URI.
- `NOTIFICATION_ALLOWED_ORIGIN`: exact HTTPS website origin, without trailing slash.
- `NOTIFICATION_REDIS_URL`: same Redis database as Auth logout-all cutoff storage.
- `NOTIFICATION_TICKET_KEY_FILE`: dedicated raw signing key, at least32bytes; consistent across restarts/replicas.
- `NOTIFICATION_TICKET_KEY_ID`: dedicated signing key identifier.

The server registers GET `/api/v1/notifications` (page/limit), GET
`/api/v1/notifications/unread-count`, PATCH
`/api/v1/notifications/:notification_id/read` (`{"is_read":true}`), POST
`/api/v1/notifications/events/ticket`, GET `/events/notifications?ticket=…`,
and GET `/healthz`. API authentication requires verified gateway TLS and original
sanitized JWT metadata. Streams authenticate using the existing signed actor/session
ticket and recheck revocation for output. Health checks use the same TLS listener
and verify database availability; the existing plaintext healthcheck command applies
only to disabled Foundation. No request logger is installed. Never log ticket queries.

Codex2 owns gateway activation, certificate mounts and health probe registration.
The existing Envoy generator now supports an explicit default-off Notification
profile; see [exact render/mount requirements](../../envoy/README.md#notification-opt-in-profile).
Four API operations require gateway JWT validation; SSE uses its ticket with
timeout0/idle75s. The upstream verifies the Notification server DNS SAN and presents
a dedicated gateway client certificate. No raw caller identity fallback exists.
Source/profile generation alone does not activate external routes; see Issue94.

Frontend51f4da9e already matches these routes and decimal-string version encoding.
Enable its existing `NEXT_PUBLIC_NOTIFICATIONS_ENABLED=true` build setting only
after gateway configuration and live acceptance. Smoke: sign in, list/count,
mark one visible item read, confirm the count and SSE changed version, then
reconnect with a fresh ticket and switch accounts; old account state must clear.
Digest, Moderation producers, Email and Reminders remain unregistered here.

### Enabled-mode exec health probe

The existing `/app/healthcheck` now supports `NOTIFICATION_ENABLE_FEATURES=inbox,realtime`.
Set `NOTIFICATION_HEALTH_URL` to the HTTPS `/healthz` URL whose hostname matches the
server certificate, `NOTIFICATION_HEALTH_CA_FILE` to its CA PEM, and
`NOTIFICATION_HEALTH_CERT_FILE` / `NOTIFICATION_HEALTH_KEY_FILE` to dedicated probe
client credentials accepted by the runtime's client CA. Trust and hostname checks
are mandatory; redirects, missing credentials and plain HTTP fail closed. The
probe retains its owning schema check and existing two-second HTTP/four-second
operation bounds. Enabled mode rejects `--snapshot`: an active service cannot
claim disabled/no-effects evidence. With the feature selector unset, the existing
loopback HTTP probe and disabled snapshot behavior are unchanged. Credential mounts,
URLs and GitOps probe configuration remain Codex2-owned; no secret reference is
assumed by this source change.

### Moderation event consumer (independent opt-in)

Set `NOTIFICATION_ENABLE_MODERATION=true` only with
`NOTIFICATION_ENABLE_FEATURES=inbox,realtime`. Empty/false starts no Kafka client.
Use existing `KAFKA_BROKERS` (comma-separated host:port) through the existing private
broker topology. The fixed group `notification-moderation-v1` reads the existing
`astracode.problem.events` topic from the oldest uncommitted position. No new topic,
envelope, Inbox table, Email, Directory, Digest or Reminder worker is introduced.

The decoder reads the authoritative accepted event artifacts from
`/app/contracts/events`; `NOTIFICATION_EVENT_CONTRACTS_DIR` can point to that same
read-only artifact set for direct local execution. The existing service image must
package `docs/architecture/contracts/events` there, coordinated with Codex2. Missing
or invalid schemas and unavailable broker/group registration fail startup. Group
construction and readiness share a five-second startup budget; the running worker
uses the service lifetime context, never that expiring startup context.

The adopted PR100 `63143596` author-outcome mapper/writer and claim processor use
Foundation `Store.ApplyFactOnce`: receipt, effects, disposition, Inbox row and
recipient version share the owning transaction. The canonical event author UUID
is the recipient; no HTTP/browser recipient is accepted. Each persistence attempt
has a two-second context. Only confirmed durable dispositions reach the existing
partition frontier and offset marking. Replay preserves the original fact/effect;
conflicting identity/digest holds the position and stops the consumer without skip.
Unavailable storage/transport permits at most three attempts with bounded backoff;
normal rebalances rejoin and retain the failed-attempt budget. Terminal conflict
wins over simultaneous transport failure/cancellation.

The existing App owns cancellation/join and group cleanup. A worker failure stops
HTTP/SSE; shutdown timeout terminates the process before releasing shared database
or Redis dependencies under a live worker. Pre-start unused clients are closed
without extending the startup deadline. No event identifiers, payload, mailbox,
ticket, broker credentials or raw dependency errors enter logs.

This source does not create an authorized moderation operation in Problem. The
first product smoke must originate in a real owning moderation transaction and its
existing Outbox relay. Codec fixtures and SQL/broker tests are software acceptance,
not a business-event/browser demonstration. Deploy schema3/grants, runtime bindings,
accepted consumer, verified gateway profile, then builder-enabled frontend; revoke
the consumer opt-in for rollback without deleting offsets or database histories.
