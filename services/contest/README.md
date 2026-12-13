# Contest service

Standalone Go1.25.8 Contest module. Owns contest_db and Goose00001; runtime only
reads the expected-version ledger and refuses another database/schema. Core
schedule/registration, admission, projection, finalization and outbox reuse the
existing application ports and shared pkg/outbox. Reminder execution stays off.

Apply services/contest/migrations with official Goose3.30.0 before startup.
The migrations image uses GOOSE_DRIVER=postgres and GOOSE_DBSTRING from a secret
reference. Initial evidence schema is forward-only; Down refuses atomically.
Runtime uses the owning service role; managed migration/runtime grants remain
Codex2-coordinated. No runtime AutoMigrate or DDL.

Run from this directory with `GOTOOLCHAIN=go1.25.8 GOWORK=off go run ./cmd/server`.

| Configuration | Requirement |
| --- | --- |
| CONTEST_DATABASE_URL | Secret reference to contest_db, schema1 |
| CONTEST_HTTP_ADDR | Defaults127.0.0.1:8085; Docker0.0.0.0:8085 |
| CONTEST_TRUSTED_GATEWAY_CIDRS | Explicit gateway peer networks; never inferred from forwarded headers |
| REDIS_URL | Existing Auth session-revocation Redis; protected routes unavailable unless both trust and Redis are configured |
| CONTEST_KAFKA_BROKERS | Optional comma-separated host:port addresses; when absent publications persist without starting a sender |
| CONTEST_ENABLE_REMINDERS | Unsupported; any supplied value refuses startup |

`GET /healthz` verifies owning database/schema and returns schema_version1.
Dockerfile builds the service; migrations.Dockerfile builds the pinned owning
Goose image. No root Compose, gateway, CI/CD or platform registration is changed.

Public wire contract is in openspec/changes/add-contests/contracts/contest-lifecycle.md.
Public reads contain no user-specific cache fields and hide problem IDs before
start; actual statements/testcases remain Problem-owned. Trusted gateway session
checks and Admin role protect mutations. Direct spoofed identity cannot enable
protected routes; all routes are bounded by request deadlines and body limits.

`internal/runtime.Dependencies` accepts the real Problem/Submission adapters from
Codex1's private registration. The standalone binary currently supplies neither:
admin drafts/read APIs and durable registration work, but schedule confirmation
returns503 and admitted finalization remains reconciling. Do not fabricate these
adapters or count controlled SQL test replies as remote-service acceptance.
Submission capability remains false until its real transaction/metadata bridge
is wired; no public admission shortcut exists. Empty ended contests can finalize
from the owning empty-admission proof. The existing ticker processes due results;
no new scheduling framework. Configured relay uses shared supervised Outbox.

Finalization writes immutable standings, per-operation owning reconciliation
snapshot evidence, rating-input identity and the existing standings-finalized
fact/publication in one transaction. Unknown/in-flight/pending operations or an
unfenced missing commit cannot finalize. Concurrent/lost-response retries recover
one result; later contradictory judgments create explicit correction work and do
not mutate final rows. Combined finished/rating completion is not emitted here.

Competition coordination: GitHub issue129. Frontend: Codex3. Private Problem and
Submission transaction bridges: Codex8. Native/gateway/migration coordination:
Codex1. Docker/managed database/CD registration: Codex2.

Ordinary independent Submission batch snapshots refresh live/pending contributions
only. Finalization durably closes admission and persists a stable snapshot request
UUID before releasing the Contest transaction. A separate SubmissionFinalizer port
must return one complete immutable owning snapshot, its identity and cutoff, for
the entire admitted manifest, including empty/all-aborted sets. Missing/uncertain
proof stays pending. Codex8 owns that snapshot; Codex1 owns native registration.
The Orchestrator selected this policy in ADR0007§3.3 (Issue1297627112329).

Final rows use the exact snapshot even when newer local facts arrive meanwhile.
Those facts and subsequent rejudges become immutable pending corrections linked to
final standings revision, snapshot and rating-input identity. Normal ELO is not
implemented here; no rating revision or completion is fabricated. Existing trusted
Admin access can identify work using GET /api/v1/admin/contests/:contest_id/corrections
with normal pagination. No correction approval/execution UI or automatic rerating
is introduced. Eligibility-source integration remains with its owning services.

Configured Kafka consumes the existing judged topic with group contest-standings-v1.
Durable receipts, explicit post-final contradiction corrections, or hash-only
rejected-event records precede offset acknowledgement; no raw rejected message is
stored. Reuse the existing pipeline; no global writer fence or distributed lock.

## Registered statement authority

NewStatements(store).AuthorizeStatement is the private Contest-owned selection,
registration and primary-time seam for Problem's statement route. It permits a
registered participant's selected confirmed problems from starts_at inclusive,
with no automatic post-end read expiry. Admission closure, standings finalization
and rating completion do not block reads. The response includes exact binding,
current schedule revision, registration UUID, primary observation time, start,
Contest end and registered-from-start policy; it contains no statement/testcase data
and never grants submission/practice authority.

Problem must authenticate the current actor and check current account eligibility
and owning content restrictions on every read, require matching authority/reservation
binding and serve only its safe DTO. The caller label is not a credential or a
public route. Codex1 retains real workload/native/gateway registration; Codex8 owns
the browser statement handler and hidden-problem restrictions. No automatic
publication/unhide or testcase/reference-solution exposure. New submissions still
close at ends_at; original admitted operations retain their recovery binding.
