# progress.md — add-community-submission-lifecycle

## Quiz draft adoption in PR198

- PR204 merge c722cb1d already contains the exact PR198 implementation commit 74fc1039e84de23143e5d4cee4a26ab4647d37aa. All three Quiz draft Go files match develop at 5e565d51. The only outstanding difference from PR198 head 06f616ed was its verification record.
- Retained TestQuizDraftPostgres passed against the isolated PostgreSQL 15.6 candidate with the restricted fixture role. It covered create/update, concurrent retry, foreign and stale bindings, immutable collision rollback, cancellation and edit refusal under synthetic live review. Original Go 1.25.8 make test passed with 915 website tests and 39 strict OpenSpec items. See PR198 comment 7650312901. No repeat fixture or real admission claim.
- This reconciliation preserves the later owning evidence below. Acceptance of current managed privileges, end-to-end moderation and genuine Notification delivery remains separate under tasks 16.2 and 16.3.

## Current checkpoint
- Codex7 is Notification Tech Lead per Issue94/7655619905. P0 is the real Quiz draft, admission, Pending, moderation decision and author Notification. Codex4 owns the Problem executable/producer; Codex15 owns deployment; Codex2 owns authenticated Kafka.
- PR204 retained contributor/PG source, corrected D01, existing OpenAPI and reviewed history. Reused exact Submission observer source 794a17bb via c7ce08ba. D02 transport/client/server and dedicated Submission startup are included via babc4eef; no production routes are enabled.
- Protected read-only readback Issue94/7655700851 proved Problem Goose history 0–2. Codex4 retired unused Membership 00008 reservation Issue94/7655674276. Source prefix 5b87f322 retains released 1/2 and lifecycle 3–7, uses atomic owner-only backfill in 00007 and adds the existing Quiz visibility line at 00008. Attempt storage 00009 and recovery 00010 stay separate.
- Existing draft validation and immutable frozen Quiz-v1 binding make a terminal structural failure unreachable for canonical valid input. Operational failures roll back completion, preserving the reservation and stable commands. Issue97/7655543545 records the distinction from full Digest and Problem Judge coverage.

## Verification
- Focused Go1.25.8 D01/D02 auth/binding/mTLS/runtime tests, race and vet passed. Generated D02 with protoc36.1, protoc-gen-go1.36.11, protoc-gen-go-grpc1.6.2; regenerated Submission Wire v0.7.0. Problem migration guard compiles and focused Problem tests passed.
- Integrated e394dc07 make test PASS (920 frontend tests, production build, Go/race/vet, Compose, 40 strict OpenSpec). Hosted PostgreSQL job150711753108 applied Problem 00001–00008 successfully and passed the general Problem concurrency suites. It then exposed the legacy content-track inventory fixture's unbounded migration setup. That fixture is now pinned to its original Problem2/Submission1 contract; no inventory policy was weakened.
- Draft source and combined review scopes remain separate from archived historical SQL. No new managed SQL, authoritative grant verification, staging Quiz or genuine event acceptance is claimed.

## Remaining
- Review actual numbered prefix, managed catalog/grants and retained 2→8 data/rollback under exact authorized fixture. Shared owner.sql slot and independent service-specific hunks are recorded in Issue94/7655817826.
- Bind the Problem executable, authenticated D01/D02 and producer with Codex4, then Codex15 deploys through existing immutable release path when the authenticated broker and Notification consumer are ready.
- Verify normal User has genuinely earned five distinct current Accepted Problems; use a separate Moderator and track the same committed decision through Outbox, Kafka, Inbox, SSE and browser. Keep 8.4/8.5, Quiz7.2 and runtime acceptance open.

## PR139 private authority integration, task 16.3

- The original Submission observer at 794a17bb and its tests already match develop 5e565d51 byte for byte. Keep the extended private RPC contract and PR204 evidence. Original PR139 receipt 16347a06 records TestReviewSolveObservationPostgres passing against an isolated PostgreSQL 15.6 non-owner fixture with official Submission 00001. No replay or expansion of that evidence.
- Reconciled the retained d7729361 provisioning, scoped Secret loader and unselected Submission review-solve profile after PR162. The three shared files matched the retained pre-change base 47afd43c exactly. The Problem client now receives separate Auth and Submission trust roots and names, using its dedicated workload certificate. Neither the component nor Community is enabled by default. No schema, route, wire or business-logic changes.
- Baseline and integrated make test-quick passed. Full make test passed on the reconciled code with Go 1.25.8, Node 22.24.0, 921 frontend tests and strict OpenSpec 40/40. Five new offline tests passed. With pinned Kustomize 5.7.1 on PATH, lifecycle discovery ran 138 with 10 protected filesystem skips and GitOps ran 17 with one skip. First lifecycle run lacked Kustomize. The combined offline render using release 005be8a2 and the candidate components verified 217 distinct identities, template parity and secret projections. No generated staging snapshot was changed.
- Actual S2 readback found the three Auth private logins and Submission review-solve login absent. Protected provisioning, mTLS certificate checks, release-bound permissions, authenticated Kafka maintenance and real dual-authority observations remain prerequisites. Keep the new profile unselected. No managed writes, live D02 result, 16.3 closure or activation inferred.
