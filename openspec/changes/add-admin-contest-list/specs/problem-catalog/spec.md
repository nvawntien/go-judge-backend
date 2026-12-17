## ADDED Requirements

### Requirement: Population-matched solved-progress summary in Problem catalog
When displaying a signed-in learner's solved-progress summary on `/problems`, the website SHALL match numerator and denominator populations: single-page unfiltered views with complete submission-history coverage SHALL intersect `solvedIds` with the loaded catalog problem IDs to report exact catalog solved count and percentage; filtered or multi-page views SHALL report solved count on the current loaded page against the current page item count without fabricating an overall mastery percentage; and histories flagged as `truncated` by the 1,000-submission cap SHALL qualify the count (`N+ solved`) and omit percentage claims.

#### Scenario: Learner applies search or tag filters on Problem catalog
- **WHEN** a signed-in learner with 50 total solved problems filters `/problems` down to 2 matching rows
- **THEN** the progress summary reports only the matching rows solved on the current page out of 2 rather than dividing 50 by 2

#### Scenario: Learner submission history exceeds retrieval cap
- **WHEN** a signed-in learner's progress snapshot reports `truncated: true`
- **THEN** `/problems` displays the qualified `N+ solved` count and suppresses percentage completion claims
