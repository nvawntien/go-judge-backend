## ADDED Requirements

### Requirement: NC-02 Authenticated inbox and monotonic read state

The system SHALL let an authenticated user list only their own eligible notifications and read unread_count alongside page metadata and recipient version from one coherent list snapshot, retaining the separate unread-count operation. Items SHALL be ordered newest first with deterministic tie breaking and bounded pagination. Marking an item read SHALL be monotonic and idempotent, preserving the first read time while returning the current locked-snapshot recipient version/count, including after intervening mutations. Staff SHALL have no other-user inbox override. Digest visibility SHALL require review-capable authorization.

#### Scenario: Owned history and empty state
- **WHEN** an authenticated user lists an owned inbox or requests its unread count
- **THEN** the system returns a bounded safe page or empty result and the matching authoritative count/version

#### Scenario: Concurrent read retries
- **WHEN** two requests mark the same owned unread item read
- **THEN** only one transition changes unread state and both recover the same first read time

#### Scenario: Anonymous foreign or invalid input
- **WHEN** a request lacks valid identity, targets another owner even as staff, or supplies invalid pagination/read input
- **THEN** it reveals no foreign data and applies no change; missing/foreign/invisible items share a not-found outcome

#### Scenario: List snapshot carries its own unread count
- **WHEN** an insert or read races with a paginated list
- **THEN** items, totals, unread_count and version come from the same owner/role-filtered snapshot

#### Scenario: Read retry after an intervening mutation
- **WHEN** an already read item is retried after another notification mutation
- **THEN** the first read_at is unchanged, retry adds no mutation and its response uses the current coherent recipient version/count

#### Scenario: Out-of-order or old-scope frontend response
- **WHEN** an older version or previous session/owner response arrives after newer state
- **THEN** it cannot regress the displayed version/count or disclose the previous actor state

#### Scenario: Cooperating Auth writer cannot announce a session change
- **WHEN** another tab still holds a settled Inbox scope and an app-controlled credential writer cannot obtain the shared cookie lock or publish and read back a fresh changing marker under that lock
- **THEN** the writer SHALL reject the operation before sending the credential-changing request, including any automatic refresh, and SHALL NOT retry outside the lock or report a successful sign-out

#### Scenario: Settlement fails after a coordinated cookie change
- **WHEN** a writer announced its change before dispatch but cannot settle the marker after the response
- **THEN** old Notification requests and streams SHALL remain retired and a fresh scope SHALL require locked recovery and verified session reconciliation, without replaying the mutation or accepting storage as identity
