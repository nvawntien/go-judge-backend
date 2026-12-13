## Why

M3-04 needs trustworthy source counts before activity-dependent KPI rates can be assembled. Auth already owns account creation timestamps and successful mock-checkout audit records in merged migration00002. Reading those current sources can progress independently of Email private registration and other service activity feeds.

## What Changes

Add an operator-invoked, read-only Auth JSON report for a UTC calendar month, bounded at the current instant. Return retained accounts created and first qualifying mock checkouts; explicitly identify retained-history scope and unavailable activity-dependent rates. Reuse existing configuration/database/schema checks. No migration, event, public endpoint, deployment or Membership implementation edit.

## Capabilities

### New Capabilities
- `kpi-analytics`: Auth source reporting with explicit coverage limitations for later KPI aggregation.

### Modified Capabilities
None.

## Impact

New Auth analytics domain/usecase/outbound reader and cmd/kpi-auth-report files only; dedicated command documentation. Existing source contract docs/architecture/contracts/events/analytics.md remains authoritative. Issue158 records approved UTC/account-created/exact-D7/first-confirmed-checkout conventions. This increment supplies source counts, not full Dashboard, MAU-filtered conversion, verified registrations or D7 retention.
