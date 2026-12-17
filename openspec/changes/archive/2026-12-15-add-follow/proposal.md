## Why
F-12 needs one-way follows and discoverable profile connections. The Auth owner already enforces public user visibility.

## What Changes
Add follow and unfollow, accessible paged public lists, signed-in viewer state and a transactional followed event for Inbox. No feed or approval workflow.

## Capabilities
### New Capabilities
- `social-follow` covers directed relationships, visibility and event creation.

### Modified Capabilities
None. Public identity and Inbox privacy remain in effect.

## Impact
Auth database, handler and website. Additive Envoy and Auth event contract. **BREAKING** Inbox response enum extension for closed readers. Authentication, outbox and Notification intake remain mandatory. Managed activation needs scoped grants.
