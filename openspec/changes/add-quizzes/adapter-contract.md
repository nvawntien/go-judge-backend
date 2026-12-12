# Quiz owning adapter — NON-BREAKING candidate

Parent-authorized P2 owning persistence follow-on to the exact Codex7 Quiz
application/contracts/tests source `28a6ae9c` (Issue128 comment7624969940).
The imported application/domain/TrackAccess bytes, existing moderation registry,
release schema pins, routes, transports and gates are unchanged. This document
records the concrete adapter handoff for Codex7/Codex1; no production publication
or runtime activation authority is established.

## Construction and ownership

Construct `postgres.NewQuizEvaluation(primarySQLPool)` from the owning **Problem
write primary**, then supply that object as both `quiz.Reader` and `quiz.Attempts`
to the unchanged `quiz.New(reader, attempts, clock)`. It implements the exact
`application/usecase/quiz/contracts.go` ports. It reads no other service database,
starts no listener/relay, and installs no schema. No alternate evaluator is added.
The application alone computes correctness and selects post-answer feedback.

`Current` joins public `quizzes.id` to distinct `review_contents.id` through
`review_contents.quiz_id`, then the same-anchor immutable published revision and
Quiz payload. It requires undeleted, unhidden DSA with matching author/track and
a decided approved review for that exact published revision. A draft NULL pointer
is invisible. Payload construction checks validator, identifiers, positive
revision number, four nonempty distinct options, Unicode and byte limits, and
rejects stored text requiring normalization rather than silently repairing it.
Reads return only the existing application's safe DTO, never a serialized domain
revision. Private feedback remains available only through successful evaluation.

## Required owning migration and visibility handoff to Codex7/Codex1

`candidate/quiz-attempts.sql` requires released00001/2 and the separately accepted
owning lifecycle00004/5/6/7 candidates. It is not allocated Goose history, an
expected-version change, or runtime DDL. Promotion needs a **new owning Problem
Goose version**, expected schema update and the parent's coordinated review.

The existing00004 `quizzes` has no current hide field. The existing approved
`public_revision_id` guard rejects clearing the pointer; this adapter does not
weaken or replace it. The new candidate therefore adds
`quizzes.is_hidden boolean NOT NULL DEFAULT false` as an independent visibility
override. Hiding sets that field while retaining the approved pointer and all
immutable history. Unhiding grants no publication: a valid approved pointer is
still required, and a NULL draft remains invisible. Deletion is checked separately
and is never used to simulate hiding. No hide API, runtime promotion or caller
coverage boolean is supplied. Parent coordinates this field in Issue128 before
activation.

## Transaction and replay boundary

`WithQuiz` starts READ COMMITTED on the primary, locks the Quiz row, then its
internal anchor. Those locks serialize hide/delete and publication replacement
through the callback. Existing author/anchor lifecycle guard semantics stay
unchanged. Any future mutation touching both Quiz and anchor must use the same
Quiz-then-anchor order. SQL lock/statement waits use the existing shared-store
two/three-second settings and respect caller cancellation.

Every `AttemptTx` method uses that same `*sql.Tx`; the handle becomes unusable on
callback return. `FindAttempt` inserts/locks a durable globally unique UUID key
before reading the receipt, including when it is absent. Only one attempt key
may be used per callback. Across Quizzes, the same UUID still serializes, and
foreign Quiz bindings conflict without returning a foreign receipt. The unchanged
application rejects changed actor/revision/selection before returning feedback.

`InsertAttemptAndEnqueue` stores the application receipt verbatim against the
current published revision and writes the existing event through
`pkg/outbox/postgres.New(primaryPool, quizOnlyRegistry).Enqueue(ctx, sameTx, prepared)`.
The candidate FKs bind the public Quiz, internal content/track and exact retained
Quiz revision, plus the original outbox fact/publication pair. Attempt rows and
keys are immutable/retained. The runtime role must be a nonowner without DDL,
TRUNCATE, trigger or replication-role bypass.

Callback errors and method errors poison the transaction, including validation
and enqueue errors deliberately ignored by the callback. A successful insert
followed by any such failure rolls back the attempt and event together. Only
confirmed commit returns success. Lost/uncertain commit returns sanitized
unavailable and requires the same attempt UUID on retry, never a replacement.

Replay verifies the saved receipt, original exact payload bytes/IDs/time, mapping
fingerprint and owning outbox association. It does not regenerate or enqueue an
event. Current access/publication is rechecked by the unchanged application on
every replay. Feedback comes from `AttemptTx.Revision(savedRevisionID)` on the
same immutable internal anchor even after approved replacement. Current hide or
deletion denies replay without deleting its original receipt. Trusted incoming
identity/session revocation remains the inbound authentication adapter's job;
this increment implements no network authentication.

## Existing event and independent registry

The existing event registry/semantics and add-quizzes API contract specify:

| Field | Value |
| --- | --- |
| Full type | `astracode.quiz.answered.v1` |
| Producer/source | `problem` / `astracode/problem-service` |
| Destination | `astracode.problem.events` |
| Kind | `quiz-attempt` |
| Subject / Kafka key | original AttemptID UUID |
| Cohort | `quiz-evaluation` |
| Concrete candidate lane | `quiz-evaluation.v1` |
| Separate mapping version | `problem-quiz-evaluation-v1` |

The lane is the concrete mapping supplied by this authorized candidate; the
permanent event documents define kind/cohort, not an already installed relay.
`QuizEvaluationRegistry()` contains only this mapping. The existing
`problem-notification-v1` registry source and fingerprint are untouched. A future
relay must explicitly use this distinct registry/version; construction does not
activate it.

