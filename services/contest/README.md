# Contest service

Go 1.25.8 Contest module. Owns contest_db and Goose versions 1–2; runtime only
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
| CONTEST_DATABASE_URL | Secret reference to contest_db, schema 2 |
| CONTEST_HTTP_ADDR | Defaults127.0.0.1:8085; Docker0.0.0.0:8085 |
| CONTEST_TRUSTED_GATEWAY_CIDRS | Explicit gateway peer networks; never inferred from forwarded headers |
| REDIS_URL | Existing Auth session-revocation Redis; protected routes unavailable unless both trust and Redis are configured |
| CONTEST_KAFKA_BROKERS | Optional comma-separated host:port addresses; when absent publications persist without starting a sender |
| CONTEST_ENABLE_REMINDERS | Physical delivery remains disabled. Any supplied value refuses startup |
| CONTEST_PRIVATE_ENABLE_REMINDER_AUTHORITY | Defaults off. Only `true` selects the private r2 authority |
| CONTEST_PRIVATE_LISTEN_ADDRESS | Private or loopback IP and nonzero port distinct from HTTP |
| CONTEST_PRIVATE_NOTIFICATION_URI | Notification workload SPIFFE URI |
| CONTEST_PRIVATE_TLS_CERT_FILE, CONTEST_PRIVATE_TLS_KEY_FILE, CONTEST_PRIVATE_CLIENT_CA_FILE | Mounted server identity and client trust roots for verified mutual TLS |

The private listener exposes only Authorize, Resolve and RecordOutcome through
the approved r2 contract. It uses Contest's schema-verified transactional store
with at most two concurrent calls and two seconds per call. Selecting it
requires separate runtime approval and durable joint verification under
[ADR-0014](../../docs/architecture/adr/0014-contest-reminder-authorization.md).
It starts no scheduler or delivery worker.

`GET /healthz` verifies owning database/schema and returns schema_version 2.
Dockerfile builds the service; migrations.Dockerfile builds the pinned owning
Goose image. Local registration uses an opt-in Compose overlay and generated Envoy configuration.

Public wire contract is in openspec/changes/archive/2026-12-15-add-contests/contracts/contest-lifecycle.md.
Public reads contain no user-specific cache fields and hide problem IDs before
start; actual statements/testcases remain Problem-owned. Trusted gateway session
checks and Admin role protect mutations. Direct spoofed identity cannot enable
protected routes; all routes are bounded by request deadlines and body limits.

The runtime composes Management, Queries, Results and RatingQueries with Wire.
The isolated Compose overlay supplies mutually authenticated Problem reservation,
statement, Submission reconciliation and Auth history endpoints. Missing owners
block the corresponding actions. The existing ticker processes results and
ratings separately. The configured relay uses the shared supervised Outbox.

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
final standings revision, snapshot and rating-input identity. Normal rating application uses the immutable input and historic Auth proof. Existing trusted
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

## Local browser demo

Use Go 1.25.8, Docker Compose, OpenSSL, Linux ACL tools, Python 3 with requests,
and Node 22. Run from the repository root with the normal development ports
free. This project uses separate Compose volumes and local certificates.
Keep the generated environment/.contest directory private and with its volumes.

```sh
COMPOSE_PARALLEL_LIMIT=2 scripts/contest-local.sh
# Only when you need four unused exercises, including on a fresh database
python3 scripts/contest-problems.py
(cd website && { test -f .env.local || cp .env.example .env.local; } && npm ci && npm run dev)
```

Open http://localhost:3000/login in three browser profiles. Retrieve the random
passwords locally from environment/.contest/accounts.json (mode 0600). The
demo-only Auth command creates contest_host, contest_learner_a and
contest_learner_b on first start through Auth's user repository. Sign in normally.

1. As contest_host visit /admin/contests/new. Select the four exercises with the
   same generated prefix. Choose a local start two or three minutes ahead,
   create the draft, check both times, then confirm the schedule. Only Admin
   may schedule. Ordinary builds use 90 minutes. The local contestdemo build
   creates three-minute rounds.
2. In both learner profiles open /contests, register and wait for the countdown.
   Open River Crossing, select Python and submit the following code.

   ```python
   a, b = map(int, input().split())
   print(a + b)
   ```

3. For a penalty, have B submit subtraction first and then correct it. A can
   solve Summit by changing the last line to `print(max(a, b))`. Open standings,
   compare the per-problem attempts and refresh to verify recovery.
4. After close, wait for final standings and the separate rating application.
   Visit /profile for history. From the finished round in /admin/contests,
   explicitly publish each reviewed problem for practice.

The local overlay selects a bounded release with no F-22 or disciplinary
authority for 30 days from first startup. Missing historical eligibility blocks
rating. Do not deploy the demo profile. Starting-soon facts use the existing scheduler and outbox. Delivery is disabled
pending ADR-0014 joint acceptance. Registration, standings-finalized and finished
events are sent through the transactional outbox. Kafka publication alone
does not establish receipt or delivery to an inbox.

### Standard release

Use the ordinary Contest and Problem builds. Set `CONTEST_RATING_AUTH_ADDRESS`
to the private Auth RatingAccounts endpoint. Auth reads historical state with
its scoped reader. A current visibility response cannot supply history.
The release needs both `CONTEST_DQ_POLICY=unsupported-disqualification-release-v1`
and `CONTEST_F22_POLICY=unsupported-f22-release-v1`. Supply approved canonical
UTC instants in `CONTEST_POLICY_START` and `CONTEST_POLICY_END`. Both creation
and the rating cutoff must fall inside that half-open interval. Creation
binds the exact pair and interval. An older round, a changed interval or
missing account history leaves a nonempty application pending. Preserve the
original configuration through recovery. Stop using these policies when
either capability is introduced.

The standard scheduler additionally requires `CONTEST_REMINDER_FACTS=true`,
the private authority, Kafka brokers and the shared `KAFKA_TLS_*` profile.
Only Notification can select delivery. See the [managed component](../../infra/kubernetes/components/contest/README.md).
