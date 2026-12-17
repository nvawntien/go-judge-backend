## ADDED Requirements

### Requirement: NTF-RT01 Owner-bound Notification stream access

The system SHALL authorize Notification streams with separately purposed short-lived owner-bound tickets issued through an authenticated session. It SHALL reject wrong-purpose, tampered, expired or revoked tickets and fail closed on unavailable revocation evidence. Notification tickets SHALL not authorize Submission streams or another owner. Ticket credentials SHALL not appear in telemetry.

#### Scenario: Owner obtains a stream
- **WHEN** a valid authenticated owner obtains and presents a Notification ticket
- **THEN** the owner receives only their safe Notification snapshot/changes

#### Scenario: Invalid purpose or revoked admission
- **WHEN** a wrong-purpose/foreign/expired/tampered/revoked ticket is presented or revocation evidence is unavailable
- **THEN** no private data is sent and admission fails closed

#### Scenario: Revocation after admission
- **WHEN** a heartbeat detects logout cutoff or cannot establish required revocation evidence
- **THEN** the stream closes and releases its subscription

#### Scenario: Ticket cannot renew its session
- **WHEN** ticket issuance occurs after original session issuance or near original expiry
- **THEN** revocation uses the original session_iat, ticket expiry is bounded by original session_exp and established delivery stops at that session expiry

#### Scenario: Role changes preserve accepted token authority
- **WHEN** Auth role data changes with or without an explicit logout cutoff
- **THEN** REST and SSE use the same verified token-role policy, honor original-session revocation, and do not introduce a current-role request dependency

### Requirement: NTF-RT02 Committed cross-replica invalidation and reconnect

The system SHALL expose Notification changes only after durable commit and provide authoritative current-state snapshots at connection/reconnection. Delivery SHALL work across at least two replicas and target p95 visibility within 10 seconds. It SHALL coalesce slow-subscriber changes to the latest version and SHALL not promise replay from historical event identifiers.

#### Scenario: Commit on another replica
- **WHEN** a notification/read transition commits through another serving replica
- **THEN** the connected owner observes the new committed version within the measured visibility target

#### Scenario: Reconnect after a missed change
- **WHEN** a client reconnects with an old event identifier
- **THEN** a new authoritative snapshot repairs the unread state without historical replay or duplicate inbox effects

#### Scenario: Rollback or slow consumer
- **WHEN** a write rolls back or several committed versions arrive before a client reads
- **THEN** rollback produces no business change and slow delivery retains only the latest pending committed version

### Requirement: NTF-RT03 Bounded streaming and cleanup

The system SHALL use bounded Notification stream resources, flush setup/events/heartbeats, enforce configured origin policy, and release subscriptions on disconnect, cancellation, revocation or write failure. It SHALL limit connection lifetime and provide safe overload outcomes without weakening existing Submission realtime behavior.

#### Scenario: Origin and overload
- **WHEN** a request has a nonmatching nonempty origin or exceeds reviewed stream capacity
- **THEN** it is rejected before private data and uses no unbounded subscriber queue

#### Scenario: Disconnect or write failure
- **WHEN** a stream disconnects, is cancelled, reaches lifetime or fails to write
- **THEN** its subscription and occupied resources are released

#### Scenario: Heartbeat and compatibility
- **WHEN** an authorized stream remains idle while Submission streams also operate
- **THEN** Notification sends bounded heartbeat/reconnect instructions and existing Submission behavior is unchanged
