## MODIFIED Requirements

### Requirement: Administrator draft creation and discovery
The website SHALL provide administrators a discoverable workspace to list managed Contests—including private unscheduled drafts and confirmed rounds—and to create a Contest draft with four distinct DSA problem identities and a proposed start time, then reopen the owning private draft. It SHALL preserve exact resource identities and keep private draft information unavailable to other roles.

#### Scenario: List managed contests and drafts
- **WHEN** an administrator opens Contest management
- **THEN** the website loads the owning administrator Contest list and displays private drafts alongside upcoming, running and finished Contests with their authoritative state and schedule metadata

#### Scenario: Create and open a draft
- **WHEN** an administrator selects four problems and creates a valid draft
- **THEN** the website sends the owning creation request and opens only the confirmed draft identity

#### Scenario: Uncertain creation retry
- **WHEN** a creation response fails or is unavailable
- **THEN** retry preserves the original caller identity and payload, with no automatic second draft or invented success
