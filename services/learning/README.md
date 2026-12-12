# Learning business slice

Issue [#135](https://github.com/nvawntien/astracode/issues/135), OpenSpec
[add-learning-roadmaps](../../openspec/changes/add-learning-roadmaps/proposal.md).
This independent module implements domain/application rules. It has no activated server. The HTTP adapter and bounded runtime composition
are implemented; no process or listener is started by this module. The PostgreSQL Store adapter is implemented; its schema remains a draft
until Codex1 assigns the owning migration number in issue #135.

Run from this directory (the shared go.work intentionally does not enroll it):

```sh
GOTOOLCHAIN=go1.25.8 GOWORK=off go test -count=1 ./...
GOTOOLCHAIN=go1.25.8 GOWORK=off go test -race -count=1 ./...
GOTOOLCHAIN=go1.25.8 GOWORK=off go vet ./...
```

`internal/domain` validates flat ordered DAGs and evaluates completion from reading
marks and mixed problem/quiz solved facts. Empty practice means reading-only
completion. A solved item is shared across references; counts are per node, and
problem/quiz IDs have distinct identities. Recommendation is the first incomplete
node in author order with all prerequisites complete. Resources contain external
HTTP(S) links; nothing fetches those URLs.

`internal/application.Service` provides staff Create/Update and learner Read,
ReadNode, Follow, MarkReading and Continue use cases. Callers must supply verified
Actor identity/role/expiry and trusted explicit current time. Moderator updates
require ownership; Admin updates retain the original owner. Track is immutable.
Learner paths require publication even for staff or owners. Every content read
uses existing shared TrackAccess. Teasers contain only structure and progress;
private sections require Full and completed prerequisites. Continue uses the same
projection and includes a safe next-node summary. Unfollow remains possible after
hiding or expiry because it returns no content.

`PracticeProjection.ApplySolved` is a **trusted owner input**, separate from the
learner service. Never wire it to a learner complete endpoint. Facts can precede
roadmaps, are per-user, monotonic and idempotent. No event contracts, rejudge
correction semantics, Kafka consumption or backfill readiness are implied.

The Store/Tx port requires consistent transactions, rollback on error and
serialization of competing writes. The PostgreSQL adapter uses one transaction-scoped advisory lock per Learning
database for all reads and writes. This serializes cooperating callbacks, including
missing-ID creates and shared solved facts; callbacks run once, and failures roll
back. Every writer must use this adapter protocol. The lock favors correctness
over parallel throughput. No schema DDL runs in the adapter. A fake exists only
in application tests. Definition
replacement keeps marks for stable node IDs; authors must allocate a new node ID
when changing a reading's completion meaning. Removed-node marks are ignored.

Before runtime integration:

- Integrate the Learning-owned numbered Goose migration and expected schema version
  after Codex1 allocation; the adapter and real concurrency/rollback tests are
  implemented. Never read another service's tables.
- Review owner event/backfill/correction contracts, durable consumer deduplication
  and node-completed outbox. Quiz contract e9c75187 is a handoff, not runtime readiness.
- Codex2 integrates actual gateway routes/certificates; Codex3 owns the client UI.
  The composition requires verified gateway TLS and existing revocation checks;
  live metadata/events and process/deployment wiring remain incomplete.
- Update canonical architecture/data/flow documentation through coordinated follow-up.

No installed migration, activated listener, deployed gateway, deployment, frontend
or shared workspace changes are part of this module. Full F-15 and runtime delivery remain incomplete.

The full Learning feature is already authorized. The remaining integration work
requires normal owner/contract coordination, not a new user approval gate.

Persistence verification (from repository root, Docker and Python 3 required):

```sh
python3 services/learning/scripts/test-postgres.py
```

The runner creates and removes its own PostgreSQL 15.6 container, applies only the
exact draft Up SQL, grants a DML-only role, and runs all module tests with the race
detector. Tests accept only a numeric loopback port and require the fixed fixture
database/role, exact PostgreSQL version, empty tables and candidate fingerprint.
This exercises five real database scenarios, including concurrent absent-ID
creates, reading updates/shared facts, rollback and cancellation while locked.
Ordinary module tests skip this database suite unless the disposable runner opts in.
The candidate lives at `openspec/changes/add-learning-roadmaps/contracts/learning-schema.sql`;
it is not an allocated/applied migration. Separate official Goose v3.30.0 candidate
up/repeat/down/reapply verification is recorded in the change progress.

HTTP contract: `openspec/changes/add-learning-roadmaps/contracts/learning.openapi.yaml`
(NON-BREAKING;13 operations). Public catalog/roadmap/node paths always use Guest;
personal reads/Continue/follows/reading marks use `/api/v1/me/learning`, and staff
authoring/template selection uses `/api/v1/admin/learning`. Catalog limit is1..50
(default20) with track/after parameters and safe summaries only. Reading content
is original Markdown text; clients must use the existing safe renderer.

`internal/container.NewServer` returns a configured server without listening.
Before construction, integration must supply the allocated expected schema version,
Learning database pool, existing logout-all store, private bind address, server TLS
certificate/key, client CA pool, and pinned verified gateway certificate URI. It
requires mTLS and checks schema/columns before wiring the real adapter and router.
Use `ListenAndServeTLS("", "")` only after normal owner integration. No new runtime
environment variable, feature flag or implicit migration allocation is introduced.

The disposable PostgreSQL suite also runs an actual HTTP authoring → publish →
follow → reading → Continue journey with persisted state. Its injected claims are
fixtures for handler tests, not a production authentication substitute. Separate
TLS tests validate the actual client-certificate boundary. Catalog bytewise cursors
and publication/track filtering are exercised on the real database.

Authorization clocks are injected as functions and sampled at each TrackAccess
check inside the owning transaction, after the consistency lock is acquired.
Captured request-start timestamps must not be passed as authorization time.
Roadmap/node identifiers are case-sensitive1..64ASCII characters matching
`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`. Mutation JSON uses exact declared keys, rejects
duplicates/nulls, and permits omitted update id but requires a supplied id to be
nonempty and match the path. See the focused regression suites for these rules.
\nSee [RUNTIME.md](RUNTIME.md) for the single process/build/configuration/probe/rollback\nhandoff. Codex1 allocated first version00001; official chain promotion/enrollment\nremains with that owner. The executable is not activated without those actual\ninputs and Codex2 deployment bindings. Reading process source fixtures are separate\nfrom allocated-schema and browser/staging acceptance or full mixed-practice DemoB.\n