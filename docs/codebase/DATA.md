# Data and ownership

## PostgreSQL

Compose starts one PostgreSQL server but initialization creates three isolated databases: `auth_db`, `problem_db`, and `submission_db` (`infra/postgres/init.sql`). Each service config points at its own database. No service code was found directly accessing another service's database; cross-service reads are gRPC calls.

Auth, Problem, and Submission each maintain a PostgreSQL SQL sequence in their
service's `migrations/` directory, starting with `00001_initial_schema.sql`.
Judge Worker has no PostgreSQL schema. Goose records an independent history
in each owning database. The initial migrations were compared against the
legacy GORM-generated schema on PostgreSQL 15.6.
[Migration policy](../architecture/adr/0011-local-goose-migrations.md)

GORM handles application queries and transactions. Each application reads its
own Goose history at startup and requires its expected version. Local Compose
uses a separate login and database owner per service. The restricted test
roles can read the fixture ledger and write application rows.
[Development workflow](DEVELOPMENT.md)

| Owner | Tables/models | Notable indexes/relationships | Evidence |
| --- | --- | --- | --- |
| Auth | `users` | primary UUID; unique username/email; `is_active` is account/email activation and `is_suspended` is independent administrative access control | `services/auth/.../postgres/user.go` |
| Problem | `problems`, `tags`, `problem_tags`, `test_cases` | unique problem slug; author/deleted indexes; unique tag slug; join uniqueness; one testcase row per `problem_id` | `services/problem/.../postgres/{problem,tag,testcase}.go` |
| Submission | `submissions`, `submission_attempts`, `submission_results`, `outbox_messages` | submission filters; unique attempt ID; attempt compound lookup/order indexes; outbox aggregate/status indexes | `services/submission/.../postgres/` |

Problem persistence stores statement prose in `description`, `input_format`, and `output_format` text columns; examples, constraints and hints are PostgreSQL JSONB. Problem/Tag deletion is soft deletion by GORM model fields; testcase storage uses a physical row keyed by problem whose `zip_object_key` points at an immutable MinIO object, and a soft-deleted Problem keeps its testcase row and object. Submission source code and optional testcase outputs are text columns; this has storage and sensitive-data implications described in [TECH_DEBT.md](TECH_DEBT.md).

### Transaction boundaries

* Problem create/update wraps the problem write and `problem_tags` synchronization in a GORM transaction (`problem.go`).
* Submission creation/rejudge use the transaction manager that injects a GORM transaction into context. The submission/attempt/outbox writes are intended to commit together (`tx_manager.go`, relevant use cases).
* Result application uses transaction-backed repositories to update the terminal submission/attempt and replace matching attempt result rows (`apply_judge_result.go`, `submission_result.go`). Read-side submission summaries join result rows to `submissions.current_attempt_id`, so historical rows do not affect current passed/total counts.
* Self and public profile stats aggregate Submission-owned rows scoped by `user_id`; `attempted_problems` is distinct submitted `problem_id` values regardless of status, while solved counts use current `submissions.status`. They do not aggregate historical `submission_attempts` or `submission_results`. The activity response is bounded to the most recent 365 UTC submission dates. For a public request, Auth resolves the public username to that ID over gRPC first; Submission never reads `auth_db`.
* The outbox relay is intentionally outside the creation transaction: it polls committed pending records, Kafka-publishes, then marks publication/failure (`outbox/relay.go`).

## Redis

Redis is configured globally in Compose with AOF and an allkeys-LRU 128 MB policy. Auth uses `LogoutAllIATStore`, which lets downstream shared auth middleware reject access tokens issued on or before a logout-all timestamp. Auth writes this cutoff for logout-all and before persisting an administrative suspension; it does not clear the cutoff on unsuspension, so prior tokens cannot become valid again. Problem Service also maintains a short-lived, explicitly invalidated cache of canonical submission-eligibility metadata; authorization remains per-request in Problem Service and PostgreSQL remains the source of truth. Submission does not own a Problem cache.

## MinIO and filesystem cache

Auth owns MinIO avatar objects. Problem owns testcase ZIP objects and creates presigned URLs for workers. Every upload writes a fresh immutable object key; replacing or deleting a package leaves the previous object in place until the manual reconciler (`services/problem/cmd/reconcile-testcase-objects`) removes it. Presigned URLs last 15 minutes and the Worker download timeout is 30 seconds (`pkg/judge/limits.go`), so the reconciler requires testcase writers and URL issuers to be quiesced for that window plus the verified clock skew, compares MinIO keys with every `test_cases.zip_object_key` (including soft-deleted Problems), and removes only reviewed exact keys. The Worker downloads objects using a 30-second HTTP client, verifies/cache-checks SHA-256, extracts only numeric `.in`/`.out` files with ZIP size/path/symlink protections, and publishes each complete cache generation under `/cache/testcases/problem_<id>/<digest of storage origin and object path>/generation-*` by atomically replacing a `.current` reference. Earlier generations stay readable for active jobs and are reclaimed only after draining every Worker and executor that shares the volume. Docker shares that cache volume read-only with the go-judge container (`docker-compose.yml`, `official_loader.go`).

## Kafka

