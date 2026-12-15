# elo-rating Specification

## Purpose
Compute Contest ELO from frozen, authoritative eligibility and finalized standings, preserving immutable history and explicit corrections.

## Requirements

### Requirement: Frozen authoritative rating eligibility

Contest SHALL include participants with at least one authoritatively admitted and committed Contest submission, regardless of solved count or terminal verdict. It SHALL exclude zero-submission registrants, authors/creators and schedulers of that contest, participants flagged under F-22 when that capability is available, disqualified participants, and accounts inactive or suspended at the authoritative eligibility cutoff. Admin and Moderator roles alone SHALL NOT exclude participants. Run Code, practice, rejected admissions and aborted operations SHALL NOT qualify. Eligibility SHALL be frozen from authoritative owning evidence associated with the finalized cutoff; unknown eligibility SHALL keep rating pending rather than implying eligibility or exclusion. No new anti-cheat or disqualification subsystem SHALL be introduced.

#### Scenario: Staff and zero solves
- **WHEN** an active eligible staff participant has a committed Contest submission and zero solves, without involvement in authoring or scheduling
- **THEN** the participant is rated; a zero-submission registrant is excluded.

#### Scenario: Uncertain owning evidence
- **WHEN** account, disqualification or available flag evidence is unknown or does not bind to the finalized cutoff
- **THEN** normal rating stays pending and no participant is silently assumed eligible or excluded.

### Requirement: Exact cf-classic-v1 computation

Contest SHALL use algorithm version cf-classic-v1 and initial rating 1500 for users without rating history. It SHALL filter the eligible pool before every rank, seed and correction calculation and recompute shared competition ranks using solved descending and penalty ascending without mutating public standings. For participant i it SHALL define S_i(x) as 1 plus the sum over eligible opponents j other than i of 1/(1+10^((x-oldRating_j)/400)). Expected rank SHALL be S_i(oldRating_i); target rank SHALL be sqrt(expected rank times actual eligible rank).

#### Scenario: Integer need-rating search and raw delta
- **WHEN** calculating a participant in a pool of at least two
- **THEN** use integer binary search left=1,right=8000; while right-left exceeds 1, set mid to the integer midpoint, set right=mid if S_i(mid) is less than target rank and left=mid otherwise; return left as needRating and compute raw delta by truncating (needRating-oldRating)/2 toward zero.

### Requirement: Exact pool corrections and arithmetic

For a pool of N at least two, Contest SHALL add truncTowardZero(-sum(rawDelta)/N)-1 to every raw delta. It SHALL select K=min(N,4*round(sqrt(N))) participants by old rating descending and canonical user UUID ascending for ties, then add clamp(truncTowardZero(-sum(correctedDeltaOfTopK)/K),-10,0) to every delta. New rating SHALL equal old rating plus final corrected delta. Integer division SHALL truncate toward zero. Probability and geometric mean SHALL use float64 with deterministic opponent iteration order. No additional floors, caps, provisional bonuses or configurable algorithm modes SHALL be added.

#### Scenario: Ties and excluded users
- **WHEN** tied participants and excluded participants occur in the public standings
- **THEN** rating uses shared competition ranks in the filtered pool and deterministic corrections, preserving public standings.

### Requirement: Empty and singleton pools

For N=0 Contest SHALL complete a durable no-op rating application without user history rows. For N=1 it SHALL record one eligible result with zero delta. Neither case SHALL run pool corrections.

#### Scenario: No eligible users or one eligible user
- **WHEN** authoritative eligibility yields an empty or singleton pool
- **THEN** complete one durable application with respectively no history or one zero-delta history row.

### Requirement: Atomic once-per-contest rating and immutable history

Contest SHALL be the sole authoritative owner of ratings and history. It SHALL persist immutable finalized standings identity, eligibility snapshot, rating pool, old ratings, algorithm version and resulting deltas. Overlapping applications SHALL serialize using existing owning mechanisms so concurrent contests cannot lose updates. Current ratings, immutable per-user history, completion marker and required existing Outbox publication SHALL commit atomically. Normal application SHALL occur at most once per contest with per-user history uniqueness; changed job identifiers, retries, crashes or recomputation SHALL NOT authorize another normal application. Combined contest completion SHALL NOT be emitted until standings and ratings are durable.

#### Scenario: Duplicate execution or lost commit response
- **WHEN** workers race or a committed application response is lost
- **THEN** recovery returns the same immutable application and does not repeat rating/history/publication effects.

#### Scenario: Overlapping contests or publication failure
- **WHEN** overlapping contests apply ratings concurrently or required publication fails
- **THEN** updates serialize without loss and a failed transaction leaves no partial rating, history or completion effect.

### Requirement: Explicit corrections preserve normal results

