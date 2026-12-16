# Data architecture

PostgreSQL holds durable business decisions. Each owning service controls its transactions, migrations and credentials. Shared infrastructure reduces cost but couples disk contention and recovery. [ADR-0007](adr/0007-service-boundaries-and-data-ownership.md) requires APIs or events across owners. The [local initializer](../../infra/postgres/init.sql) names the original auth_db, problem_db and submission_db. Additional owners have their own migration sets and deployment wiring.

## Conceptual relationships

Solid edges describe relationships inside an owner. Dotted edges are logical references or delivered facts across boundaries. No cross-database foreign keys are implied.

```mermaid
flowchart LR
  subgraph Auth
    User --> Membership[Membership history]
  end
  subgraph Problem
    Challenge --> Package[Testcase metadata]
    Challenge --> Tags
  end
  subgraph Submission
    Entry[Submission record] --> Attempts
    Attempts --> Results
    Entry --> Outbox
  end
  subgraph Contest
    Competition --> Registration
    Competition --> Standings
  end
  Entry -.->|User ID| User
  Entry -.->|Problem ID| Challenge
  Registration -.->|User ID| User
  Results -.->|Judged facts| Standings
  Results -.->|Practice history| Progress[Learning progress]
  Package -.->|Immutable key| Objects[MinIO]
```

| Owner and SQL evidence | Durable responsibility |
|---|---|
| [Auth](../../services/auth/migrations/) | Account identity, access state, membership audit and historical snapshots for authorized consumers |
| [Problem](../../services/problem/migrations/) | Catalog, tag associations, testcase pointers, review decisions, quiz visibility and contest reservations |
| [Submission](../../services/submission/migrations/) | User and problem references, current attempt, attempt history, results and publication outbox |
| [Contest](../../services/contest/migrations/) | Schedule, registrations, admissions, judged receipts, corrections, rating applications and history |
| [Learning](../../services/learning/migrations/) | Roadmaps, progress and solved-item evidence |
| [Discussion](../../services/discussion/migrations/) | Posts, reviews, likes, comments, reports and publication facts |
| [Notification](../../services/notification/migrations/) | Event and effect receipts, recipient state, Inbox, digest batches and delivery attempts |
| [Analytics](../../services/analytics/migrations/) | Activity and deduplication receipts for derived reports |

## Consistency and failure boundaries

[Submission persistence](../../services/submission/internal/adapter/outbound/persistence/postgres/) commits creation or rejudge with an attempt and publication intent. Kafka transports jobs and verdicts asynchronously. The relay can repeat a send between broker acknowledgment and marking the row. Result application commits terminal state and matching rows under the current AttemptID. Current summaries exclude superseded attempts. This provides local atomicity with eventual downstream visibility. It does not make Kafka and PostgreSQL one transaction.

Other owners use their own receipts and outboxes. For example, Discussion stores publication facts, Notification distinguishes event receipt from recipient effect, and Learning reconciles practice history after missed events. For replay preserve original keys, check source coverage and reject conflicting evidence. See [application workflows](application.md) and [NFR-R01–R06](../product/nfr.md).

## Objects and caches

- Problem stages a validated ZIP under a fresh immutable MinIO key. It locks the problem and checks permissions again before attaching the pointer. Failed or superseded writes can leave unreachable objects. Deleting metadata does not immediately destroy bytes. Reconcile only during quiesced maintenance with the [owner tool](../../services/problem/cmd/reconcile-testcase-objects/) and [ADR-0002](adr/0002-testcase-object-lifecycle.md).
- Worker has no owning PostgreSQL schema. It retrieves presigned access privately, bounds extraction, validates paths and checks provenance. [Generation-specific directories](adr/0003-worker-testcase-cache-generations.md) isolate replacements from active readers. Public examples remain separate from official material. Auth also uses object storage for profile media with distinct access rules.
- Redis holds short-lived state including purpose-specific verification tokens and session invalidation cutoffs. Eviction or loss of security state needs separate assessment from an ordinary cache miss. Problem [caches canonical submission metadata for five seconds](../../services/problem/internal/application/usecase/problem/get_problem.go) and [invalidates on mutation](../../services/problem/internal/application/usecase/admin/problem/submission_cache.go). Authorization still runs on each request. A cache miss falls back to the owner. See [store notes](../codebase/DATA.md).

## Migration and recovery

[Goose v3.30.0](adr/0011-local-goose-migrations.md) applies numbered SQL per owner with separate histories. Add versions and align startup expectations. Keep DDL out of normal runtime. [Staging hooks](../../infra/kubernetes/gitops/staging/) coordinate writer shutdown and migration before rollout. Compatible application rollback retains schema versions.

For [NFR-R07/R08](../product/nfr.md), plan daily database and object backups to protected S4 storage, record matching recovery points and preserve required object generations. After loss, fence writers and consumers, restore into isolation, check histories, object checksums and current attempts, reconcile pending outboxes and recipient receipts before replay, then smoke-test reads and a fresh verdict. Rebuild derived caches separately and invalidate uncertain sessions. [Azure recovery tooling](../../infra/azure/recovery/) and retained staging disks alone do not prove a production restore within 24 hours of data loss and four hours of downtime.
