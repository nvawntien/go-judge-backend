## Why
The accepted Auth public-profile response now supplies canonical data.id, allowing the existing website profile to expose authoritative Contest rating/history without guessing identity from usernames.
## What Changes
- Consume canonical profile.id on the existing public profile page with the existing ProfileRatings component.
- Bind profile/stat/rating presentation to current route/account/credential authority and reject retired reads.
- Extend existing readonly API clients with optional scoped-coordinator options, retaining defaults; missing legacy/invalid IDs show unavailable, never profile.rating or a fabricated1500.
## Capabilities
### New Capabilities
- `public-profile-rating-website`: canonical public profile→authoritative rating/history journey.
### Modified Capabilities
None.
## Impact
NON-BREAKING consumption of accepted Auth185e7446b2b/docs/architecture/contracts/auth/public-profile.md and existing Contest rating API. No endpoint, rating component, auth policy, migration, environment, infrastructure or dependency addition.
