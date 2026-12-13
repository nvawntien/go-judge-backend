# Submission current solve observation — NON-BREAKING

Existing Community task1.4/D02 owning dependency. Construct `revieweligibility.New(postgres.NewReviewSolveObserver(primarySQLPool))` inside Submission. This is application/persistence source; no public route, private listener, new environment variable, schema migration, service registration or gateway change is installed.

`Execute(ctx, Request)` accepts canonical nonzero UUID request/author/review/revision identifiers and fixed purpose `review-admission-v1`. A trusted inbound adapter must authenticate the Problem workload and authorize this exact method; supplied identifiers grant no access. Returned Observation echoes the entire binding, `DistinctAccepted int64` and owning database `ObservedAt` in UTC at native precision. Both layers apply a two-second context budget and reject successful reads completing after cancellation. Errors are sanitized and never converted into a zero count.

One primary PostgreSQL statement reads current `submissions` rows for the exact author and current Accepted status, counts DISTINCT numeric problem_id and returns statement_timestamp(). Multiple accepted submissions for one Problem count once; another accepted submission preserves the count during one rejudge, while rejudging its final current Accepted submission removes it. Historical attempt verdicts do not override current submission status. Nonpositive stored Problem identifiers fail unavailable. No foreign database join or copied Problem ownership is introduced. A real zero aggregate succeeds.

This is a current observation, not durable admission or a frozen command receipt. Repeated calls may observe legitimate rejudge changes. It supplies no account verification, entitlement, eligibility boolean, valid_until or freshness policy; Codex1 coordinates accepted native binding/freshness/clock policy and Codex9 retains D01 Auth authority. Premium containment remains unchanged.

Verification: Go1.25.8 Submission go test/race/vet PASS. Actual TestReviewSolveObservationPostgres PASS0.02s on existing authorized PG15.6 fixture, released Submission00001 through official Goose3.30.0, restricted nonowner role. Covers real0 and5, distinct/foreign/status filters, duplicate/rejudge semantics, old attempt exclusion, uncommitted MVCC visibility and corrupt identifier refusal. Fixture elapsed3s,1CPU/512MiB/256MiB tmpfs; container absence verified. Logs remain task-local outside the repository. Initial root baseline hit shared/tmp quota; moving only compiler/test scratch to the owning home-cache filesystem restored green baseline before implementation, without weakening checks. Focused independent Codex peer review PASS; not a designated ChatGPT verdict or runtime deployment acceptance.

Smoke: seed synthetic accepted submissions for five distinct Problem IDs, call the private application method with full canonical binding, assert count5; rejudge the final Accepted row for one Problem, observe count4; make storage unavailable and require unavailable with no fabricated count. Authenticate the future real private transport before exposing this method.

## NON-BREAKING private gRPC binding

`submission.v1.ReviewSolveService/ObserveSolves` exposes this same owning observation
on a dedicated verified mTLS listener. The server checks the exact configured
Problem workload URI before inspecting request content. Only this method is
registered. The client requires verified Submission server identity and Problem
client credentials. Both sides use shared private RPC observability, one call
without retry and a two-second ceiling that preserves earlier cancellation/deadlines.
The response echoes the whole binding, nonnegative `distinct_accepted` and the
original database timestamp without rounding. Invalid requests, unavailable reads,
wrong identities and tampered responses cannot become authoritative zero counts.
This binding adds no public gateway route, event or database contract. Activation
requires a dedicated private listener and bounded read-only Submission primary
pool with only the owning observation's column read privileges.