The payload is derived only from `Receipt.EventData()`:
`user_id`, `quiz_id`, `quiz_attempt_id`, `correct` Boolean and supported `track`.
Producer validation rejects missing/null/wrongly typed fields, duplicate keys and
all extra fields. No selection, key, explanation, question, revision content or
internal anchor is published. Envelope IDs are canonical nonzero UUIDs and time
is sampled from the owning database. Known canonical request correlation from
trusted `requestctx` sources `gateway`/`propagated` is retained; unknown,
`legacy_attempt` or generic `internal_generated` diagnostics are omitted rather
than inferred to identify a request. Correlation grants no authority. Saved
replay retains the original correlation and bytes even under a new request.

## Verification and executed PostgreSQL evidence

All new source/tests are `postgres/quiz_evaluation*.go`; the only schema candidate
is `candidate/quiz-attempts.sql`. No app/domain/moderation/gate source is edited.
Module checks use Go1.25.8. Parent-authorized owning adapter P2 implements the
persistence follow-on within existing tasks2.2/2.3. Selective reuse commit
`68612466` imports the exact Quiz app/contracts/tests from `28a6ae9c` and exact
TrackAccess source; it imports no Quiz UI. The inherited eight completed tasks
describe the original app/UI work, not completed UI import or runtime activation
in this branch. The parent owns full-root verification, final commit/PR and any
formal exact-commit verdict.

The ordinary module run skips `TestQuizEvaluationPostgres` unless the existing
marked `reviewPublicationSQLDatabase` fixture is explicitly enabled. The parent
reported actual `TestQuizEvaluationPostgres` execution: **all nine scenarios PASS
in 1.07s**, on the disposable PostgreSQL15.6 fixture with official Goose and
existing00001/2 + owning candidates00004/5/6/7 + this Quiz candidate installed
**outside the test**. The parent verified fixture cleanup. Tests do no
DDL/provisioning, container operations or trigger bypass; their rows are synthetic.
Synthetic approved publication SQL witnesses are not production approval evidence
and do not enable the existing disabled approval branch.

Build from `services/problem`:

```sh
CGO_ENABLED=0 GOTOOLCHAIN=go1.25.8 go test -c \
  -o /tmp/quiz-evaluation.test ./internal/adapter/outbound/persistence/postgres
```

Invocation for the parent-executed suite, with existing marker/loopback checks:

```sh
ASTRACODE_REVIEW_LIFECYCLE_SQL=1 \
ASTRACODE_REVIEW_LIFECYCLE_TEST_PGPORT=<enrolled-unprivileged-port> \
  /tmp/quiz-evaluation.test -test.run '^TestQuizEvaluationPostgres$' \
  -test.v -test.count=1
```

The nine passing real SQL scenarios cover draft invisibility and private feedback/event boundary,
12 concurrent replays plus restart, global cross-Quiz/actor collisions, retained
old revision after replacement, hidden/deleted replay and invalid-current-actor
rejection, real shared-store publication rejection with complete rollback,
ignored enqueue errors, cross-Quiz/anchor/revision FK rejection,
post-write callback/validation rollback, and owning
Quiz/anchor locks with hide winning first. Invalid actor coverage is the exact
application actor gate, not live Auth revocation or premium runtime acceptance.
SQLmock covers corrupt revision rejection, escaped transaction rejection,
sanitized write/commit failures and feedback suppression on uncertain commit.
This actual execution is parent-reported evidence, separate from this agent's
local compilation/default skipped run. Independent scoped Codex peer review by
Archimedes reported PASS; it is not a formal ChatGPT exact-commit verdict.

### Local evidence (2026-12-11)

- Problem baseline `GOTOOLCHAIN=go1.25.8 go test ./...`: PASS after workspace
  writes recovered from EDQUOT (`/tmp/quiz-evaluation-baseline.log`).
- Final Problem module `go test ./...`, `go vet ./...`, `go test -race ./...`,
  all with `GOTOOLCHAIN=go1.25.8`: PASS. Logs respectively
  `/tmp/quiz-evaluation-unit.log`, `/tmp/quiz-evaluation-vet.log`,
  `/tmp/quiz-evaluation-race.log`.
- Six focused `TestQuizEvaluation*` unit groups: PASS. The local default run
  skipped the opt-in SQL test; the subsequent parent-executed all-nine SQL PASS
  and verified cleanup are recorded above.
- CGO-disabled static binary build above: PASS; `/tmp/quiz-evaluation.test`.
- `openspec validate add-quizzes --strict`, `git diff --check` and whitespace
  checks including all six adapter/candidate/contract files: PASS. Application,
  domain, TrackAccess and all shared Community artifacts are unchanged.
- Root `make test-quick` initially stopped before tests on an env-template copy
  with EDQUOT. Parent's full-root verification is currently running; its result
  will be added by the parent. No gates or shared Community artifacts changed.
- Only adapter-contract/progress documentation was updated for this evidence
  handoff. No task checkboxes, source, runtime activation, commit, merge, push,
  production configuration or formal exact-commit verdict changed in this update.

Final parent root make test PASS:627website tests/build,17strict OpenSpec, Go test/vet/race and Compose. Initial incomplete npm/webpack EDQUOT runs retained; owned worktree/dependencies moved home. One unchanged accepted Outbox temporary-PID marker race failed; focused race retry and final unchanged fullroot PASS. No shared core/gate source edited.

Integrated normal merge0dc00d59 with current develope0cca3ab resolves exactly six Community add/add conflicts using published Codex7 PR142f77081d8 byte-for-byte; no other conflicts. Adapter/evaluator/sharedOutbox/TrackAccess behavior unchanged. Final integrated make test PASS:698website tests/build,26strict OpenSpec; no extra SQL execution needed for unchanged owning source/candidate. Runtime authority remains separate.
