# global-leaderboard Specification

## Purpose
Help learners compare public Contest ratings, XP and unique solves independently and find their own rank.

## Requirements

### Requirement: Public global rankings
The website SHALL offer paged public rankings by applied Contest ELO, accumulated XP and distinct solved problems, with links to current visible profiles. The ranked set excludes suspended or inactive accounts. Scores SHALL remain separate.

#### Scenario: Equal scores
- **WHEN** two eligible learners have the same score
- **THEN** both receive the same rank, ordered by username, and the next place skips the occupied positions

#### Scenario: Personal rank outside the page
- **WHEN** an authenticated ranked learner opens a different page
- **THEN** their own place and score remain available without exposing another private identity

#### Scenario: Empty activity
- **WHEN** there are no eligible accounts for a metric
- **THEN** the page returns an empty list with no artificial rank