Later rejudges or eligibility changes SHALL create durable pending correction work referencing affected finalized standings and rating revisions. They SHALL NOT automatically reopen standings or recompute ratings. Pending work SHALL remain identifiable for administrators; correction approval and execution UI SHALL remain deferred until the essential Contest journey completes.

#### Scenario: Post-cutoff change
- **WHEN** eligibility or judging changes after the frozen cutoff
- **THEN** retain correction work and preserve immutable normal rating/history and standings.

### Requirement: Fair bounded pending rating traversal

The existing lifecycle processing SHALL traverse pending finalized contests in stable finalized-time and canonical contest-identity order using a bounded keyset cursor. Every attempted contest SHALL advance traversal even when eligibility is unavailable. Reaching the end SHALL reset traversal so unresolved contests are retried in subsequent sweeps. Unavailable contests SHALL remain pending, never silently applied, excluded or permanently failed. Processing SHALL honor cancellation and bounded work without additional durable queue or scheduler infrastructure. Concurrent runtimes and restarts SHALL preserve transactional idempotency.

#### Scenario: An unavailable first batch does not starve later contests
- **WHEN** at least25contests are pending and the earliest20cannot establish eligibility while the remaining five can
- **THEN** all five later contests receive an application attempt within a bounded sweep, and the earlier contests are retried and apply after their evidence becomes available.

#### Scenario: Empty results, ties and restart
- **WHEN** traversal reaches the end, no contests remain, multiple contests share a finalized time or a runtime restarts
- **THEN** reset safely at the end, order ties by canonical identity without skipping candidates, and preserve one normal application/history/completion per contest.

### Requirement: Explicit unsupported disqualification evidence for new contests

For new contests created under this release policy, Contest MAY freeze an authoritative empty disqualification set only when the owning capability source explicitly establishes that disqualification is not implemented. Immutable eligibility evidence SHALL record this explicit capability state and release policy, bound to exact Contest identity, rating input, Submission snapshot, cutoff and complete canonical candidate set. Retries SHALL preserve identical evidence identity and content. This policy SHALL NOT be backfilled or applied retroactively to historical contests. Missing data SHALL NOT silently mean Disqualified=false. Historical Auth eligibility, creator/scheduler exclusions and applicable F22 rules SHALL remain mandatory. No new disqualification or anti-cheat subsystem SHALL be introduced.

#### Scenario: Intentionally unsupported capability on a new contest
- **WHEN** a newly created contest carries the explicit release-policy declaration and owning evidence confirms capability unavailability at the requested cutoff
- **THEN** freeze the explicitly empty set with stable identity and scope; it does not replace historical account or applicable flag evidence.

#### Scenario: Historical contest or failed future lookup
- **WHEN** the release declaration is missing, capability state is unknown, a lookup fails or a disqualification capability has been introduced without complete owning evidence
- **THEN** keep rating pending rather than inferring an empty set, including when a release declaration exists.

### Requirement: Composite historical eligibility completeness
The existing eligibility port SHALL compose historical Auth account evidence,
Contest-owned disqualification evidence and explicit owning F22 evidence. Each
component SHALL bind the exact finalized request and complete participant set.
Account-only completeness SHALL NOT be treated as full eligibility completeness.
Capability declarations SHALL have authoritative cutoff coverage and immutable
recovery identities. Unknown, failed, uncovered or malformed evidence SHALL keep
rating pending. The composite SHALL retain source provenance with immutable normal
application without introducing a new account/disqualification/anti-cheat authority.

#### Scenario: Account evidence alone is insufficient
- **WHEN** historical accounts are complete but capability or flagged evidence is missing
- **THEN** normal rating remains pending without guessing eligibility

#### Scenario: Explicit unsupported capability has bounded coverage
- **WHEN** an owning declaration explicitly marks a capability not implemented
- **THEN** the empty-set policy applies only within its proven cutoff coverage and matching frozen scope
- **AND** a failed lookup or introduced capability never falls back to that declaration

### Requirement: Standard rating release binding
The standard runtime SHALL compose historical Auth evidence with the approved disciplinary policy and the F-22 policy bound to the contest at creation. The previously approved deferred F-22 declaration SHALL remain valid only for contests created under that declaration and within its immutable cutoff coverage. A contest created with tab-switch deterrence SHALL use the owning switch evidence and SHALL NOT fall back to the deferred declaration.

#### Scenario: Policy changed after creation
- **WHEN** either policy or coverage differs from the creation binding or the binding is absent
- **THEN** a nonempty application remains pending without changing standings, history or completion publications

#### Scenario: Prospective tab-switch coverage
- **WHEN** a covered participant records a third distinct qualifying switch and subsequently solves a problem
- **THEN** their solve remains in the standings and the participant is ineligible for a rating change
- **AND** historical rating applications and the separate disciplinary policy remain unchanged
