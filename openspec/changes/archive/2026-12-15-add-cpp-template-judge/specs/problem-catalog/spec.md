## ADDED Requirements

### Requirement: Staff-owned component templates

Only moderators and admins SHALL create a C++ queue template with a starter and include policy. Problem SHALL retain the selected mode and expose the starter only through authorized reads. A missing mode SHALL mean standard.

#### Scenario: Unauthorized direct creation

- **WHEN** an ordinary contributor supplies a template in a create request
- **THEN** Problem rejects it without creating or publishing a template

#### Scenario: Authorized learner

- **WHEN** an entitled learner opens a visible queue template
- **THEN** the editor offers the starter, allowed language and include rule without the driver

#### Scenario: Protected exercise

- **WHEN** a learner lacks access to a paid exercise
- **THEN** the learner receives no starter or protected statement

#### Scenario: Full-program workflows

- **WHEN** a component is selected for a Contest reservation or whole-program interview reference review
- **THEN** Problem rejects it before changing ownership or dispatching a reference job
