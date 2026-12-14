# Learning business slice

Issue [#135](https://github.com/nvawntien/astracode/issues/135), OpenSpec
[add-learning-roadmaps](../../openspec/changes/add-learning-roadmaps/proposal.md).
The reading process uses the Learning-owned Goose schema 1 and the authenticated
HTTP stack. See [RUNTIME.md](RUNTIME.md) for startup and rollback. The practice
consumer and credit store compile in the standard build. Production activation
requires the separate ledger migration, authenticated owner feeds and recovery.

Run from this module to verify it independently of the shared workspace.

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

## Persistence and practice credit

Run the following from the repository root with Docker, Python 3 and the local
Goose v3.30.0 integration image available.

```sh
python3 services/learning/scripts/test-postgres.py --credit
```

The runner applies the numbered reading migration twice on disposable PostgreSQL
15.6, creates restricted fixture roles and runs the race suite with isolated
Redis. A separate database exercises the proposed credit ledger and shared
outbox. Omit `--credit` for the reading process and store tests alone.

The mixed-practice test passes owner-shaped messages through the consumer.
It verifies a Contest verdict gives no practice credit, a practice solve and a
correct quiz complete the reading, and another learner sees no progress.
A failed outbox insert rolls back credit and leaves the message unacknowledged.
Replaying with a reconstructed store preserves a single completion. Live owner
publication, recovery coverage, delivery and browser acceptance remain open.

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
