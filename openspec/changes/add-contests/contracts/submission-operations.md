# Submission-owned Contest operation bridge

**NON-BREAKING additive candidate**, tasks 3.1/3.3. Assignment: user/Codex1
Issue1297624055717. Durable batch requirement: Codex5 Issue1297624215693;
flow/attempt-revision acceptance: Issue1297624414959. No endpoint, migration,
production configuration, event or judge wire contract is enabled here.

## Identity and flow

`contest.Operations.Prepare(ctx,claims,request)` validates canonical lowercase
nonzero UUID operation/contest/authenticated user IDs, positive numeric Problem
ID, executable language and nonblank source within the existing 256 KiB limit.
It durably reserves a stable numeric Submission ID from the existing submissions
sequence, original AttemptID from the existing generator, trusted claims username
and primary receipt time. It does not need Problem metadata or Contest RPC.
Sequence gaps are legal. Matching retries recover original identities.

The request hash is lowercase SHA256 over Go encoding/json of the ordered struct
`{Version:1,Request:r}`. Request field order is OperationID, ContestID, UserID,
ProblemID, Language, SourceCode. Exact source bytes and language participate;
changed binding/source/language conflicts. This is an internal versioned
persistence representation, not a portable wire canonicalization standard.
Separate genuine submissions use separate operation UUIDs; uncertainty never
justifies replacing the original operation.

`Execute` performs one two-second/caller-bounded `AdmitSubmission` RPC after
durable Prepare. It binds operation/contest/user/problem/submission. Contest must
recover its original complete admission after closure: full binding, canonical
registration UUID, positive schedule revision and trusted admission time.
No DB transaction spans an external call; denied/unavailable never becomes practice.

`Commit` consumes trusted Contest adapter evidence, never public request JSON.
Before opening a transaction, it obtains authoritative DSA ID/title/slug through
**additive `ContestProblemReader.GetContestProblem(ctx,binding,admission)`** with
a two-second child budget. The future adapter must authenticate the Submission
workload, query Problem-owned reservation metadata and check exact
contest/problem/schedule reservation, full original admission binding and trusted
window. Admission JSON alone is not a bearer grant. Recovery must honor original
valid admission after closure. Practice `ProblemReader` is not a fallback: it
rejects hidden Contest problems for participants. No official testcase data,
expected outputs or URLs may appear. Parent/service owners own the concrete
private Problem client/reservation binder.

Inside the existing `TransactionManager` callback Commit locks the operation and
rechecks request/admission/fence. It calls **shared `submissionwrite.Persist`**,
the single practice/Contest write body using existing entity constructors,
SubmissionRepository.Create, SubmissionAttemptRepository.Create and
JudgePublisher.Publish. Reserved numeric Submission ID and original AttemptID
are retained. Admission, authoritative title/slug and COMMITTED state are written
in the same GORM context transaction as submission/attempt/original job outbox.
Publication failure or cancellation rolls everything back to durable PREPARED.
Source remains only in the existing submission path; no second queue or relay.

Committed replay validates immutable admission and returns the original submission
row, including current rejudge state, without external calls or another job.
Final context guards reject cancelled success. Errors expose bounded
invalid/conflict/aborted/unauthorized/unavailable categories or caller context
errors, never SQL/RPC/source diagnostics. Resolve original identity on uncertain
commit. There is no unbounded retry.

## Fencing and reconciliation

`Abort(ctx,binding)` locks the same operation in its own owning transaction.
PREPARED becomes ABORTED only after the fence commits, rejecting late Commit.
COMMITTED remains COMMITTED. Missing is UNKNOWN, never terminal absence.
Changed full binding conflicts. Terminal records are never reopened or deleted.

`Resolve`/`ResolveBatch` read 1–100 full bindings in one primary SQL statement,
preserving input order/duplicates. Submission joins require numeric ID, user and
problem equality, original attempt membership and the current attempt. Missing
or corrupt committed associations fail unavailable. PREPARED reports IN_FLIGHT,
missing reports UNKNOWN; ABORTED is fenced no-commit evidence.

