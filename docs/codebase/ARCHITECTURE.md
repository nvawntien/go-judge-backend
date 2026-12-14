# Architecture

## Service boundaries and layers

All four Go runtime components follow the same directional dependency pattern: inbound adapters call application inbound ports/use cases; use cases depend on outbound ports; outbound adapters own databases, brokers, storage, or RPC clients. `internal/container/providers.go` in each service is the concrete composition root consumed by the Wire entrypoint in `cmd/server/wire.go`.

| Runtime | Responsibility | Inbound | Outbound |
| --- | --- | --- | --- |
| Auth | Identity, sessions, roles, user suspension and profile media | Gin HTTP, gRPC `PublicUserService` | PostgreSQL, Redis, JWT signer, bcrypt, SMTP, MinIO |
| Problem | Problem catalogue and testcase administration | Gin HTTP, gRPC `ProblemService` | PostgreSQL, Redis submission-eligibility cache, MinIO presigned URLs |
| Submission | Submission lifecycle and client result delivery | Gin HTTP/SSE, Kafka result consumer | PostgreSQL, Kafka, Auth gRPC, Problem gRPC, Judge gRPC |
| Judge Worker | Durable judging and synchronous run-code service | Kafka job consumer, gRPC `JudgeService` | Problem gRPC, unary go-judge gRPC executor, Kafka results, local testcase cache |

Auth, Problem, and Submission verify their owning PostgreSQL schema at the
composition root before constructing components that serve traffic or run
background work. A dedicated Goose runner manages SQL versions using a
dedicated database login and history per service. Judge Worker continues to access
Problem metadata through gRPC. [Data ownership](DATA.md)

## Communication graph

```mermaid
flowchart TB
  gateway[Envoy]
  auth[Auth]
  problem[Problem]
  submission[Submission]
  worker[Judge Worker]
  pg[(PostgreSQL)]
  redis[(Redis)]
  minio[(MinIO)]
  kafka[(Kafka)]
  executor[go-judge]
  gateway -->|HTTP + gateway JWT headers| auth & problem & submission
  auth --> pg & redis & minio
  problem --> pg & minio
  submission --> pg
  submission -->|PublicUserService.ResolvePublicUser gRPC| auth
  submission -->|ProblemService.GetProblem gRPC| problem
  submission -->|JudgeService.RunCode gRPC| worker
  submission -->|judge.submission.jobs| kafka
  kafka -->|jobs consumer group| worker
  worker -->|ProblemService.GetTestCase gRPC| problem
  worker -->|signed HTTP download| minio
  worker -->|unary gRPC Executor.Exec| executor
  worker -->|judge.submission.results| kafka
  kafka -->|results consumer group| submission
```

### Synchronous paths

* Client -> gateway -> Gin services: The explicit Envoy route inventory is authoritative for public exposure. Service routers may contain endpoints that are not necessarily routed publicly; compare `envoy/routes.json` with router files before changing an API.
* Submission -> Problem gRPC `GetProblem`: verifies canonical problem metadata/access before persisting a submission (`services/submission/internal/adapter/outbound/problem/grpc_client.go`).
* Submission -> Auth gRPC `ResolvePublicUser`: resolves an active, non-suspended username to a stable user ID before serving public competitive aggregates. Auth owns this visibility decision; Submission then reads only its own database.
* Submission -> Judge Worker gRPC `RunCode`: serves the interactive `/api/v1/submissions/run` feature, with request validation/limits in the Submission use case and worker execution adapter.
* Judge Worker -> Problem gRPC `GetTestCase`: obtains a presigned testcase ZIP URL, count and version; the worker downloads it itself (`workers/judge/internal/adapter/outbound/problem/grpc_metadata_reader.go`).
* Judge Worker -> go-judge: persistent internal gRPC connection to unary `Executor.Exec`; compilation/execution commands and limits are built in `workers/judge/internal/adapter/outbound/execute/go_judge_client.go`.

### Asynchronous paths

| Source | Contract | Destination | Purpose |
| --- | --- | --- | --- |
| Submission outbox relay | `judge.submission.jobs`, `pkg/judge.JobMessage` | Judge Worker Kafka consumer group | Durable official-judge request |
| Judge Worker | `judge.submission.results`, `pkg/judge.ResultMessage` | Submission result consumer group | Persist terminal result and per-test summary |
| Judge Worker retry failure | `judge.submission.jobs.dlt` | No consumer found | Retain jobs after retry exhaustion |

Kafka messages are keyed by submission ID. `AttemptID` is carried as the attempt/idempotency identity. The exact idempotence behavior is enforced by the result application use case; see `services/submission/internal/application/usecase/result/apply_judge_result.go`.

## Important execution paths

### Official submission

1. `POST /api/v1/submissions` enters `CreateSubmission`.
2. It calls Problem gRPC, creates `submissions` and `submission_attempts`, and writes a JSON job to `outbox_messages` in one GORM transaction.
3. `OutboxRelay.Start` polls every two seconds and publishes pending messages to Kafka.
4. Worker consumer dispatches jobs from Sarama claims while a consumer-wide semaphore limits total concurrent official jobs to `WORKER_POOL_SIZE`, fetches testcase metadata over gRPC, loads/cache-verifies the ZIP, calls go-judge, sanitizes official test input/expected output, then publishes a result.
5. Submission result consumer validates/applies the result transactionally, replaces results for the matching attempt, updates the submission/attempt, and emits in-process SSE events through `EventHub`.

