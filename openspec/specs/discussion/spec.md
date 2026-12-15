# discussion Specification

## Purpose
Provide moderated knowledge sharing with entitlement checks, public teasers and preference-aware community notifications.

## Requirements

### Requirement: Moderated publication
Discussion SHALL accept signed-in submissions, permit independent staff claim and decision and expose only approved visible posts to readers. The author SHALL have a private history with current status and feedback.

#### Scenario: Feedback
- **WHEN** the claimant requests changes
- **THEN** the author may submit a new revision and readers see neither version until approval

#### Scenario: Publication
- **WHEN** a post is approved
- **THEN** readers can find it by search and tag, sort by latest or popularity, and navigate to its public author profile, but the author cannot edit it

### Requirement: Premium tags
Discussion SHALL enforce entitlement for premium topics including interview and company tags. A public teaser SHALL contain no text extracted from protected content.

#### Scenario: Entitlement expiry
- **WHEN** a reader without active entitlement searches for a word found only in a premium body
- **THEN** that word yields no match and the reader cannot read the body, comments or interact

### Requirement: Public interaction
Readers with full access SHALL be able to like, unlike, comment and reply once deep. Moderators SHALL be able to remove reported comments.

#### Scenario: Reply nesting
- **WHEN** a reader replies to a reply
- **THEN** no second level of replies is created

### Requirement: Social notification delivery
Eligible followers and recipients SHALL receive preference-aware notifications for approved posts, decisions, likes and responses.

#### Scenario: Duplicate event
- **WHEN** a notification event is consumed again
- **THEN** no duplicate Inbox item is produced
