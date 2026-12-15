## Why

The public Contest journey is merged in PR132, but administrators cannot yet create or schedule a round through the website. The owner explicitly assigns the next administration journey against Codex5's confirmed API contract.

## What Changes

- Add admin-only create/open/manage Contest routes and discoverable existing-console navigation.
- Reuse Problem search to select four DSA problems, preserve exact IDs and recover identical create retries with one caller UUID.
- Edit draft titles with expected revisions and display only authoritative scheduling outcomes.

## Capabilities

### New Capabilities
- `contest-administration`: authenticated administrator draft creation and scheduling journey.

### Modified Capabilities
None.

## Impact

NON-BREAKING frontend consumption of PR1167e03f02a Public wire appendix. Only Contest admin routes/features/tests, a minimal existing AdminNavigation entry/title mapping, directly affected website documentation and this change. Backend, Auth, gateway, schemas/events, CI/CD, infrastructure and Notification remain unchanged.
