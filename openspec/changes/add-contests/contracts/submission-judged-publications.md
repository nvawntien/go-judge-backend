# Contest-scoped judged publication bridge

**NON-BREAKING existing-event production**, add-contests 3.3/3.5 under
Submission/Outbox ownership. Isolated branch codex8/contest-judged-publications,
base4f8a3e3c. No event/proto schema, route, migration, listener registration,
new pipeline/bus or practice classification authority is introduced.

NewApplyJudgeResultUseCaseWithJudgedPublisher delegates the existing metrics
constructor and explicitly attaches outbound.JudgedPublisher. Old constructors
remain unchanged and unregistered by default. Explicit opt-in with a nil publisher
fails closed before any transaction or verdict/SSE writes. The hook receives only Submission
ID/AttemptID, inside the existing TransactionManager callback after
submission/results/attempt writes. Error or cancellation rolls back the whole
transaction; SSE stays after successful commit. Existing CurrentAttemptID and
terminal guards suppress stale, duplicate and conflicting terminal results.

postgres.NewContestJudgedPublisher(store,registry) requires the accepted shared
Store and its same registry containing ContestJudgedMapping(). It uses the
managed GORM context transaction, never a pool fallback or second transaction.
It requires a COMMITTED durable operation, complete matching original admission,
matching submission user/problem, original attempt membership, and current
terminal attempt/status. Current numeric attempt row ID must be positive and at
least the original row ID. No operation lock reverses Commit's existing lock
order; COMMITTED binding is immutable and the result caller holds submission lock.

Mapping: producer submission, source astracode/submission-service, kind submission,
type astracode.submission.judged.v1, topic astracode.submission.events, positive
decimal Submission subject/key, cohort submission-verdict, lane submission-verdict.v1.
The mapping composes in the accepted registry and installs no alternate framework
or relay. Runtime owner must explicitly compose/register it; no callsite is wired.

Typed CloudEvents 1.0 data contains only user ID, numeric Submission/Problem IDs,
current AttemptID, original submissions.created_at as submitted_at, lower_snake_case
verdict, attempt row ID as decimal-string attempt_revision, current attempt.updated_at
as completed_at, track=dsa, original contest ID and admitted_at. The committed
Contest admission/metadata path supplies existing DSA authority. No association
emits nothing and never infers practice track. No source, names, title/slug,
contacts, compile/error output or testcase content is queried. Producer validation
rejects extra fields. Only known canonical request correlation is preserved;
legacy AttemptID diagnostic fallback, unknown provenance and all-zero UUID
correlation are omitted. Date-time values require years 1 through 9999. Envelope time is persisted attempt
completion; original admission nanosecond precision remains intact.

Fact/event/publication UUIDs and bytes commit through existing
EnqueueSubmissionPublication's exact sql.Tx/failure-latch bridge. Validation,
lookup, mapping and enqueue errors poison that transaction. Failed transactions
may allocate fresh UUIDs on retry because none committed. Once committed, terminal
duplicates cannot enqueue again or replace original identity/bytes. Rejudge emits
its new current terminal attempt/revision in the same ordered submission stream;
stale old results remain inert. Pending rejudges still require authoritative
reconciliation; a terminal event alone cannot freeze Contest standings.

Unit tests cover hook ordering, rollback/no SSE, cancellation, duplicate/stale
suppression, rejudge, privacy, provenance, invalid/foreign admission, revision
range, missing managed context, nil configured publisher, zero correlation and
year-zero timestamp rejection.

Parent executed the new
`TestContestOperationsPostgres/contest_judged_publication_transaction` on the
existing enrolled PostgreSQL 15.6 fixture: **PASS, 0.02 seconds**, no skip.
Complete fixture execution took **3 seconds**; the fixture was removed and
cleanup confirmed. Existing owning migrations, candidate tables and unchanged
shared outbox schema were installed externally; the test performed no DDL.
The scenario verified actual shared-event enqueue followed by full rollback,
duplicate bytes/identity, stale suppression, current rejudge revision/ordering,
private-content exclusion, zero-correlation omission and practice no-op.

Go 1.25.8 Submission baseline test/vet and module test/vet/race passed; focused
regressions passed after the final review fixes. Static runner
`/tmp/contest-judged.test` was built with CGO_ENABLED=0 and stripped debug symbols;
SHA256 `1b1d8efbd7299b91cadb411fc3ab3b663f8343935f6238fb3b4ccc49dd23af92`.
After execution, EDQUOT recovery replaced the redundant /tmp copy with a symlink
to identical `/home/vantien/.cache/astracode/contest-judged.test`; use
`docker cp -L` or resolve the path for a future copy.
Hilbert's independent scoped Codex peer source review passed. This is not a
designated ChatGPT exact-commit verdict. Parent root full verification is running;
its final result and final commit/PR remain parent-owned.

Private transport/ACL, dependency wiring, migrations/grants and live Contest
projection/finalization remain separate. This proves owning persistence, not
activated runtime, remote authorization or a deployed end-to-end journey.

Final parent root make test PASS:627website tests/build,16strict OpenSpec. Initial npm/webpack EDQUOT runs retained; moving only owned worktree and exact-lockfile dependencies to home restored unchanged full gate.
