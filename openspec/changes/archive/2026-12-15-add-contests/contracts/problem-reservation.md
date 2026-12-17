# Problem reservation and admitted-submission metadata

Status: **NON-BREAKING private application additions**, source/candidate only.
Implements the bounded Problem dependency of tasks 3.1/3.2, with the bound metadata
addition explicitly requested by the parent. No public API, native method,
listener, gateway route, active migration, producer or default read policy changes.
Authority: Codex1 [Issue129 decision7624055717](https://github.com/nvawntien/astracode/issues/129#issuecomment-7624055717),
existing [Contest lifecycle](contest-lifecycle.md), and the metadata sequence in
[handoff7624347029](https://github.com/nvawntien/astracode/issues/129#issuecomment-7624347029).

## Construction and scheduling authority

Use the owning Problem `*sql.DB` pool, including `gormDB.DB()` from the current
composition root. Construct `postgres.NewContestReservationRepository(pool)`,
then `contestreservation.New(repository)` from the application use-case package.
Reserve, Reschedule and Resolve receive existing `auth.Claims` plus a domain
`contestreservation.Command`. They require a nonblank authenticated user and the
existing exact `rbac.RoleAdmin`. Claims must be verified by existing trusted
middleware/application authorization, with current session checks; never decode
claims from command JSON. No caller boolean, workload label or request role is
an authorization credential. The PostgreSQL adapter is an outbound port, not a
public entrypoint. Future private exposure additionally requires verified caller
service identity and method ACL through the shared owner-controlled integration.

All application operations use a two-second maximum context budget; an earlier
caller deadline/cancellation wins. No transaction spans another service call.

## Reserve / Reschedule / Resolve binding

| Field | Semantics |
| --- | --- |
| `Kind` | `reserve` or `reschedule`; Resolve retains the original kind |
| `OperationID` | Canonical lowercase nonzero UUID, globally unique logical scheduling operation |
| `ContestID` | Canonical lowercase nonzero UUID; owning reservation aggregate |
| `ExpectedRevision` | Current Problem/Contest schedule revision, zero for first Reserve; positive for Reschedule; less than MaxInt64 |
| `ProblemIDs` | Exactly four distinct positive int64 IDs, ordered exactly as Contest's pending schedule |
| `StartsAt`, `EndsAt` | Exact instants; UTC canonicalization, 90 minutes apart; JSON preserves nanoseconds |

The resulting evidence fields map directly to Contest `ReservationEvidence`:
`OperationID`, `ContestID`, `Revision = ExpectedRevision + 1`, `StartsAt`, `EndsAt`,
`ConfirmedProblemIDs`. The metadata contains no statement or private testcase
material. Copy these fields explicitly at the service boundary; do not import
another service's internal packages or reinterpret numeric resource IDs as UUIDs.

A committed operation recovers its original evidence before checking current
time/revision/Problem state. Every binding field must match; an operation UUID
reused with a changed binding conflicts. Resolve accepts the full original
binding and returns the same evidence or nil (UNKNOWN). UNKNOWN is observational,
not proof of rollback, release authority or permission to replace the operation.
A commit timeout remains uncertain and must resolve the same operation.

The immutable ledger is separate from the current reservation pointer and four
Problem claims. Lock order is operation anchor, Contest anchor, numeric Problem
rows ascending. All four undeleted DSA checks, foreign-ownership checks, immutable
evidence, claims and revision pointer commit together. The owning Problem row
locks serialize with existing locked edit/delete/publish/hide transactions.
Primary `clock_timestamp()` is sampled after all locks/checks. New Reserve must
precede its start. The accepted bounded Contest implementation permits Reschedule
only before both starts, with changed start and the same ordered four IDs. No
selection replacement, release, cancellation, reuse or publication policy is
invented. Foreign ownership conflicts regardless of the proposed window.

## Bound metadata for an admitted hidden Contest submission

Construct the separate
`contestreservation.NewSubmissionMetadata(repository, admissionAuthority)` use
case and call `Execute(ctx, admission)`. This is independent of admin scheduling.
The injected outbound `ContestAdmissionAuthority.AuthorizeAdmission(ctx, admission)`
MUST authenticate/authorize the existing trusted Submission workload AND verify
the entire admission against authoritative Contest-issued evidence. It must
reject any altered field; trust in service identity alone does not authenticate
admission contents. A missing authority fails closed. The increment deliberately
installs no permissive implementation or listener. Exact private identity/native
mapping remains Codex1-owned; the concrete trusted bridge remains a runtime
integration prerequisite.

| Admission field | Semantics |
| --- | --- |
| `OperationID` | Canonical nonzero UUID of Submission's logical admission operation, **not** Problem's scheduling operation |
| `ContestID`, `UserID` | Canonical nonzero UUIDs from the immutable admitted binding |
| `SubmissionID`, `ProblemID` | Original positive int64 server identities, immutable on retry |
| `RegistrationID` | Canonical nonzero UUID from successful Contest admission evidence |
| `ScheduleRevision` | Positive int64 admitted confirmed schedule revision |
| `AdmittedAt` | Exact trusted Contest primary admission instant, never a request timestamp |

The authority must verify registration/evidence authenticity with Contest; Problem
never queries Contest tables or accepts an unverified assertion of registration.
Under one owning transaction, metadata lookup share-locks the Contest anchor and
Problem row. It requires the current Problem reservation revision to equal
`ScheduleRevision`, matching Contest ownership, selected Problem membership,
undeleted DSA state and `StartsAt <= AdmittedAt < EndsAt` using its own immutable
schedule. Its post-lock primary clock must have reached start and admitted time.
Missing/foreign claims and stale revisions fail closed. Recovery after the end
is allowed for a genuine earlier admission; end does not erase accepted work.

The result is only `{ID,Title,Slug,Track,TimeLimit,MemoryLimit}`; time is seconds and
memory MiB as in existing GetProblem. It includes no body, examples, source,
testcase location/content or author identity. It ignores `is_hidden` only for this
verified, bound metadata operation, never changes it, and never publishes a
Problem. Default public/admin/practice reads and caches remain unchanged.
The authority sees the complete binding; Problem does not create a second
admission ledger or independently authenticate a caller-supplied admission.

## Persistence, errors and verification

Candidate schema: `../candidate/problem-reservations.sql` in this change folder,
owned exclusively by Problem. It adds stable lock anchors, append-only operation
metadata and exclusive Problem claims. No runtime DDL. Promotion requires a NEW
owning Problem Goose version and expected-version update coordinated with Codex1;
Contest00001 is unrelated. Restrict runtime ledger permissions to SELECT/INSERT.

Existing Problem invalid-input/not-found/auth/permission/internal errors are
reused; `contestreservation.ErrConflict` is an existing-style 409 application
error. Missing/deleted/non-DSA Problems return the same not-found category.
Conflicts disclose no foreign Contest IDs or private content. Transport mapping
and authentication must precede any network exposure.

Unit/sqlmock tests exercise four-row atomicity, per-write rollback, uncertain
commit, exact replay, all binding drift, ownership/revision/selection drift,
missing/deleted/non-DSA, lock-time cutoffs, trusted admin checks, admission
permission/deadlines and metadata windows/visibility. The sqlmock dependency
already resolves through this repository's Go workspace (Auth requires v1.5.2);
standalone GOWORK=off Problem test dependency declaration is not changed here.

Prepared real PostgreSQL tests use build tag `problem_reservation_sql`. The parent
runs them; this increment starts no container. They connect only to TCP
127.0.0.1:5432, postgres database/user, gated by both explicit fixture markers:

```
PROBLEM_RESERVATION_DISPOSABLE_SQL_FIXTURE=1
PROBLEM_RESERVATION_SQL_FIXTURE_MARKER=codex8-contest-backend-20261211
```

Each test creates/drops a random schema, applies the existing Problem migrations
00001/00002 there plus the candidate, and seeds hidden DSA Problems. No public
schema is modified. Tests cover 16 concurrent retries, competing ownership,
reschedule and historical recovery, injected fourth-claim failure with complete
rollback, and bound hidden metadata with unchanged default visibility.

Build a static test binary from `services/problem` with Go1.25.8:

```
CGO_ENABLED=0 GOTOOLCHAIN=go1.25.8 go test -c -tags problem_reservation_sql \
  -o /tmp/problem-reservations.test ./internal/adapter/outbound/persistence/postgres
```

The static runner needs no Go installation. Set `PROBLEM_RESERVATION_SQL_ROOT` to
the copied checkout root containing the two owning migration files and this
candidate, then invoke the binary with
`-test.run '^TestContestReservationSQL' -test.v -test.count=1` inside the parent's
marked disposable PostgreSQL container. The default source root is inferred only
when running `go test` from the package directory. Actual SQL execution evidence
must be recorded by the parent; compiled or skipped tests are not SQL acceptance.

## Local source verification (2026-12-11)

Before writes, owning Problem baseline `GOTOOLCHAIN=go1.25.8 go test ./...` PASS.
After the metadata addition, from `services/problem`:

- `GOTOOLCHAIN=go1.25.8 go test ./...` PASS.
- `GOTOOLCHAIN=go1.25.8 go vet ./...` PASS.
- `GOTOOLCHAIN=go1.25.8 go test -race ./...` PASS.
- The static tagged build command above PASS; artifact `/tmp/problem-reservations.test`.
- Root `openspec validate add-contests --strict` PASS; `git diff --check` PASS.

No Docker or PostgreSQL execution was performed by this increment. The parent
owns focused SQL execution/evidence. Shared Submission work is concurrent and
was not edited here; progress/tasks and commits remain parent-owned.

## Exact files owned by this increment

All paths below are relative to the worktree root:

```
services/problem/internal/domain/contestreservation/reservation.go
services/problem/internal/domain/contestreservation/reservation_test.go
services/problem/internal/domain/contestreservation/submission_metadata.go
services/problem/internal/application/port/outbound/contest_reservation.go
services/problem/internal/application/usecase/contestreservation/reservation.go
services/problem/internal/application/usecase/contestreservation/reservation_test.go
services/problem/internal/application/usecase/contestreservation/submission_metadata.go
services/problem/internal/application/usecase/contestreservation/submission_metadata_test.go
services/problem/internal/adapter/outbound/persistence/postgres/contest_reservation.go
services/problem/internal/adapter/outbound/persistence/postgres/contest_reservation_test.go
services/problem/internal/adapter/outbound/persistence/postgres/contest_reservation_metadata.go
services/problem/internal/adapter/outbound/persistence/postgres/contest_reservation_metadata_test.go
services/problem/internal/adapter/outbound/persistence/postgres/contest_reservation_sql_test.go
openspec/changes/add-contests/contracts/problem-reservation.md
openspec/changes/add-contests/candidate/problem-reservations.sql
```

Parent execution update: all four TestContestReservationSQL groups actually PASS on cached PostgreSQL15.6 with the existing owning migrations and candidate. Tests1.3s, complete fixture3s, no skips; container removed/absence verified. The application adds final cancellation guards after repository success, with deterministic regression coverage. Default public visibility and schema versions remain unchanged. No private transport/runtime activation acceptance is inferred.

## Local integration (NON-BREAKING)

Problem owns ContestReservations.Confirm on a separate mTLS listener. Only the
Contest workload can attest a canonical Admin ID after trusted gateway, session
and Admin checks. No role is accepted on the wire. Expected revision zero
selects Reserve, positive selects Reschedule. Replaying the same operation
recovers the original evidence. Preserve order, UTC instants and full int64 IDs.
Problem Goose 9 installs the reservation ledger. Contest Goose 2 installs ratings.
The optional Contest gateway profile exposes the owning OpenAPI operations
except health. Existing routes and other environment profiles are unchanged.
