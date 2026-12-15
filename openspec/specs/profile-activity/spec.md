# profile-activity Specification

## Purpose
Show learners their verified practice and contest activity without exposing restricted content.

## Requirements

### Requirement: Own activity breakdown
Learning SHALL show the authenticated actor's first problem awards by difficulty and distinct successful problems, correct quizzes and judged contests per UTC day for the last 365 days.

#### Scenario: Repeated solves
- **WHEN** a learner solves a problem twice today and once yesterday
- **THEN** difficulty counts the problem once and both UTC days count it once

### Requirement: Visible solved tags
The profile SHALL rank active tags by distinct visible problems solved, descending with slug ties.

#### Scenario: Private content
- **WHEN** a learner no longer has full access to a solved problem
- **THEN** it contributes no tag information

#### Scenario: Catalog failure
- **WHEN** catalog coverage cannot be confirmed
- **THEN** the profile shows an unavailable state instead of fabricated zero counts
