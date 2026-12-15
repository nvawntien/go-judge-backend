## Why

Administrators need to inspect product activity and Premium uptake without database access. An unavailable source must remain distinguishable from zero activity.

## What Changes

- Expose administrator-only monthly aggregate reads and a business dashboard.
- Reuse Auth retained records and owner-defined activity, practice and moderation counts.

## Capabilities

### New Capabilities
- `admin-business-dashboard` displays measured product indicators with UTC boundaries, lineage and denominator coverage.

## Impact

F-20. NON-BREAKING administrative GET operations through existing authenticated gateway and owning services. No export of account identifiers or external telemetry.
