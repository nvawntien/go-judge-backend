# Isolated transactional outbox primitives

This package is the bounded M1-13 tasks 1.1–1.4 checkpoint. No service uses it yet.
The [checkpoint evidence](https://github.com/nvawntien/astracode/blob/3ce3892b413344bd6d76ca0122c281afe1d70165/openspec/changes/fix-outbox-relay-delivery/bounded-apply-evidence.md)
records executed tests and unexecuted integration requirements. It is not a production relay replacement.

`Registry` fixes producer/kind/type to source, topic, key format and ordering cohort/lane.
Related fact types in one cohort use one lane. Same-sequence siblings in the same destination/lane are rejected;
version lanes are independent only when explicitly reviewed. Sorted metadata has a stable fingerprint. The store
binds each registry version to that fingerprint, including for new streams, so accidental same-version lane drift
cannot evade ordering. Function bodies are not hashable schema evidence: producer validation changes require an
explicit reviewed registry version. M1-06 owns real mappings and schemas; test mappings are synthetic.

`Prepare` copies immutable bytes and validates every supplied representation. Producers must construct the complete
required set; the library cannot infer business obligations from a schema inventory. Domain facts require the
accepted envelope attributes, canonical UUID event/publication IDs, subject/key equality, UTC time and a producer
validator; distinct facts cannot reuse an event UUID in one owning database. Global UUID allocation remains a
producer invariant across databases. Legacy data uses a producer validator and opaque original bytes, without
inventing an envelope or parsing/replacing AttemptID/correlation. Correlation, event identity, publication identity
and judge attempt fencing are separate concepts. Consumer effect idempotency remains the consumer's transaction.

`postgres.Store.Enqueue` requires the caller's owning `*sql.Tx`; the caller must roll back **every** enqueue error
along with business state. Stream locking assigns fact sequences in transaction commit order. Facts and required
publications commit together. Schema installation is never performed by runtime code. The SQL under
`postgres/testdata/` is only an isolated fixture, not a released Goose migration or legacy backfill.

Claims select eligible heads with `SKIP LOCKED`, retain FAILED/leased/retry-wait barriers, and use fresh database
clock checks after row locking plus token/generation CAS. Preflight reserves a dispatch only once per generation
and requires send + cleanup lease margin. It is not proof of a network invocation. `retry_steps` advances on durable
retry scheduling, separately from known failed sends, uncertain delivery, dispatch reservations and immutable
legacy retry history. Idle polls change none of them. All transient outcomes use time eligibility and capped
exponential backoff; failures do not automatically expire or skip obligations. `Requeue` is only a fenced, audited
store primitive for validated recoverable records. It does not repair corrupt bytes or provide an operator CLI.
Drain-only mapping advancement rejects conflicting/same-version transitions; it is not legacy deployment cutover.

`Runner` reserves free capacity before claiming (default 4, never a queue of 100 claimed rows). Default lease /
renewal / send / cleanup / poll intervals are 120s / 30s / 30s / 5s / 2s. It validates ownership immediately before
sending, cancels on renewal loss and waits for sender cleanup. Transient storage failures retain work and poll
again; invalid mapping/port contracts or incomplete cleanup stop admission. Integration must attach the planned
sanitized observation hooks. Arbitrary `Sender` adapters must honor the bounded lifecycle port; a goroutine around
an uncancellable transport does not satisfy it. A sender belongs exclusively to one runner; the process adapter
rejects binding a second runner. Composition must not invoke its Send method separately while runner-owned.

The Linux `ProcessSender` candidate executes one trusted helper per occupied slot. Process startup and transport
initialization consume the send deadline. All IPC is length bounded; only LANG/LC_ALL and intentional standard
pipes are inherited, stderr is discarded, and configuration uses the private pipe. Composition must provide only
broker credentials, never database credentials, in that configuration. Trusted executable/arguments/configuration
must be immutable and broker-only; executable packaging is deferred. The helper uses existing Sarama with
all-replica acknowledgements, idempotence and one in-flight request; it preserves stored topic/key/value bytes.
A hard kill handles hung initialization, SendMessage or Close; pipe workers and the child must be joined/reaped
before slot reuse. Cleanup failure retains the slot and makes admission/shutdown unhealthy. Outcomes can remain
uncertain and late duplicates are allowed. Process-group kill and parent-death SIGKILL prevent surviving senders;
production PID 1 must reap orphaned children. No privileged settings or additional runtime dependency is used.

Local non-root subprocess tests exercise this mechanism, including an isolated process-local subreaper for parent
death. They do not prove production container/PID 1 behavior, healthy Kafka connection cost, throughput, resource
limits or kernel-uninterruptible cleanup. The shared candidate is not approved production packaging. IPC limits
must include encoded frame overhead and match reviewed legacy payload limits before Submission integration.

The PostgreSQL tests compile but skip unless both `M113_OUTBOX_ALLOW_FIXTURE=1` and a private
`M113_OUTBOX_PG_DSN` are provided. They refuse any database except the explicitly marked `m113_outbox_fixture`
before DDL, create a unique test schema and remove only that schema. Starting even this fixture requires separate
resource authorization. The [fixture definition](postgres/testdata/compose.yaml) has never been started here.
Unit/race tests and synthetic filesystem consumer tests need no database or broker:

```sh
# From pkg/; never interpret skipped PostgreSQL tests as acceptance evidence.
GOTOOLCHAIN=go1.25.8 go test -race -count=1 -v ./outbox/...
GOTOOLCHAIN=go1.25.8 go vet ./...
```

## Revised isolated checkpoint

See [continuation evidence](https://github.com/nvawntien/astracode/blob/3ce3892b413344bd6d76ca0122c281afe1d70165/openspec/changes/fix-outbox-relay-delivery/review-continuation.md).
Run now has one bounded worker per available slot. It claims one head, delivers/cleans up and immediately checks
backlog; idle/error paths poll, with no global batch completion barrier. Once remains a finite test/adapter helper.
Current-generation dispatch reservations must precede PUBLISHED, whose partition/offset must be nonnegative.
Reserved generations cannot be released/deferred/quarantined as undispatched. Durable outcomes have an
outcome_generation marker; atomic expiry takeover accounts unresolved dispatch uncertainty exactly once. It is
not evidence of an actual send or known failure. Post-preflight no-start reports resolve conservatively as uncertain.

The supervisor now sends its only group termination signal before starting its only Wait. An exited-but-unreaped
child still holds the PID/PGID; repeated cleanup returns the same completion without another numeric signal.
A complete helper reply follows transport Close; the supervisor then terminates the helper and reaps it before
slot reuse. Intentional supervisor termination does not negate the reply. Cancellation/IPC failure remains
uncertain. This fixes identity ownership without a new sender architecture, privilege or dependency.

Product workload PR #91 remains unmerged; no accepted NFR is relaxed here. No Kafka/container performance is
claimed. All eleven PostgreSQL tests remain unexecuted while the user holds exclusive timing coordination.
