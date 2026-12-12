## Purpose
Expose current owning Auth eligibility for private UUID-based feature reads without leaking account details or confusing availability with invisibility.

## ADDED Requirements

### Requirement: Current account visibility
The system SHALL return visible only for an existing currently active account that is explicitly not suspended. Roles alone SHALL NOT exclude accounts. Missing,inactive and suspended accounts SHALL return the same invisible outcome.

#### Scenario: Account eligible
- **WHEN** a canonical account identifier resolves to an active non-suspended account
- **THEN** visibility is true regardless of its supported role

#### Scenario: Account ineligible or absent
- **WHEN** an account is missing,inactive or suspended
- **THEN** visibility is false without private account details

### Requirement: Bounded private current lookup
The system SHALL accept only canonical nonzero account identifiers,bound lookup by the earlier caller deadline or two seconds,and distinguish source failure from invisible. Raw diagnostics and account details SHALL NOT cross this visibility port. Current visibility SHALL NOT constitute historical rating eligibility or authentication.

#### Scenario: Source unavailable
- **WHEN** persistence fails
- **THEN** the caller receives sanitized unavailable and no successful visibility result

#### Scenario: Invalid or canceled request
- **WHEN** an identifier is malformed or the caller has canceled
- **THEN** no persistence lookup occurs

#### Scenario: State changes between requests
- **WHEN** an account becomes suspended after a successful visibility read
- **THEN** the next read observes current suspension without using a cached eligible result