COMMITTED returns original admission, original receipt time
(`submissions.created_at`, retained from Prepare), current AttemptID, positive
`attempt_revision = submission_attempts.ID`, current status, terminal verdict
and optional completion time (`current submission_attempts.updated_at`). Row IDs
are globally monotonic with allowed gaps, not contiguous counters. Current row ID
cannot precede original attempt row ID. Rejudge pending state removes former
verdict/completion; original admission stays immutable. JSON retains admission
nanosecond precision. No source, username, title/slug, compile/error diagnostics
or testcase information appears in reconciliation.

`ReconcileBatch(ctx,requestUUID,bindings)` durably stores
`{evidence_id:requestUUID,observed_at,items}` in one owning transaction. SHA256 of
ordered Go JSON `{Version:1,Bindings:bindings}` binds list order and duplicates.
A unique request row serializes contenders. One primary SQL statement samples all
rows with `statement_timestamp()` as observation time; the complete result commits
before return. Saved item shapes/admission/current attempt are validated on replay.
Result writes require an empty result, never replacing filled evidence. Same-ID
replay returns original results after commit/rejudge; changed list conflicts.
New observations need new UUIDs. IN_FLIGHT/UNKNOWN remain pending. Callers
partition their closed admitted set into bounded batches and retain evidence
UUIDs. Cross-batch atomicity or freezing later admin rejudge is not claimed.

## Integration and validation

`candidate/submission-operations.sql` adds only Submission-owned operation and
reconciliation tables outside active migration discovery, without a final Goose
number. Migration owner allocates versions/schema gates/grants. No runtime DDL,
AutoMigrate, cross-owner FK or foreign database access. Adapter methods preserve
terminal operations and filled evidence. Database append-only permissions,
retention and migration promotion remain owner integration work.

Private transport authentication/ACL, endpoint wiring, concrete Problem reservation
metadata adapter, closed-admission enumeration and finalization remain with their
owners. Parent owns shared_outbox_tx, transaction failure latching,
submissionwrite.Persist, shared docs/progress and SQL resource execution. No
end-to-end deployment or finalization is claimed by this source.

Go 1.25.8 validation from Submission: `go test ./...`, `go vet ./...`,
`go test -race ./...`. Application tests cover lost commit reply, publication
rollback/stable retry, request/admission mutation, dependency/premium failures,
cancellation and abort during metadata lookup. Domain/repository tests reject
partial/contradictory evidence, malformed identities and unbounded batches.

Opt-in `TestContestOperationsPostgres` requires the existing enrolled data-empty
PG15.6 fixture (`submission_detail_test`, restricted `detail_fixture`), owning
Goose schema and candidate SQL installed **outside** the test. Set
`ASTRACODE_CONTEST_OPERATION_TEST_PGPORT` (5432 inside the container). The binder
clears PGSERVICE, uses explicit localhost DSN without `service=''`, and performs
no DDL. Static runner build from Submission:
`CGO_ENABLED=0 go test -c -o /tmp/contest-operations.test ./internal/adapter/outbound/persistence/postgres`.
Run with `-test.run '^TestContestOperationsPostgres$' -test.v` in that fixture.
Tests exercise actual outbox rollback, concurrent retry, both fence orders,
uncommitted snapshots, immutable evidence, list conflicts, rejudge revisions and
admission precision. Parent's additional shared owning outbox helper tests that
bridge separately. Compilation/skips are not SQL execution evidence; parent
records actual fixture results against the tested source.

Parent actual execution: all7 TestContestOperationsPostgres scenarios PASS on PostgreSQL15.6, no skips, final test0.12s/complete fixture5s and verified container absence. Existing actual Submission migrations/Goose fixture gate and restricted detail_fixture role were used. The accepted shared Outbox fixture schema was installed unchanged for the new same-transaction bridge case. Existing publication/AttemptID semantics and real result application/rejudge were exercised; admission and metadata clients remain explicit synthetic test doubles.

`postgres.EnqueueSubmissionPublication(ctx, acceptedStore, prepared)` extracts the exact managed GORM sql.Tx and latches every error into the existing TransactionManager; it starts no transaction, uses no pool fallback and installs no relay. `submissionwrite.Persist` contains the original practice persistence callback shared by both callers. These are source integration seams, not an activated judged producer or an alternate pipeline.
