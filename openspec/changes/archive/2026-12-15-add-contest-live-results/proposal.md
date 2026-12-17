## Why

The merged Contest journey has manual standings refresh only. The owner now assigns live results integration while the existing backend contracts continue independently.

## What Changes

- Refresh pending standings through the confirmed REST operation using the website's existing4second polling pattern, only in visible tabs with one client request at a time.
- Retain known rows through failures, recover on explicit refresh/return to the tab, and stop at authoritative finalization.
- Preserve exact revisions and final-result immutability under the owning contract; never infer completeness or finality in the browser.

## Capabilities

### New Capabilities
None.

### Modified Capabilities
- `contest-experience`: live refresh and final-result presentation. Introduced by merged add-contest-frontend/PR132; archive this additive delta after that capability's introduction.

## Impact

Frontend-only follow-on to merged PR132/PR138. Reuses existing Contest client/components/Auth/API/styles and GET standings from PR1167e03f02a. No new protocol, endpoint, environment flag, schema, service, realtime abstraction or backend implementation. Codex1/7/9 remain paused with ownership intact; coordination is issue129.
