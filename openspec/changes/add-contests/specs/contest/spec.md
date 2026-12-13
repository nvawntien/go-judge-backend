## Purpose

Contest owns the confirmed schedule and registration evidence used to schedule reminders and authorize their delivery attempts.

## ADDED Requirements

### Requirement: Authoritative schedule and registration

Contest SHALL preserve stable contest and registration identities, with one registration per contest and participant. Contest SHALL record genuine schedule transitions as immutable increasing revisions and confirm a schedule only after reconciling authoritative Problem reservation evidence. Reminder eligibility SHALL use the confirmed revision and committed Contest registration.

#### Scenario: Reservation remains uncertain
- **WHEN** confirmation evidence is absent, stale or unresolved
- **THEN** Contest does not confirm the proposed revision from that evidence.

#### Scenario: Confirmed reschedule
- **WHEN** a valid reschedule is confirmed
- **THEN** the new revision becomes current atomically and prior revisions retain their original start times.

### Requirement: One reminder obligation per revision and participant

Contest SHALL use one logical reminder per contest, schedule revision, recipient and 30-minute reminder kind. Normal and eligible catch-up processing SHALL share that identity and preserve one reminder identifier and one fact identifier with all required publications committed atomically.

#### Scenario: Normal and catch-up overlap
- **WHEN** normal processing, late registration or reschedule catch-up attempts to record the same eligible obligation at or after its trigger and before its start
- **THEN** a single obligation and fact survive, with the original trigger, exclusive start deadline and actual occurrence time.

#### Scenario: Expired or obsolete revision
- **WHEN** processing reaches the start instant or finds the target revision obsolete
- **THEN** it creates no new obligation for that revision.

#### Scenario: Publication persistence fails
- **WHEN** any required publication cannot be recorded
- **THEN** the corresponding obligation and fact do not commit.

### Requirement: Immutable reminder attempt decisions

Contest SHALL authenticate the caller, bind the complete attempt identity and serialize decisions with schedule, registration, competing channel attempts and predecessor outcomes. Contest SHALL preserve monotonic decision revisions and distinguish durable deferral from terminal no-grant evidence and unknown results.

#### Scenario: Authorization races with reschedule
- **WHEN** an authorization and the authoritative reschedule race
- **THEN** a reschedule that commits first prevents a new grant for the old revision, and a grant that commits first remains recoverable unchanged with exclusive deadline equal to the earlier of authorization time plus 30 seconds and the revision start.

#### Scenario: Authorization races with sealing
- **WHEN** authorization and explicit no-grant sealing race for the same bound attempt
- **THEN** the committed grant or seal persists without replacement, a definitive denial remains immutable, and observation of missing evidence conveys only uncertainty.

#### Scenario: Deferred recovery and binding conflict
- **WHEN** an unconfirmed schedule, temporary eligibility uncertainty or unresolved predecessor prevents granting
- **THEN** Contest records a nonterminal assessment and allows reevaluation of only the same complete binding, subject to current eligibility, deadline and budgets. A changed binding fails closed.

### Requirement: Independent outcome history

Contest SHALL keep separate in-app and email grant and outcome histories, accept only legal channel evidence for the stored grant and preserve outcome revisions independently of decision revisions.

#### Scenario: Lost outcome response
- **WHEN** the identical legal evidence is reported again
- **THEN** Contest returns the same committed outcome, and a conflicting report leaves the committed state intact.

#### Scenario: Competing attempts or uncertain predecessor
- **WHEN** another attempt holds the slot, its outcome is unknown, or its outcome is channel-incompatible or blocks a retry
- **THEN** Contest issues no replacement grant for that channel, and the other channel retains independent eligibility.

### Requirement: Private and bounded authority

Contest SHALL expose reminder evidence only to the authorized Notification workload and SHALL use bounded error categories and evidence identifiers without contact details or delivery content.

#### Scenario: Invalid caller or evidence
- **WHEN** an unauthorized caller or conflicting binding requests evidence
- **THEN** Contest fails closed without disclosing recipient data or internal diagnostics.


### Requirement: Contest participation admission

Contest SHALL admit only registered participants and selected DSA problems using trusted primary time in the half-open interval from confirmed start through exclusive end. Admission SHALL bind a stable operation identity and the existing numeric Problem/Submission identifiers. Submission SHALL preserve its atomic submission, attempt and outbox path and durable admission association. Practice submissions SHALL remain independent of Contest availability.

#### Scenario: Lost admission response and closure
- **WHEN** the same complete operation binding is retried after its successful admission or after the contest closes
- **THEN** Contest recovers the immutable original evidence; a conflicting binding fails closed and no second logical submission is created.

### Requirement: Deterministic live standings

