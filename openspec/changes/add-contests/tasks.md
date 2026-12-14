## 1. Requested bounded early Apply

- [x] 1.1 Implement the transport-independent Contest foundation and recoverable reservation-confirmation seam. Verify stable identity, registration uniqueness, stale/pending reservation evidence and immutable revision transitions with deterministic tests.
- [x] 1.2 Implement ADR0014 Authorize and Resolve over the owning transaction. Verify competing attempts, authorization versus reschedule or seal in both orders, terminal immutability, lost responses, exact deadline and deferred same-attempt reevaluation.
- [x] 1.3 Implement outcome reporting and predecessor validation. Verify legal outcomes per channel, independence, unknown and stale predecessors, lost report recovery, duplicate evidence and sanitized conflicts.
- [x] 1.4 Prepare additive candidate SQL, owning PostgreSQL repositories and executable SQL tests for the above invariants. Verify both race orders, lock waits crossing start and repeated transaction rollback/recovery using the approved disposable SQL fixture when authorized.
- [x] 1.5 Submit the exact bounded source for focused independent review and hosted verification. Record actual test names, commit and check results, and send the immutable dependency handoff to PR110 and Issue94.

## 2. Follow-on authority required

- [x] 2.1 Implement normal and catch-up reminder scheduling and atomic registration/reminder publications through the approved shared outbox pin. Verify real SQL rollback on publication failure, concurrent deduplication and replay, exclusive start, obsolete revision and permanent event validation.
- [ ] 2.2 Resolve E01 and other native mapping questions with the PR110 owners and record the decision against an exact contract hash. Verify the accepted client/server binding, privacy and conformance vectors. Obtain separate authorization before generation or adapter work.
- [x] 2.3 Update directly affected service architecture, flows and data documentation after corresponding approved source and runtime changes. Verify links and strict OpenSpec validation. Record hosted source, real integration and lifecycle evidence separately.


## 3. Owner-assigned complete Contest journey

- [ ] 3.1 Define and coordinate NON-BREAKING Contest public and private API contracts, numeric Problem/Submission references, admission/commit reconciliation, and owning contest_db Goose requirements with Codex1 and affected owners. Preserve historical frozen evidence.
- [x] 3.2 Implement contest management and confirmed DSA problem scheduling, list/detail and registration/participation with trusted authorization, owning persistence and server-side time windows. Coordinate frontend with Codex3.
- [x] 3.3 Implement recoverable admission and integrate Submission's atomic submission/attempt/outbox path without changing practice judging or AttemptID fencing. Verify concurrent retry, delayed commit, closed window, membership and unavailable dependencies.
- [x] 3.4 Implement deterministic live standings calculation under owner-confirmed ranking rules, using numeric IDs and trusted admission times. Verify ties, penalty verdicts, unsolved problems, input-order independence and window boundaries.
- [x] 3.5 Implement durable attempt-aware judged projection, reconciliation and standings finalization with the existing outbox. Verify duplicate/stale/conflicting revisions, late verdicts, unfinished admissions and atomic completion publication.
- [x] 3.6 Complete Contest UI and end-to-end integration with the owners, exercise create/schedule/register/participate/judge/results/completion, and hand off actual tests, API/event dependencies, migrations, configuration and blockers. Keep unavailable Notification paths explicitly disabled.

## 4. Leaderboard and rating follow-on

- [x] 4.1 Implement M2-02 live leaderboard using existing realtime mechanisms after Contest contracts stabilize; verify reconnect/replay and no freeze, and integrate usable frontend with Codex3.
- [x] 4.2 Coordinate the specified Codeforces-style rating algorithm/eligibility contract, then implement M2-03 deterministic computation and contest-level at-most-once rating/history application. Initial rating 1500; preserve separate standings and combined completion facts.
- [x] 4.3 Integrate ratings/history into profiles and contest results, and verify replay/concurrent completion and the full rated-contest journey without introducing new infrastructure.

## 5. Integrated local release

- [x] 5.1 Exercise Admin publication and two authenticated learners through Envoy, real PostgreSQL, Kafka, Judge and the website. Verify wrong and accepted verdicts, final standings, rating changes, profile history, late admission denial and explicit Problem publication followed by practice.
- [x] 5.2 Verify one shared Worker budget with weighted dispatch, cancellation and idle borrowing in focused tests.
- [ ] 5.3 Complete managed registration, approved F-22 eligibility and Notification joint delivery verification, independent review, hosted CI and authorized staging acceptance before archival.
- [x] 5.4 Exercise the local starting-soon outbox scan for late registrations and verify broker acknowledgements separately from physical delivery.
- [x] 5.5 Select reminder scheduling independently of delivery in the standard build. Use the shared Kafka mTLS profile for both standings and outbox publication.
