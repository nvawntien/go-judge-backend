## Why
An unresolved official submission retains its exact retry identity only in the mounted workspace. Intentionally leaving can lose that recovery binding without warning.
## What Changes
- State the mounted-workspace lifetime beside original retry.
- Warn on reload/close and confirm same-window navigation links while the operation lacks a confirmed receipt.
- Retire warnings when confirmed or the account/route session is retired; never persist or replay operations across reload.
## Capabilities
### New Capabilities
None.
### Modified Capabilities
- `contest-participation-website`: explicit recovery lifetime and leave warning, additive to accepted PR184.
## Impact
NON-BREAKING frontend-only increment. Existing operation/source binding, drafts, Auth coordinator, API contract and design system stay intact. No new dependency, endpoint, storage, environment or infrastructure.
