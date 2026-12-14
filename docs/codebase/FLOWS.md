# Execution flows

## Official submission and verdict delivery

```mermaid
sequenceDiagram
  participant C as Client
  participant S as Submission Service
  participant P as Problem Service
  participant DB as submission_db
  participant K as Kafka
  participant W as Judge Worker
  participant E as go-judge
  C->>S: POST /api/v1/submissions
  S->>P: gRPC GetProblem(actor identity)
  S->>DB: insert submission + attempt + outbox (one tx)
  S->>C: pending submission
  S->>K: outbox relay publishes JobMessage
  K->>W: judge.submission.jobs
  W->>P: gRPC GetTestCase
  W->>E: unary gRPC Executor.Exec compiled/executed source
  W->>K: ResultMessage
  K->>S: judge.submission.results
  S->>DB: apply current attempt + replace results (tx)
  S-->>C: submission.updated/completed SSE
```

Code trace:

1. `services/submission/internal/adapter/inbound/http/handler/user/create_submission.go` parses the request and gateway claims.
2. `internal/application/usecase/user/create_submission.go` validates ID/language/source, calls `outbound/problem/grpc_client.go`, allocates an attempt ID, then persists submission/attempt/job outbox through `persistence/postgres/tx_manager.go`.
3. `outbound/outbox/relay.go` polls pending messages and publishes them. The Kafka job contract is `pkg/judge/job_message.go`.
4. `workers/judge/internal/adapter/inbound/kafka/judge_job_consumer.go` distributes claim messages through a pool. `process_judge_job.go` fetches metadata, loads official testcases, executes, sanitizes official data, and publishes.
5. `outbound/testcase/official_loader.go` reads/cache-verifies downloaded ZIPs. `outbound/execute/go_judge_client.go` compiles/runs against executorserver and maps results; it preserves `OUTPUT_LIMIT_EXCEEDED` and expands output capture for known expected-output size.
6. `services/submission/internal/adapter/inbound/kafka/judge_result_consumer.go` invokes `application/usecase/result/apply_judge_result.go`. The event hub then feeds the SSE handler in `adapter/inbound/http/handler/user/submission_events.go`.

## Interactive Run Code

`POST /api/v1/submissions/run` is synchronous. The user handler calls `application/usecase/user/run_code.go`, which validates source/testcase/limit caps from `submission/config/config.yaml`. The Submission gRPC runner calls Judge Worker's `JudgeService.RunCode`; worker gRPC adapter/handler executes through the same go-judge client and returns diagnostic/test outputs. It does not enter Kafka or persist an official submission.

## Self profile statistics

`GET /api/v1/me/profile-stats` follows gateway-derived authenticated claims to a Submission-only use case. It issues a fixed set of PostgreSQL aggregate/group queries in one owning read-only repeatable-read transaction over the caller's `submissions` rows for totals, distinct attempted problems, current terminal verdicts, languages, and the last 365 UTC submission days. A concurrent submission or rejudge cannot mix observations across totals, verdicts, languages and activity. Failed or canceled reads return no partial aggregates. Unverified enclosing transactions are refused rather than silently using weaker isolation. It has no Auth/Problem dependency and does not load paginated submission history into the application.

## Public competitive profile statistics

`GET /api/v1/users/:username/profile-stats` is public at the gateway but is owned by Submission. Its use case first calls Auth's internal `PublicUserService.ResolvePublicUser(username)`, which is the source of truth for a stable ID and active/non-suspended public visibility. Only then does Submission execute the same bounded aggregate queries against `submission_db` using that ID. It returns totals, current-status verdict/language distributions and the 365-day UTC activity series only—never individual submissions, source code, testcases, ranking or rating. Auth `NotFound` is mapped to the same public-profile not-found response for missing, inactive and suspended accounts; an Auth timeout/unavailable error becomes 503. A suspension immediately after resolve can race with the read, so visibility is rechecked on the next request rather than cached.

## Public user discovery

