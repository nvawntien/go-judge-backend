## Why

The website's Contest navigation leads to a placeholder. The final sprint assigns Codex3 the user-facing Contest journey alongside Codex5's existing backend work in issue129/PR116.

## What Changes

- Replace the Contest placeholder with paginated browse, detail, registration and per-contest standings using existing website conventions.
- Consume the owner-controlled NON-BREAKING public contract; preserve exact identifiers and safe loading/empty/error/unavailable states.
- Keep submission admission, global rating, backend registration and deployment with their owners. No demo data or unavailable capability is presented as working.

## Capabilities

### New Capabilities
- `contest-experience`: browse, registration and results navigation through the website.

### Modified Capabilities
None.

## Impact

Frontend only: Contest routes, feature-local client/views/tests and website documentation. Reuses AppShell, AuthProvider, apiRequest and existing styles. Contract source: PR1167e03f02a `openspec/changes/add-contests/contracts/contest-lifecycle.md` Public wire appendix; issue129 owns wire-shape coordination. No API/event/schema/gateway change. Notification PR11251f4da9e remains unchanged/default-off.
