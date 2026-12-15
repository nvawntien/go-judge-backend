## Why
Members need timely notice when Premium becomes active, approaches expiry or ends. A renewed or revoked period must never produce an obsolete reminder.

## What Changes
- Record entitlement changes with membership writes and schedule one reminder 72 hours before the current expiry.
- Use existing delivery preferences, Inbox and protected Email infrastructure. Keep external Email disabled.
- Preserve historical Follow publications and the original membership audit.

## Capabilities
### New Capabilities
- `premium-notices` covers term changes and time-bound reminders.

## Impact
F-16 and F-21. NON-BREAKING additions to Auth event types, Notification kinds and preferences. Consumers must recognize new types before emission. Drain before upgrading the existing Auth outbox registry under the owner migration fence.
