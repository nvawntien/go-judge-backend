## ADDED Requirements

### Requirement: Coherent statistics observation
The system SHALL derive every aggregate in a successful profile-statistics response from one consistent owning observation. Concurrent accepted-status changes or new submissions SHALL NOT mix different observations within that response. Existing account eligibility, aggregate definitions, ordering, UTC activity window and privacy rules SHALL remain unchanged. If the observation cannot complete or is canceled, the system SHALL return an error without partial aggregates.

#### Scenario: Rejudge commits between aggregate reads
- **WHEN** a rejudge changes a current Accepted submission after the statistics observation begins
- **THEN** the response retains mutually consistent accepted, solved and verdict counts from that observation and a subsequent request observes the change

#### Scenario: Submission commits between aggregate reads
- **WHEN** a new submission commits after the statistics observation begins
- **THEN** totals, attempted counts, language distribution and activity consistently exclude it and a subsequent request includes it

#### Scenario: Observation fails
- **WHEN** beginning, querying or completing the observation fails, the request is canceled, or an enclosing observation cannot provide the required consistency
- **THEN** no aggregate response is returned

#### Scenario: Empty account
- **WHEN** an eligible account has no submissions
- **THEN** the consistent response retains existing zero totals and empty distributions and activity
