# D01/D02 — proposed review admission authority

Status: **PROPOSED, NON-BREAKING additive private contract**. Owners: Auth for D01, Submission for D02; Problem consumes. Codex9/Auth owner and Codex2/Submission owner must return explicit acceptance/amendments and immutable implementation/native/security handoffs. No external implementation, proto generation or activation is authorized by this draft. Counts-r2 is unchanged.

## Reusable source and exact semantics

Inspected source baseline `9b3c1f7c8d50c3232a1ebafde2b6aee426d8beb6` (identical in tested Problem source `b1f31afba9c675d4b94f7138e8e38ca31af86801`):

- Auth `services/auth/internal/domain/entity/user.go` and `application/usecase/auth/verify_email.go`: activation sets `IsActive`; `IsSuspended` is independent. Proposed D01 eligibility is current existing user AND IsActive AND NOT IsSuspended. Missing/inactive/suspended returns the same ineligible decision. No new verified column, username lookup, ModeratorDirectory or email authority is needed.
- Submission `services/submission/internal/adapter/outbound/persistence/postgres/submission.go:173` already computes `COUNT(DISTINCT problem_id) FILTER (WHERE status = Accepted)` for `user_id`. Reuse that owning current-state aggregate, not Accepted submission count or historical attempt results. A rejudge removes a problem from this set only if no other current Accepted submission for that same problem remains. The existing aggregate has no Problem database or deletion join; existing rows for subsequently deleted problems remain included. No implicit contest exclusion exists in the inspected source. Future contest/deletion changes need owning policy acceptance, never a cross-database read.

D02 proposed minimum response is an attested `at_least_five_distinct_accepted` boolean; an exact solve count or submission history is unnecessary for admission. Owner may retain the existing int64 aggregate internally. Account activation and threshold are distinct results; neither grants TrackAccess.

## Proposed operation shape (wire names not frozen)

Separate Auth and Submission operations accept canonical nonzero UUID `request_id`, `author_id`, `review_id`, `content_revision_id`, fixed purpose `review-admission-v1`, and return the same binding, one eligible/threshold boolean, `observed_at`, `valid_until`, and a bounded immutable `policy_revision`. Owner observation uses one authoritative primary read for its own decision. Native timestamps must retain seconds/nanoseconds without float conversion. Problem persists the complete returned binding and policy evidence with the admitted review. No reference solution, testcase, profile, email, username or diagnostic text is returned.

This is a read-only observation contract, not a durable owner command ledger or cross-service snapshot. A retry may observe changed current state; Problem must not silently replace the evidence of an already committed admission command. Changed/malformed response binding fails unavailable. A negative decision never becomes unavailable and an outage never becomes a negative decision.

Private transport requires certificate-verified Problem workload plus exact operation ACL; user headers/metadata are not workload authentication. Problem must separately authorize the actual user/current author locally. Propose at-most2s per owner call and no automatic server retry; earlier cancellation propagates. Missing authentication/ACL fails before lookup; malformed input fails invalid argument; storage/dependency/time uncertainty is sanitized unavailable. Telemetry contains only bounded classifications, no IDs or personal data.

## Actual decisions requested

D01: accept the existing activation/suspension predicate and minimum bound response, or provide an accepted equivalent source. D02: accept current-distinct/rejudge/deleted-problem semantics above and boolean threshold response. Both owners/security: accept exact caller/method identity and the common freshness proposal in `review-freshness-track-authority.md`, then supply immutable native/generated/server conformance source. Existing Auth directory/counts native approval does not approve these new operations.

Required acceptance: duplicate Accepted rows count once; rejudge with/without another Accepted; missing/inactive/suspended; threshold4/5; changed binding; zero/noncanonical UUID; one-statement own snapshot under concurrent changes; canceled/expired/outage; unauthorized workload/method; no profile leakage. Read-only source/unit tests are not private transport/runtime acceptance. No resource execution is requested here.