Contest SHALL rank participants by solved count descending and penalty ascending without a freeze. Equal scores SHALL share competition rank. Each solved problem SHALL contribute elapsed whole minutes at the first accepted submission's trusted admission time and five minutes per preceding Wrong Answer, Time Limit, Memory Limit, Runtime Error or Output Limit submission. Compilation and System errors and unsolved problems SHALL add no penalty. Existing numeric problem/submission IDs SHALL be preserved.

#### Scenario: Ties and order-independent replay
- **WHEN** participants have equal solved counts and total penalties or authoritative submissions arrive out of order
- **THEN** tied participants share rank, subsequent ranks skip tied places, and replaying the same current submission states produces the same standings.

### Requirement: Attempt-aware reconciled completion

Contest SHALL replace a submission's projection only with applicable authoritative attempt state. Duplicate or stale evidence SHALL NOT add solves or penalties. Conflicting same-revision evidence SHALL fail closed. Standings finalization SHALL wait for authoritative reconciliation of all admitted operations, commits and applicable attempts; Notification and rating availability SHALL NOT prevent independently completed Contest functionality.

#### Scenario: Late verdict or unresolved commit
- **WHEN** an admitted submission receives its verdict after closure or its commit remains unresolved
- **THEN** the late verdict remains eligible for projection and unresolved work keeps finalization pending; closure alone does not emit standings or rating completion.

### Requirement: Immutable owning finalization snapshot

Contest SHALL durably close admission before requesting one Submission-owned coherent, immutable, durable snapshot of the complete admitted set at one authoritative cutoff. Every admitted operation SHALL be authoritatively committed with its applicable terminal attempt revision or aborted; uncertainty SHALL keep finalization pending. Independent reconciliation batches SHALL NOT constitute a finalization snapshot. Retries SHALL recover the same snapshot identity and content. Contest SHALL persist its final standings revision against that exact snapshot.

#### Scenario: Rejudge after the authoritative cutoff
- **WHEN** a newer applicable attempt arrives after the owning cutoff, including before Contest commits its final standings
- **THEN** Contest finalizes the exact owning snapshot and retains the later fact as durable pending correction work referencing the finalized standings and rating inputs/revisions, without automatically reopening standings or recomputing ELO.

#### Scenario: Retry or uncertain operation
- **WHEN** a finalization response is lost or any admitted operation remains uncertain
- **THEN** retry recovers the same snapshot once ready; an uncertain operation prevents finalization and ordinary independent batches do not authorize it.

### Requirement: Explicit post-cutoff corrections

Later rejudges or eligibility changes SHALL create durable, explicit pending correction work referencing affected finalized standings/rating revisions. Administrators SHALL be able to identify pending work. Late contradictory facts SHALL NOT be silently discarded. Normal ELO effects SHALL apply at most once per contest. Correction approval and execution UI SHALL be deferred until the essential Contest journey is complete. This flow SHALL reuse existing mechanisms without fencing all Submission/rejudge writers, distributed locks, cross-service transactions or another event pipeline.

#### Scenario: Duplicate normal rating or later eligibility change
- **WHEN** normal rating is retried or eligibility changes after finalization
- **THEN** normal rating effects are not repeated and the eligibility change remains explicit pending correction work rather than automatically changing finalized standings or ratings.

### Requirement: Complete Contest user journey

Contest SHALL support authorized contest management, confirmed DSA selection and scheduling, list/detail, registration, participation and results through the existing service boundaries. The frontend SHALL present actual service state and pending completion without representing disabled integrations as complete.

#### Scenario: Notification dependency unavailable
- **WHEN** Contest management and participation dependencies are ready but reminder delivery is not
- **THEN** independent Contest functionality remains usable and reminder execution remains disabled.

### Requirement: Registered read-only statement access from contest start

Registered participants SHALL receive read-only access to the selected confirmed Contest problem statements from starts_at inclusive, including after ends_at, subject on every read to current authentication, account eligibility and owning Problem restrictions. No automatic post-contest statement expiry SHALL be required for this release. Unregistered users SHALL NOT receive reserved statements. Statement access SHALL NOT depend on standings finalization or rating completion. This permission SHALL NOT automatically publish or unhide problems, expose official testcases or reference solutions, or authorize practice submissions against hidden Contest problems.

#### Scenario: Statement access at the start and after the end
- **WHEN** a currently authenticated eligible registered participant requests a selected statement at starts_at or after ends_at
- **THEN** read-only access remains allowed by the Contest boundary, with current account and owning Problem restrictions checked separately on every read.

#### Scenario: Early, unregistered or unselected access
- **WHEN** access is before starts_at, the user is unregistered or the problem is not selected in the current confirmed schedule
- **THEN** Contest denies statement authority, regardless of supplied staff role or pending schedule selections.

#### Scenario: Read-only access does not extend submission admission
- **WHEN** a registered participant reads a statement after ends_at
- **THEN** new Contest submissions remain denied by the exclusive-end rule while previously admitted operations may recover or complete their original binding; hidden-problem practice is not authorized by statement access.
