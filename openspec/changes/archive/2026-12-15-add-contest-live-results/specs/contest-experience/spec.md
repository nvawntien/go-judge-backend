## ADDED Requirements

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
