# problem-leaderboard Specification

## Purpose
Compare measured accepted practice solutions within one language and problem.

## Requirements

### Requirement: Verified performance rankings
Submission SHALL publish up to twenty measured current accepted practice results within one language, track, testcase version, count and dataset digest to callers with full access. Only Auth-confirmed public usernames may appear. Each solver contributes one result selected by runtime by default or memory when requested, then the other metric and ascending submission ID.

#### Scenario: Different conditions
- **WHEN** a user inspects a measured acceptance on an older dataset
- **THEN** only other solvers in its exact dataset and language count toward the comparison

#### Scenario: Multiple solutions
- **WHEN** a solver has a faster result and another result using less memory
- **THEN** the default board displays the faster result and memory order displays the lower-memory result

#### Scenario: Private or unavailable data
- **WHEN** a caller lacks content access or requests another learner's comparison
- **THEN** no performance data is returned

### Requirement: Personal percentiles
The website SHALL show runtime and memory percentages strictly beaten among other ranked learners after acceptance.

#### Scenario: First solver
- **WHEN** no other learner has a measured accepted solution
- **THEN** the interface shows no comparison and never invents a percentile
