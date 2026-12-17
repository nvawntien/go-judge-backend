## Why
Final results do not yet show authoritative rating applications or per-user history.
## What Changes
- Compose pending/applied/unavailable rating results with existing Contest standings and canonical-user joins, without altering live standings source.
- Add authoritative current rating/paginated immutable history to own profile and a canonical-ID public history route; never default unavailable to1500.
- Apply installed ui-ux-pro-max/table/Next.js guidance with existing tokens and real responsive visual checks.
## Capabilities
### New Capabilities
- `contest-rating-website`: authoritative rating result/profile journey.
### Modified Capabilities
None.
## Impact
NON-BREAKING consumption of PR1560e0a0942 contracts.md. Frontend-only, no rating calculation, new chart dependency, backend or gateway changes. Public username identity resolution and participation remain explicit owner dependencies.
