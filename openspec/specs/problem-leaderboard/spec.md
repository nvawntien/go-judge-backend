# problem-leaderboard Specification

## Purpose
Compare measured accepted practice solutions within one language and problem.

## Requirements

### Requirement: Verified performance rankings
Submission SHALL publish a language-specific top twenty of measured, currently accepted practice solutions to callers with full access. It SHALL expose only usernames confirmed public by Auth.

#### Scenario: Multiple solutions
- **WHEN** a learner solves a problem repeatedly in two languages
- **THEN** each ranking contains only their fastest qualifying solution in its own language

#### Scenario: Private or unavailable data
- **WHEN** a caller lacks content access or requests another learner's comparison
- **THEN** no performance data is returned

### Requirement: Personal percentiles
The website SHALL show runtime and memory percentages strictly beaten among other ranked learners after acceptance.

#### Scenario: First solver
- **WHEN** no other learner has a measured accepted solution
- **THEN** the interface shows no comparison and never invents a percentile
