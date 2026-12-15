## Purpose
Browse and join contests and follow authoritative standings through finalization.

## ADDED Requirements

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
