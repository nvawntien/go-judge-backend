# system-design-review Specification

## Purpose
Enable Premium learners to practice system design with private diagrams and receive feedback and XP from independent human reviewers. Require staff review before publishing contributed challenges.

## Requirements

### Requirement: Premium design challenges
The platform SHALL accept bounded connected diagrams with explanations only from entitled learners and keep submissions private to their owner and grading staff.

#### Scenario: Expired user
- **WHEN** membership has expired
- **THEN** no prompt, answer, private diagram or grade can be read or submitted

#### Scenario: Invalid diagram
- **WHEN** an answer contains dangling connections or disconnected components
- **THEN** no answer is stored

### Requirement: Reviewed publication
Eligible Premium contributors SHALL propose design problems with a reference solution and rubric. Independent staff SHALL finalize the rubric before publication.

#### Scenario: Awaiting review
- **WHEN** a contribution is pending
- **THEN** the public catalog excludes it and learners cannot see its reference answer

### Requirement: Grading
An independent moderator SHALL grade once with criterion scores and feedback. The learner SHALL receive the verdict in app and earn XP equal to the score.

#### Scenario: Concurrent retries
- **WHEN** a review is replayed
- **THEN** the original result remains authoritative and XP and grade alerts cannot duplicate
