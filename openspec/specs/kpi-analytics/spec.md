# kpi-analytics Specification

## Purpose
Provide trustworthy aggregate Auth source observations for product KPI assembly while making missing source coverage explicit and preserving account privacy.

## Requirements

### Requirement: UTC month source interval
The system SHALL accept a canonical calendar month and report the UTC interval from its first midnight to the earlier of the following month or the current instant. Malformed and future months SHALL be rejected before connecting to persistence.

#### Scenario: Current partial month
- **WHEN** a current month is requested from a non-UTC local timezone
- **THEN** the report uses UTC calendar boundaries and the current instant as the exclusive upper bound

#### Scenario: Invalid input
- **WHEN** a month is malformed or has not started
- **THEN** the request fails without a persistence call

### Requirement: Retained Auth observations
The system SHALL count retained accounts created in the requested interval and distinct users whose first retained successful qualifying mock checkout occurred in it. The first qualifying checkout SHALL be selected across all retained history. A qualifying checkout establishes premium while no unexpired prior premium exists; grants,revokes,extensions and repeated later purchases SHALL NOT add a first checkout.

#### Scenario: Earlier checkout exists
- **WHEN** a user first qualifies before the requested month and purchases again during it
- **THEN** that user adds no first-checkout observation for this month

#### Scenario: Administrative history and active extension
- **WHEN** audit history includes grants,revokes and a checkout extending unexpired premium
- **THEN** these records do not qualify as a first checkout

### Requirement: Explicit source coverage and privacy
The system SHALL identify counts as retained-record observations and SHALL report activity-dependent conversion and retention, and historical verified registrations, as unavailable without numeric values. It SHALL expose aggregate counts and interval metadata only. Source failure or deadline expiry SHALL fail without returning a zero report or sensitive diagnostics.

#### Scenario: Activity source missing
- **WHEN** Auth counts are available but meaningful-activity data is missing
- **THEN** the report contains observed counts and unavailable conversion and retention values

#### Scenario: Source failure
- **WHEN** persistence fails or exceeds the bounded call deadline
- **THEN** the command fails with a sanitized error and no report
