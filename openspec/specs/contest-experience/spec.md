# contest-experience Specification

## Purpose
Browse and join contests and follow authoritative standings through finalization.

## Requirements

### Requirement: Contest discovery and registration journey
The website SHALL let visitors browse a bounded Contest catalog, open Contest metadata and navigate to its standings. Authenticated users SHALL be able to register through the owning service when eligible, displaying success only after authoritative confirmation. Anonymous users SHALL be offered sign-in with a return destination.

#### Scenario: Browse and register
- **WHEN** a visitor opens an available Contest and signs in to register
- **THEN** the website preserves the destination, requests registration from the owning service and displays the confirmed registration state

#### Scenario: Catalog pagination
- **WHEN** the visitor requests another catalog page
- **THEN** the website shows the corresponding bounded page and preserves navigation to Contest detail

### Requirement: Honest Contest results and unavailable states
The website SHALL distinguish loading, empty, unavailable, error, pending and final results. It SHALL preserve exact resource identities and display authoritative ranks and penalties without inventing results, ratings or participation capabilities.

#### Scenario: Pending and final standings
- **WHEN** the owning service reports pending or finalized results
- **THEN** the website labels that state and displays only authoritative rows with refresh/navigation actions

#### Scenario: Missing or failed backend
- **WHEN** a required operation is unavailable, fails or returns malformed data
- **THEN** the website shows a safe actionable error without fake Contest data or false registration success

### Requirement: Contest request ownership
The website SHALL discard obsolete route and account responses and SHALL not reuse another account's registration state or retry an obsolete mutation under a replacement identity.

#### Scenario: Account or route changes during a request
- **WHEN** a previous account or Contest response arrives after a change
- **THEN** it cannot populate the current view or report a registration for the new account

### Requirement: Foreground standings updates
The website SHALL refresh available pending Contest standings while the page is visible, without overlapping active client requests. It SHALL pause on hidden tabs and stop on route retirement, unmount, failure or authoritative finalization. Missing services SHALL not cause an unbounded automatic retry loop.

#### Scenario: Live pending standings
- **WHEN** available pending standings change while the user views the round
- **THEN** the website displays the authoritative refreshed ranks/penalties without creating its own ranking or finality

#### Scenario: Hidden or retired view
- **WHEN** the tab is hidden or the round view is retired
- **THEN** automatic requests and timers stop and old replies cannot populate the current view

### Requirement: Honest recovery and final results
The website SHALL retain last available standings through an update failure with a clear warning and explicit recovery action. It SHALL display final results only from the owning finalization state and preserve an already confirmed final snapshot against failed or contradictory refreshes, following the owning revision contract.

The website SHALL reject older schedule snapshots and lower persisted standings watermarks without numeric precision loss. It SHALL accept equal-watermark nonfinal snapshots from the current request/account epoch, because roster and start visibility may change without a projection write. A transition to finalized SHALL require a strictly greater watermark; a previously published final snapshot/version SHALL remain immutable.

#### Scenario: Update outage and recovery
- **WHEN** a refresh fails after results were loaded
- **THEN** known results remain visible as last available state and a successful explicit refresh resumes eligible live updates

#### Scenario: Finalized result
- **WHEN** the owning service returns a final snapshot
- **THEN** periodic refresh stops, exact identities/revisions remain intact and a failed refresh cannot invent or replace the confirmed result

#### Scenario: Empty final snapshot
- **WHEN** the owning service finalizes an empty standings snapshot
- **THEN** the website states that there are no ranked participants without promising future results or continuing periodic requests

#### Scenario: Current roster and stale projection replies
- **WHEN** a current-epoch equal-watermark nonfinal roster changes or an older schedule/projection reply arrives
- **THEN** the roster change is displayed while the older reply cannot regress the view, and an unchanged-counter finalization cannot fabricate a final result
