# contest-administration Specification

## Purpose
Allow authorized administrators to create, inspect and schedule Contest drafts.

## Requirements

### Requirement: Administrator draft creation and discovery
The website SHALL provide administrators a discoverable path to create a Contest draft with four distinct DSA problem identities and a proposed start time, then reopen the owning private draft. It SHALL preserve exact resource identities and keep private draft information unavailable to other roles.

#### Scenario: Create and open a draft
- **WHEN** an administrator selects four problems and creates a valid draft
- **THEN** the website sends the owning creation request and opens only the confirmed draft identity

#### Scenario: Uncertain creation retry
- **WHEN** a creation response fails or is unavailable
- **THEN** retry preserves the original caller identity and payload, with no automatic second draft or invented success

### Requirement: Authoritative draft management and scheduling
The website SHALL let administrators update a title and request scheduling against the exact observed revision. Pending, conflict and unavailable outcomes SHALL remain distinguishable from confirmed scheduling, and only confirmed public states SHALL offer public Contest navigation.

#### Scenario: Edit and schedule
- **WHEN** the owning service accepts an update and confirms scheduling
- **THEN** the website displays the returned revision/state and makes the confirmed public Contest discoverable

#### Scenario: Missing reservation authority or stale revision
- **WHEN** scheduling is unavailable or a management request conflicts
- **THEN** the website retains safe draft context and offers recovery without fabricating a confirmed round

### Requirement: Private administration request isolation
The website SHALL not dispatch administration operations for non-admin roles and SHALL discard obsolete account and route results. Private detail validation SHALL not weaken public draft or future-problem containment.

#### Scenario: Role or account changes during work
- **WHEN** an administrator account or route is retired during a request
- **THEN** old draft details, search results and mutation completions cannot populate the replacement view