Kafka runs in single-node KRaft mode. `infra/kafka/kafka-init.sh` explicitly creates three topics: jobs (six partitions), results (six), DLT (one). Producers use all acknowledgements and idempotent Sarama settings (`pkg/kafka/sarama.go`). Topic creation is idempotent but does not resize an existing topic; the six-partition definition is the fresh-environment and disaster-recovery topology. This does not create exactly-once processing across Kafka and PostgreSQL; the outbox and attempt ID mitigate distinct portions of that problem.

### Problem content-track migration

Problem and Auth expected schema versions are independently 2; Submission remains
at 1. Problem migration `00002_add_content_tracks.sql` adds nonnull text
`track` with omission default `dsa`, backfills existing/soft-deleted records without
changing their content, and installs `problems_track_supported` plus temporary
`problems_track_dsa_only`. Runtime DDL remains prohibited. Application classification
is immutable; repository updates never rewrite track. Down migration refuses any
non-DSA record before dropping the column. M1-13's future Submission schema advance
must be reconciled independently; never overwrite another owning version.

### Auth membership migration

Auth `00002_membership.sql` adds nullable `users.premium_until` and the append-only
`membership_audit` table. Grant and mock checkout extend the later of the server
clock and current expiry by 720 hours; revoke clears expiry. A target user row lock
serializes renewal, and the expiry plus audit append commit together. The actor's
request UUID binds target/action so retries cannot grant twice. Ordinary profile,
role, password and suspension updates do not write `premium_until`.

The audit contains operation/request/actor/target UUIDs, fixed action, old/new
expiry and server time, without names, emails, credentials or free text. Runtime
updates/deletes are rejected by a database trigger. Downgrade refuses retained
membership/audit data; use a forward fix. No expiry job is needed: `TrackAccess`
compares the current request clock with the signed expiry, and refresh obtains the
current expiry from the account it already loads. Problem premium containment
remains active until the complete owning access matrix passes.

Redis submission metadata moves from v1 to v2, with required exact track and all
existing fields. v1 is not a compatibility fallback. Problem stores no entitlement;
Submission adds no track column or history filtering in M1-03. Zero premium storage
and admission plus immutable classification contain secondary data. An incompatible
import/restore violates the release prerequisite: stop and escalate, never relabel
premium as DSA, delete history, or silently permit disclosure.

## Diagnostic and telemetry persistence (M0-14)

Legacy judge diagnostic correlation is optional serialized JSON in the existing
Submission-owned outbox payload, not a new SQL column or another service's table.
The relay preserves stored bytes; diagnostic metadata does not replace AttemptID
authority. Metrics read aggregates only from the owning database/consumer group
and never mutate offsets or durable rows. Missing observations remain unknown.

Managed telemetry uses a separate fully allocated 4 GiB retained filesystem,
fixed mount/UUID/loop identity and four statically prebound Retain PVs, outside
generic local-path storage. Component size/age retention does not replace the
filesystem hard bound. The [baseline guide](../architecture/reliability-observability.md)
records exact paths, setup/reuse/retirement and evidence status; no installed S2
filesystem is implied by the manifests or local fixtures.

## Contest-owned persistence

The standalone Contest module uses `database/sql` against **contest_db** only.
Its [initial owning migration](../../services/contest/migrations/00001_initial_schema.sql)
is Goose00001 with expected schema1; the initial root Compose database/migration
inventory remains unchanged until platform registration. Runtime executes no DDL.
The new owning migrations image pins official Goose3.30.0; evidence history is
forward-only and Down refuses atomically.

Stable Contest/schedule/registration/reminder tables reuse the accepted authority
schema. `contest_metadata` owns drafts and titles. `contest_admissions` binds
unique operation/submission identities to registration, schedule and trusted time;
Problem/Submission numeric IDs remain int64, UUID identities stay separate.
`contest_submission_projections` replaces current attempts; `contest_judged_receipts`
deduplicates facts including known-field fingerprints. Invalid/conflicting Kafka
records retain only topic/partition/offset/digest/category in
`contest_rejected_events`, not raw message content.

The Contest JSON body persists admission closure and the stable owning snapshot
request UUID; no schema DDL or additional migration is required for these fields.
`contest_result_states` freezes standings/rating-input identity and snapshot cutoff;
`contest_admission_reconciliations` retains each owning snapshot/fenced operation.
Final result, evidence and existing standings-finalized outbox publication commit
atomically. Final result/projection/admission/registration writes are guarded;
post-cutoff observations and subsequent applicable/contradictory judgments become
immutable `contest_result_corrections` with pending status and affected standings,
snapshot and rating-input references. Trusted Admins have a paginated read path.
Shared Outbox tables reuse pkg/outbox's owning table contract. Rating application,
combined rating completion and new cross-service schema requirements remain
separate; no Auth/Problem/Submission table is read directly by Contest.

## Learning ownership

The isolated Learning profile extends Problem through Goose 10 (Quiz attempts
and original practice references), Submission through 3 (frozen practice track
and original judged references) and Learning through 2. Each owner serializes
its own history cursor inside the fact transaction. Learning stores a receipt
keyed by source and event ID with the original SHA-256. The solve, completion
for a stable internal node UUID and outgoing publication share the receipt
transaction. Retirement prevents node ID reuse. Only the owner can read its
tables. Schema changes run before service startup and require forward recovery.