`GET /api/v1/users/search?q=...` is a public gateway route to Auth. The Auth use case trims and bounds the query, and its PostgreSQL repository applies a parameterized case-insensitive username/full-name match with literal LIKE wildcard escaping. The database query restricts results and pagination totals to `is_active = true AND is_suspended = false`, matching public-profile visibility. It returns only public identity preview fields for browser navigation to `/u/{username}`; no Submission dependency or public judging statistics are involved.

## Authentication and revocation

Auth handlers call use cases in `services/auth/internal/application/usecase/auth/`. Registration creates an inactive user, sends mail through SMTP and verification activates it. Verification and password-reset tokens are hashed and maintain separate purpose-scoped latest-token and cooldown state in Redis, so issuing or consuming one purpose cannot replace or consume the other. Login and refresh both load the current user and reject inactive or suspended accounts before issuing tokens. Logout-all records an issued-at threshold in Redis. An admin suspension, authenticated password change, and successful password reset write the same threshold before their database mutation, which immediately rejects access tokens issued at or before that moment in protected-service middleware; password persistence failure therefore returns an error while keeping old sessions invalidated. Password reset atomically consumes its one-time Redis token before this invalidation step, so any later failure requires the user to request a new reset token rather than allowing replay. Unsuspension leaves the threshold in place and therefore requires a new login. Protected gateway routes validate the cookie JWT and propagate identity headers; each receiving service's `pkg/middleware/auth.go` checks the Redis threshold and installs typed claims in Gin context. Role checks follow with `pkg/middleware/role.go`.

## Testcase upload and worker delivery

Testcase upload goes from the shared Problem authoring HTTP handler -> testcase use case -> MinIO storage + `test_cases` upsert. A User must own the hidden Problem; Moderator/Admin may manage arbitrary Problems. The upload checks permission, validates the ZIP and stages it in MinIO under a fresh immutable key before taking the Problem row lock to attach or replace the metadata row, and checks permission again under the lock. Deleting a package removes only the metadata row; physical objects are reclaimed manually by `go run ./cmd/reconcile-testcase-objects` from `services/problem` during a quiesced maintenance window. Worker `GetTestCase` gRPC receives only a problem ID and returns presigned access metadata. The Worker loader validates ZIP metadata, limits compressed/extracted bytes, rejects symlinks/path escape, pairs numeric files and keeps a content checksum for provenance, and caches each downloaded object in its own generation directory.

Problem authoring keeps public statement prose, input format, output format, public examples, and private testcase bundles separate. Legacy statement normalization is run manually through `services/problem/cmd/backfill-problem-formats`: it first reports eligible/skipped rows, and only `--apply` writes all three text fields for one row atomically. It never reads or changes private testcase bundles.

## Rejudge

An admin rejudge route creates a new attempt ID and resets the mutable Submission state, then enqueues a new job via the same outbox path (`application/usecase/admin/rejudge_submission.go`). A result is applied only to the current matching attempt, preventing stale worker results from overwriting a subsequent rejudge.

## Track-aware catalog and admission

Catalog list/count share caller eligibility, author, supported track, difficulty,
literal title/slug search, tag and visibility predicates. Creation time descending
with identity descending breaks ties. Public content is Published DSA only;
privileged User premium reads report not found before ownership-specific errors.
Staff inspection never supplies learner Run/Submit authority.

Creation omission defaults to DSA; explicit null/empty/malformed/reserved track is
invalid. Mutation loads the row under the existing lock, validates classification,
checks authorization/ownership/visibility and denies premium before comparing track.
Only an eligible DSA mutation can conflict (409) on reclassification; it commits no
partial fields/tags. Premium mutations uniformly fail (403), including for staff.

GetProblem caches role-independent metadata in `problem:submission:v2:` and validates
track on every read; incomplete/corrupt entries reload canonical state. Unknown
stored classification and all premium admission fail closed. A strict consumer maps
missing/unknown response track to unavailable (503), supported premium to not found
(404), before Run execution or Submission/Attempt/Outbox writes. Existing session
cutoffs/verified role claims remain authoritative; refresh behavior is unchanged.

