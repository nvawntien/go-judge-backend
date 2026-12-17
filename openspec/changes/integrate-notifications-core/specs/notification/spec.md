## ADDED Requirements

### Requirement: NC-01 Owned durable notification effects

The system SHALL durably create at most one owned in-app effect per supported triggering fact and recipient, preserving fact identity across version changes, replay and recovery. Logical reminder uniqueness SHALL additionally cover contest, schedule revision, recipient, reminder kind and channel. Notification SHALL retain only identifiers, controlled categories and safe timing/count metadata, excluding personal addresses, comments, diagnostics and premium content.

#### Scenario: Duplicate fact or version replay
- **WHEN** a fact is redelivered or represented in another selected supported version
- **THEN** the existing effect is returned without another item or unread increment

#### Scenario: Different fact ID aliases one reminder
- **WHEN** normal/catch-up scheduling or replay supplies the same logical reminder tuple
- **THEN** each channel retains one logical delivery and existing execution history

#### Scenario: Conflicting fact or binding
- **WHEN** a known fact or reminder alias conflicts with its persisted known meaning
- **THEN** the conflict has no new business effect and is surfaced for owning reconciliation

#### Scenario: Partition completion has an unresolved predecessor
- **WHEN** a later consumed record finishes while an earlier record on the same partition is unresolved
- **THEN** the committed offset does not advance past the unresolved record; other partitions may advance independently

### Requirement: NC-06 Shared transport and Auth isolation

The system SHALL reuse a generic bounded SMTP transport with independent Auth and Notification adapters, credentials, templates and policies. Auth verification/reset behavior SHALL be preserved. Ownership fencing, cancellation, connection closure and cleanup SHALL prevent a stale sender from starting another attempt; a lease alone SHALL not be treated as physical fencing.

#### Scenario: Auth regression
- **WHEN** the shared transport replaces Auth protocol mechanics
- **THEN** verification/reset links, template behavior, release TLS checks and existing public outcomes retain reviewed regression behavior

#### Scenario: Paused sender and claim loss
- **WHEN** an email worker pauses before/after launch or loses ownership
- **THEN** no stale or replacement sender starts an extra attempt and incomplete cleanup retains uncertainty/capacity rather than permitting takeover

#### Scenario: Sensitive lookup or transport error
- **WHEN** lookup/SMTP failure includes private address or message information
- **THEN** only sanitized bounded categories enter storage or telemetry and no address/body is persisted

### Requirement: NC-09 Bounded readiness and failure isolation

The system SHALL bound worker concurrency, retries, calls, queues and operations, emit sanitized bounded state/lag/age/uncertainty metrics, and keep managed email disabled until owner-reviewed validity, security, quota, reserved Auth capacity and isolation evidence passes. Synthetic fixtures SHALL not be represented as runtime or managed acceptance. Missing physical/deadline proof SHALL keep affected channel execution disabled.

#### Scenario: Managed readiness absent
- **WHEN** capacity, service identity, sender authentication, deadline/fencing or owner evidence is absent
- **THEN** managed email and any unproven execution remain disabled without blocking independent core journeys

#### Scenario: Notification outage and relay burst
- **WHEN** Notification, Auth lookup or SMTP fails or throttles
- **THEN** bounded independent delivery handling preserves in-app/core availability and reserved Auth verification/reset capacity

#### Scenario: Retry exhaustion and replay
- **WHEN** a bounded budget is exhausted and the broker/controller restarts
- **THEN** visible durable state and effect history survive; neither restart nor replay resets the budget or authorizes an uncertain resend
