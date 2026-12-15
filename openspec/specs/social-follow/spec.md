# social-follow Specification

## Purpose
Connect learners through public profiles and notify each recipient once when an active account follows them.

## Requirements

### Requirement: Directed connections
Auth SHALL permit signed-in active users to follow and unfollow other active users without approval or a reciprocal edge.

#### Scenario: Concurrent retries
- **WHEN** the same actor concurrently follows a public user
- **THEN** exactly one relationship and one durable event commit together

#### Scenario: Removal
- **WHEN** the actor unfollows twice
- **THEN** both calls leave the edge absent and neither notifies the target

#### Scenario: Invalid accounts
- **WHEN** a viewer attempts to follow self or a suspended account
- **THEN** Auth rejects the operation without a relationship or event

### Requirement: Profile connections
Public profiles SHALL expose paged lists of visible followers and followed accounts by public handle only.

#### Scenario: Hidden user
- **WHEN** a previously visible member is suspended
- **THEN** the account is excluded from both directions of public discovery

### Requirement: Follow notifications
Notification SHALL materialize each eligible new follower event once through the existing Inbox.

#### Scenario: Duplicate event
- **WHEN** an accepted follow event is delivered again
- **THEN** the recipient has at most one Inbox item for the edge creation
