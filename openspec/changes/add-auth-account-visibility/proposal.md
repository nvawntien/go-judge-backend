## Why

Contest statement and rating profile/history reads require current Auth eligibility. The existing public username resolver works for verified statement claims with exact returned UserID correlation, but the UUID-based rating visibility port needs a minimal Auth-owned lookup.

## What Changes

Add the internal Visible(context.Context,string)(bool,error) application seam and owning UUID state reader. Reuse active/non-suspended current account rules. Missing/ineligible is false; malformed identity or source outage is an error. No historical claims,session change,native/public registration or migration.

## Capabilities

### New Capabilities
- `account-visibility`: Current Auth-owned UUID visibility for private feature integration.

### Modified Capabilities
None.

## Impact

Only new Auth domain/application/reader/test files. Codex1 owns private listener/native mapping and dedicated pool. Codex5/8 retain statement/rating integration. Issue129 records verified claim correlation and separate historical-rating evidence limitation.
