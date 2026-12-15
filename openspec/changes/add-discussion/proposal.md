## Why

F-12 through F-14 and UC-05 require a working community with moderation, safe premium previews and current public profiles.

## What Changes

- Provide post browsing, author history, Markdown preview, staff review, likes, reports and a single reply level.
- Reuse Auth follows, TrackAccess, review commands and Notification Inbox.
- Protect interview experiences and company discussions at every boundary.

## Capabilities

### New Capabilities
- `discussion` — moderated posts, interactions and premium topics.

### Modified Capabilities

None. The existing profile follow contract remains authoritative.

## Impact

ADR-0007 reserves Discussion as its own service and schema on the existing PostgreSQL server. Use the existing relay and mTLS. Require protected grants before managed activation.
