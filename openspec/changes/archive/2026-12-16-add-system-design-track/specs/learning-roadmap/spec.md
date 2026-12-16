## MODIFIED Requirements

### Requirement: Flat validated roadmap graph
Roadmap and node identifiers SHALL match `^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`: case-sensitive ASCII, 1–64 characters, beginning with an alphanumeric character. Invalid identifiers SHALL be rejected before any authoring write. A roadmap SHALL contain uniquely identified nodes in stable author-defined order, with zero or more prerequisites on the same roadmap and no subroadmaps. Missing, self, duplicate or cyclic dependencies SHALL be rejected. Each node SHALL have Reading, Practice and Resources sections; practice SHALL reference problem or quiz items on coding tracks and approved designs or Premium quizzes on the System Design track and resources SHALL be external HTTP(S) links only. Duplicate practice references within a node SHALL be rejected; reuse across nodes SHALL be allowed.

#### Scenario: Invalid definition
- **WHEN** a definition contains duplicate nodes, a missing/self/cyclic prerequisite, an unsupported item kind or a non-external resource
- **THEN** authoring fails without persisting any change

#### Scenario: Mixed reusable practice
- **WHEN** two nodes reference the same problem and one also references a quiz with the same identifier
- **THEN** the definition is accepted and the problem and quiz remain distinct practice items

#### Scenario: Design practice
- **WHEN** a learner finishes the reading and receives a human grade for its only design task
- **THEN** the skill completes without a code submission
