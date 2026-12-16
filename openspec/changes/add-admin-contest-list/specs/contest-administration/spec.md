## MODIFIED Requirements

### Requirement: Administrator draft creation and discovery
The website SHALL provide administrators a discoverable workspace to list managed Contests—including private unscheduled drafts and confirmed rounds—and to create a Contest draft with four distinct DSA problem identities and a proposed start time, then reopen the owning private draft. It SHALL preserve exact resource identities and keep private draft information unavailable to other roles.

#### Scenario: List managed contests and drafts
- **WHEN** an administrator opens Contest management
- **THEN** the website loads the owning administrator Contest list and displays private drafts alongside upcoming, running, reconciling and finished Contests with their authoritative state and schedule metadata

#### Scenario: Create and open a draft
- **WHEN** an administrator selects four problems and creates a valid draft
- **THEN** the website sends the owning creation request and opens only the confirmed draft identity

#### Scenario: Uncertain creation retry
- **WHEN** a creation response fails or is unavailable
- **THEN** retry preserves the original caller identity and payload, with no automatic second draft or invented success

## ADDED Requirements

### Requirement: Paginated administrator Contest listing endpoint
Contest SHALL expose an Administrator-only `GET /api/v1/admin/contests` endpoint behind protected-access readiness, canonical identity validation and exact `Admin` role enforcement. It SHALL accept bounded `page` (1–1,000,000, default 1) and `page_size` (1–100, default 20) query parameters and read within a repeatable-read read-only transaction ordered deterministically by effective start time descending and Contest UUID. It SHALL return both private unscheduled drafts and confirmed rounds while keeping `GET /api/v1/contests` restricted to confirmed public schedules.

#### Scenario: Administrator lists drafts and confirmed rounds
- **WHEN** an authenticated Administrator calls `GET /api/v1/admin/contests` with valid pagination parameters
- **THEN** Contest returns the paginated total and managed Contest summaries including private `draft` and `scheduling` items alongside confirmed rounds

#### Scenario: Non-administrator or invalid pagination is rejected
- **WHEN** a Guest, User or Moderator calls `GET /api/v1/admin/contests`, or an Administrator supplies out-of-range pagination values
- **THEN** the request is rejected with the owning authorization or validation status without returning private Contest drafts
