# beyond-practice Specification

## Purpose
Provide practical systems interview learning through the existing Premium track.

## Requirements

### Requirement: Systems learning paths
The website SHALL offer Operating Systems, Networking, Computer Architecture and Low-Level Design through published Beyond LeetCode roadmaps. Each topic SHALL include a reading, a quiz and a coding exercise with verified owner references.

#### Scenario: Finish a topic
- **WHEN** an entitled learner completes the reading, answers correctly and earns an accepted verdict on the linked exercise
- **THEN** Learning records completion once and restores it on the next login

#### Scenario: Protected material
- **WHEN** an unauthenticated or free learner opens a topic or requests its private content directly
- **THEN** only approved teasers are available and protected exercises cannot be run or submitted

### Requirement: Reviewed interview material
The system SHALL preserve company tags for interview exercises and require eligible-user submissions to complete the established moderation lifecycle before publication.

#### Scenario: Pending interview submission
- **WHEN** a qualified contributor submits a tagged exercise
- **THEN** it remains unavailable to learners until staff approval and its original track remains immutable

#### Scenario: Filter attributed company exercises
- **WHEN** staff define a company label with a public attribution and attach it to a problem
- **THEN** the existing Problem catalog can filter by its stable tag slug and shows the company label on visible exercises
- **AND** the tag cannot grant access to the statement or change the publication state

#### Scenario: Protect attribution
- **WHEN** a staff member attempts to erase a company attribution or repurpose a company identity through a tag edit
- **THEN** the write is refused and previously tagged exercises retain their classification

### Requirement: Reproducible content imports
The importer SHALL bind external content to a pinned revision, attribution and verified files. It SHALL exclude interactive, special-checker and ambiguous-output tasks from standard judging.

#### Scenario: Reject incompatible data
- **WHEN** a source lacks complete input and output pairs, fails digest verification or requires an unsupported checker
- **THEN** the affected material cannot be published

#### Scenario: Verify practice before release
- **WHEN** staff selects a validated pilot for acceptance
- **THEN** each reference solution must earn a real accepted Judge verdict before acceptance
- **AND** production packages remain separate from synthetic data

### Requirement: Frozen reference execution
Problem SHALL require trusted, complete Judge evidence for the admitted reference solution and testcase dataset before a coding submission enters Pending.

#### Scenario: Partial or stale acceptance
- **WHEN** a reference result is missing a case or belongs to an old attempt, revision or dataset
- **THEN** the review stays outside Pending and no failure is attributed to the contributor

#### Scenario: Verified reference
- **WHEN** every testcase is accepted in the bound reference execution
- **THEN** that result qualifies for the owning precheck transaction without exposing source, input or output

#### Scenario: Interrupted reference execution
- **WHEN** execution or its completion response becomes uncertain
- **THEN** the original attempt must not execute again
- **AND** only a matching durable completion permits recovery, with no practice credit or delivery of hidden inputs

### Requirement: Publication of approved interview exercises
Problem SHALL publish an admitted coding draft only through the assigned staff review decision with an exact successful reference receipt. The approved statement, metadata, tags and testcase object must match the frozen draft and remain separate from reserved contest content.

#### Scenario: Editor changes inputs during review
- **WHEN** any public exercise field, active tag set or testcase package changes after submission
- **THEN** approval fails atomically without publishing a decision, releasing the reservation or exposing the changed exercise

#### Scenario: Paid interview exercise
- **WHEN** a moderator approves a Beyond exercise with a valid reference receipt
- **THEN** only the approved revision becomes visible through the existing track access checks
- **AND** the reference solution and hidden testcase material remain private

#### Scenario: Submit an interview exercise
- **WHEN** an eligible authenticated author submits a hidden company-tagged exercise and reference program
- **THEN** the owner records one frozen review with its own attempt and returns only its identifier
- **AND** retries with the same command and payload recover the review without another execution
- **AND** another author, a reused command with changed source or a stale snapshot cannot create a review

#### Scenario: Staff interview queue
- **WHEN** a moderator lists coding reviews
- **THEN** only other authors' current, passed, pending or claimed reviews are returned
- **AND** the staff view excludes reference source, object keys, private account details and official testcases
