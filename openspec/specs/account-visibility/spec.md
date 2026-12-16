# account-visibility Specification

## Purpose
Expose current owning Auth eligibility for private UUID-based feature reads without leaking account details or confusing availability with invisibility.

## Requirements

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

### Requirement: Bound review-admission current account observation
The system SHALL implement the existing private review-admission account authority semantics with canonical nonzero RequestID,AuthorID,ReviewID,RevisionID and fixed purpose review-admission-v1. It SHALL return the exact request binding,current owning eligibility,and an authoritative database observation timestamp from one primary read. Missing,inactive,suspended or NULL-eligible state SHALL produce ineligible;source failure SHALL produce sanitized unavailable and no observation. No account profile,role or mailbox SHALL cross this port. The earlier caller deadline or two seconds SHALL bound each uncached observation. Private transport SHALL authenticate the Problem workload before invoking it;binding identifiers SHALL NOT confer authorization.

#### Scenario: Exact bound eligible observation
- **WHEN** an authorized private adapter requests an active explicitly unsuspended account for a valid bound review request
- **THEN** the response retains every request field and the owning primary read timestamp with eligible true

#### Scenario: Negative observation and source outage remain distinct
- **WHEN** the account is absent or currently ineligible
- **THEN** the response is a bound authoritative ineligible observation
- **WHEN** the source or deadline prevents observation
- **THEN** no successful observation or false eligibility substitute is returned