## Diagnostic correlation and telemetry (M0-14)

Gateway normalization, shared HTTP context and chained unary/stream gRPC
interceptors carry one canonical diagnostic correlation ID. Create/rejudge puts
optional legacy `correlation_id` in the transactionally persisted job; relay
publishes the original bytes, Worker restores context and the result/committed
verdict retain correlation. Canonical AttemptID is the deterministic fallback,
with `legacy_attempt` provenance retained when equal on reconstruction. This
does not change authorization, durable retry/offset policy or AttemptID fencing.
Completion/SSE/probe records and private metrics are bounded observations; their
availability does not authorize processing or decide core readiness/clean drain.
See [baseline operations](../architecture/reliability-observability.md) for field,
privacy, query, freshness and deployment boundaries.

## Contest lifecycle and results

Admin creation persists an idempotent draft with four numeric DSA problem IDs and
a90-minute window. Confirming or rescheduling records a recoverable intent before
the authenticated Problem reservation call and confirms only complete matching
evidence. That private adapter is pending; missing dependencies return503 and
never create a fake confirmed schedule. Public reads hide draft details and
pre-start problem IDs. Registration stores one identity and its required shared
outbox publication in the same Contest transaction.

The pending Submission bridge retains an operation/submission identity before
Contest admission, obtains Problem-owned admitted metadata, and commits its own
submission/AttemptID/judge outbox atomically. Contest admission uses primary time
in [start,end) and recovers immutable evidence after closure; practice stays
independent. The standalone binary keeps submission/reminder capability disabled
until actual private dependencies are wired.

Configured Sarama judged consumption validates the permanent event, applies its
current contribution and receipt atomically, then marks the contiguous offset.
Malformed/conflicting records are durably quarantined before acknowledgement;
storage errors cannot advance the offset. Rejudges replace contributions rather
than adding solves. Completion time/event arrival never supplies ranking time.

Contest durably closes admission and stores a stable request UUID before calling
Submission. Ordinary reconciliation batches of at most100 refresh live rows only;
UNKNOWN/IN_FLIGHT/current pending work keeps completion pending. Finalization
requires one immutable durable Submission snapshot covering the complete admitted
set and terminal current attempts at one owning cutoff. Independent batches, even
with matching identifiers, cannot authorize freezing. Exact snapshot inputs,
immutable final standings and standings-finalized publication commit together.
Lost replies/concurrent retries recover the same result. Newer local observations
and later contradictory judgments retain explicit pending corrections referencing
frozen standings/snapshot/rating inputs; they do not reopen results or rerate.
Trusted Admins can list pending corrections; execution/approval UI is deferred.
The local integration applies ratings separately after a complete historical eligibility snapshot. Rating history and the finished publication commit together. The runtime uses its existing bounded polling/ticker
mechanisms; no new scheduler or ranking infrastructure is introduced.

The Contest statement authority returns only current confirmed selection,
registration and primary-time evidence. Registered participants gain read-only
access at starts_at inclusive and retain it after ends_at without automatic expiry.
Problem rechecks current authentication/account/content restrictions per read and
returns only its safe statement DTO. No result/rating completion dependency,
automatic problem publication, testcase/reference-solution access or hidden-problem
practice permission is introduced. Original admission recovery stays independent;
new submission admission still uses the exclusive end.

## Learning practice

After following a roadmap, a learner can mark an eligible reading and resume
the next incomplete node from the home page. The client resolves visible
Problem IDs through the catalog and opens practice in a separate tab. On
return it reloads personal progress. No client action awards practice credit.

Submission commits the judged result and its outbox publication together.
Problem does the same for a Quiz evaluation. Only successful DSA practice
outside a Contest enters the corresponding owner history. Kafka wakes Learning
to replay original facts over mTLS. A positive delivery needs a matching durable
receipt before acknowledgement. Assignment replays from zero, so history
covers missed deliveries. Unknown types, cursor gaps and digest conflicts stop
advancement. A node completes once its reading, practice and prerequisites hold.
