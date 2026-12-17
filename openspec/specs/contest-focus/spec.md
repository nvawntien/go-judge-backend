# contest-focus Specification

## Purpose
Explain tab-switch deterrence and apply an auditable prospective rating policy.

## Requirements

### Requirement: Early warnings
Covered rounds SHALL explain the rule before joining, warn for switches one and two and flag on the third distinct switch. The participant SHALL retain access to the contest.

#### Scenario: Retry
- **WHEN** a registered participant reports the same hidden transition twice during the round
- **THEN** the count advances only once

#### Scenario: Out of window
- **WHEN** an unregistered user reports a transition or the contest window is closed
- **THEN** no new evidence is recorded

### Requirement: Review and rating
Contest SHALL expose flagged participants only for staff review after finalization and exclude them from rating without altering their standings or earlier contests.

#### Scenario: Third switch
- **WHEN** a participant with three distinct accepted reports finishes
- **THEN** their result remains visible but they receive no rating change

#### Scenario: Missing evidence
- **WHEN** the owning evidence cannot be read for a covered contest
- **THEN** rating cannot fall back to unflagged eligibility
