## Purpose
Inform the recipient of Premium state changes without disclosing billing information.

## ADDED Requirements

### Requirement: Current term
Auth SHALL record each committed grant or checkout once and replace the reminder schedule for the previous term on renewal.

#### Scenario: Retry
- **WHEN** a checkout request is replayed
- **THEN** the current term and all event identities remain unchanged

### Requirement: Expiry window
A current term SHALL become eligible for one reminder exactly 72 hours before expiry, remain eligible until the exclusive expiry instant and produce at most one expiry notice when it ends naturally.

#### Scenario: Catch up
- **WHEN** the scheduler resumes during the eligible window
- **THEN** it can issue the reminder once for that term

#### Scenario: Invalidated term
- **WHEN** the member renews or an administrator revokes access before the reminder takes effect
- **THEN** the old reminder is suppressed

#### Scenario: Late recovery
- **WHEN** recovery begins at or after expiry
- **THEN** the reminder is ineligible and an expiry notice is evaluated only for the current naturally expired term

### Requirement: Recipient protection
Notification SHALL honor preferences, bind effects to the recipient and deduplicate by term, kind and channel.

#### Scenario: Duplicate event
- **WHEN** a granted, reminder or expiry fact is redelivered
- **THEN** no duplicate Inbox or Email effect is produced
