# account-state-history Specification

## Purpose
Provide truthful historical owning account-state observations and recoverable exact-request account evidence for frozen Contest rating eligibility.

## Requirements

### Requirement: Observed lifecycle history
The system SHALL record authoritative account activation,suspension,unsuspension,deactivation and deletion observations atomically with actual owning state changes,using database time and deterministic per-account revisions. Existing accounts SHALL receive an explicit observed baseline at actual enrollment only. Earlier cutoffs SHALL remain unknown.

#### Scenario: State changes after cutoff
- **WHEN** an account is active at a covered cutoff and suspended afterward
- **THEN** cutoff evidence remains active and unsuspended

#### Scenario: Suspension or activation around cutoff
- **WHEN** suspension precedes cutoff or activation follows cutoff
- **THEN** the selected cutoff state reflects the earlier authoritative observation

#### Scenario: Cutoff outside coverage
- **WHEN** a requested cutoff precedes observed enrollment
- **THEN** account history is unknown and is not reconstructed from current state

### Requirement: Exact immutable account evidence
The system SHALL resolve the full canonical participant set in one coherent owning observation bound to Contest,RatingInput,Submission snapshot and exact cutoff. It SHALL persist immutable recoverable account evidence; same identity with changed binding or participants SHALL conflict.

#### Scenario: Retry after later changes
- **WHEN** a completed account request is retried after subsequent account changes
- **THEN** its original evidence identity and content are returned

#### Scenario: Concurrent state change and cutoff ties
- **WHEN** state changes concurrently with snapshot resolution or facts share cutoff timestamps
- **THEN** one coherent observation with deterministic revision ordering is retained,never a mixture of independent observations

#### Scenario: Changed participants
- **WHEN** a persisted request identity is reused with another complete participant set or binding
- **THEN** it conflicts without replacing original evidence

### Requirement: Account evidence scope and privacy
The system SHALL keep account history private and distinguish unknown or unavailable from known ineligible. It SHALL NOT infer full rating eligibility,disqualification or flag-capability evidence from account-only state,roles or lookup failures.

#### Scenario: Missing external evidence
- **WHEN** authoritative disqualification or applicable flag capability evidence is unavailable
- **THEN** account evidence does not claim full rating completion

#### Scenario: Source failure
- **WHEN** account persistence fails or reaches its deadline
- **THEN** the result is sanitized unavailable without email or private diagnostics