### Problem authoring and testcase delivery

Problem authoring handlers enforce gateway-derived claims plus role middleware. The supported roles are `user`, `moderator` and `admin`; Envoy and the shared auth middleware reject any other role claim, including the retired `contributor`. Any authenticated User creates hidden Problems whose authoritative `author_id` comes from the authenticated claims, lists and reads only their own records (hidden or Published), and may update/delete only an owned hidden draft; a Published contribution is read-only for its author until a Moderator/Admin hides it. Moderator/Admin roles retain arbitrary catalogue moderation and the publish/hide transitions. Testcase metadata is readable by the owner, while upload, replace and delete require an owned hidden draft for Users and are open to Moderator/Admin for any undeleted Problem. Problem edit, soft delete, publish, hide and testcase metadata mutations run in one Problem-owned PostgreSQL transaction at READ COMMITTED that first locks the Problem row with `SELECT … FOR UPDATE` (`ProblemRepository.WithLockedProblem`), so every permission check sees the latest committed visibility. Use cases persist Problem/Tag records to `problem_db`. Testcase upload validates the ZIP and stages it in MinIO under a fresh immutable key (`problems/<id>/testcases/<random>.zip`) outside the transaction, then attaches or replaces the one metadata row per problem under the lock; package deletion removes only the metadata row and leaves the object for manual reconciliation (see [DATA.md](DATA.md)). The worker-facing gRPC handler turns the object key into a presigned download URL.

## Lifecycle

All services load `/app/config/config.yaml` with Viper and environment overrides (`pkg/config/config.go`). Auth and Problem run HTTP and gRPC concurrently; Auth gracefully stops both listeners on a signal. Submission runs HTTP plus signal-driven graceful shutdown and starts two background activities: outbox relay and Kafka result consumer. Judge Worker runs Kafka consumption and gRPC concurrently. Connection/database/producer cleanup is explicit in Submission and Worker `Close`; Auth/Problem resource close behavior is provided through Wire cleanups and needs verification before lifecycle changes.

Compose defines the complete local development stack, dependencies, health checks, profiles and ports. Managed S2/S3 delivery also has versioned Kustomize templates in `infra/kubernetes/` and protected host/release lifecycle machinery in `infra/azure/lifecycle/` and `scripts/release/`. Their existence does not establish installation or live acceptance. M0-14 adds the private observability baseline through those existing controls; see [baseline operations](../architecture/reliability-observability.md) and its actual evidence boundaries.

## Content-track containment (M1-03)

Shared `pkg/contenttrack` identifiers accept exactly `dsa` and `beyond-leetcode`;
classification is independent of entitlement. Problem owns mandatory persisted
track. Existing records are DSA; the permanent supported-track CHECK and temporary
DSA-only CHECK prevent runtime premium storage until a reviewed M1-04 migration.
The CHECK guards classification, not author intent in an ignored old-binary input.

Catalog eligibility and optional track filtering apply before counts/pagination.
Public and User paths cannot expose premium content. Authorized staff can inspect
supported premium **disposable fixtures** only; all runtime premium authoring,
mutation and Run/Submit admission is denied even to staff. Unknown/reserved tracks
have no staff bypass. There are no teasers or entitlement claims/TrackAccess here.

Problem's submission metadata cache uses mandatory validated track in Redis v2;
every hit/load rechecks actor/visibility and denies premium admission for all roles.
GetProblem response field 6 is additive; strict Submission consumers refuse an old
server's missing field and must start after upgraded Problem servers. Submission
also guards admission before any Judge execution or durable transaction. History,
SSE, rejudge and aggregates retain existing DSA rules under the DSA-only invariant.
[Cutover and handoff](../../openspec/changes/add-content-tracks/design.md)

## Standalone Contest runtime

`services/contest/cmd/server` composes the Contest-owned application, PostgreSQL,
HTTP and Sarama adapters. This optional service is not yet registered in root
Compose/gateway/deployment configuration. It requires owning Goose00001 in
`contest_db` before startup; runtime verifies the ledger read-only. Configuration
is environment-based; see [Contest runtime](../../services/contest/README.md).

Public list/detail/standings and trusted-gateway registration/Admin handlers reuse
the existing response, claims and Redis revocation contracts. Actual peer CIDRs
bound header trust; forwarded identity alone cannot authenticate a direct caller.
Management also checks Admin role in the application. Configured Kafka uses the
existing shared supervised Outbox and durable judged-fact projection; no new bus,
ranking store or scheduler framework. A bounded ticker reconciles ended contests.

Problem/Submission native adapters are injected at the runtime composition seam.
The standalone binary supplies neither pending adapter: scheduling returns503,
admitted finalization stays pending, and submission/reminder capabilities remain
disabled. Every finalization, including an empty admitted set, requires one
Submission-owned immutable complete snapshot after durable admission closure.
The matching frontend is independently owned by Codex3; gateway/native deployment
registration remains with Codex1/Codex2. No cross-service table access is added.

## Learning local runtime

The opt-in Learning profile uses the standard service images. Envoy sends the
thirteen Learning operations to a private TLS listener on port 8086. The
personal and staff routes require the gateway certificate URI and verified
claims. Learning checks revocation and TrackAccess on the server. Public reads
use Guest. Wire binds Gin handlers to application ports and the owning
PostgreSQL store. Schema 2 also runs a Sarama group and shared completion
relay. The Submission and Problem history listeners use separate workload
identities and authorize only Learning. Managed rollout remains separate.
