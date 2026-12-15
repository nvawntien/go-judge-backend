# gamification Specification

## Purpose
Show learners how verified practice and Contest participation contribute to XP, levels and consecutive active UTC days while keeping competitive rating separate.

## Requirements

### Requirement: First success awards
Learning SHALL award 10, 20 or 40 XP for an Easy, Medium or Hard problem and 2, 5 or 10 XP for an Easy, Medium or Hard quiz. Each verified learner and item pair earns one award from the earliest success. Level SHALL be one plus the integer quotient of XP divided by 100.

#### Scenario: Contest and practice
- **WHEN** a learner solves the same problem during a contest and in practice
- **THEN** one problem award counts and the XP ledger has no effect on ELO

#### Scenario: Redelivery
- **WHEN** a successful owner event reappears after a restart
- **THEN** an identical receipt has no new effects and contradictory evidence is rejected

### Requirement: UTC activity
Learning SHALL show current and longest consecutive UTC day counts from accepted problems, correct quizzes and contest participation. Yesterday remains current through the following UTC day.

#### Scenario: Repeated success
- **WHEN** the same problem is solved on adjacent UTC dates
- **THEN** both days count and XP is awarded only once

#### Scenario: Empty history
- **WHEN** no verified activity exists
- **THEN** the learner has zero XP, level one and zero current and longest streaks

### Requirement: Private progress summary
The server SHALL return only the authenticated learner's aggregate XP, level and streaks through the personal profile API. It SHALL prevent response caching.

#### Scenario: No delegated lookup
- **WHEN** an authenticated account supplies another learner's identity in the query
- **THEN** no aggregate for that other learner is disclosed

### Requirement: Managed activity cutover
The managed v7 release SHALL retain six owners and twenty images and select Problem 13 and Learning 3 only from verified Premium storage with current Practice History. The deployment SHALL require a fenced drain and owner classifications before enabling activity recovery.

#### Scenario: Scoped upgrade
- **WHEN** S2 upgrades a compatible v6 release
- **THEN** migration preserves existing Contest, Submission, Notification and Auth schemas and historical receipts
- **AND** only Learning can record awards and only on authenticated history

#### Scenario: Incompatible owner
- **WHEN** a selected release lacks the required Problem, Submission or Learning history
- **THEN** migration refuses the cutover before changing the ledger
