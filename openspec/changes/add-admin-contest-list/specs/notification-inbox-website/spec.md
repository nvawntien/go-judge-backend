## ADDED Requirements

### Requirement: Dedicated Notification Center page within application runtime
The website SHALL provide a `/notifications` page rendered inside `AppShell`'s active `NotificationRuntimeProvider` so authenticated learners and staff share one credential-scoped notification runtime between the header popover and the full-page inbox without duplicate background polling or falsely reporting notifications as disabled.

#### Scenario: Authenticated user opens Notification Center page
- **WHEN** a signed-in user opens `/notifications` while notifications are enabled
- **THEN** the page consumes the `AppShell` notification runtime and renders the user's authoritative inbox, unread filter and mark-read controls

#### Scenario: Guest or disabled runtime opens Notification Center page
- **WHEN** a Guest opens `/notifications` or notifications are disabled by runtime configuration
- **THEN** the page displays a sign-in prompt for Guests or an explicit disabled notice without issuing unauthenticated inbox mutations

### Requirement: Bounded credential-scoped mark-all-as-read coordination
The website SHALL allow a signed-in user to mark unread notifications in their inbox as read through bounded concurrent single-item `POST /api/v1/notifications/{id}/read` operations (at most 4 concurrent requests and at most 20 inbox pages scanned per invocation). It SHALL record a deterministic `(created_at, id)` snapshot boundary from page 1 matching the owning `ORDER BY created_at DESC, id DESC` ordering so newer arrivals are not marked read, retain a credential-scoped continuation page cursor when a 20-page scan has not reached the end of the inbox, report incomplete or partial-failure coverage explicitly, and derive unread counts exclusively from authoritative server responses rather than optimistic zeroing.

#### Scenario: Unread items within snapshot are marked read with authoritative count
- **WHEN** a signed-in user activates `Mark all as read` on an inbox containing unread items at or behind the initial `(created_at, id)` snapshot boundary
- **THEN** the coordinator marks those items read with at most 4 concurrent requests, skips items newer than the snapshot boundary, and refreshes the inbox and unread badge from the server

#### Scenario: Deep inbox exceeds single 20-page scan budget
- **WHEN** an inbox exceeds 20 pages and unread items remain beyond page 20 after the first `Mark all as read` scan
- **THEN** the coordinator reports that older pages remain and resumes from page 21 for the same credential on the next activation until the end of the inbox is reached

#### Scenario: Credential changes during mark-all execution
- **WHEN** the active session token changes or signs out while `Mark all as read` is in flight
- **THEN** remaining workers stop and neither mutations nor continuation state carry over to the replacement session
