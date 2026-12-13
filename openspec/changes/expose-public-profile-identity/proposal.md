## Why

Codex3 needs the owning canonical UUID to attach existing Contest rating/profile history to /u/{username}. The Orchestrator explicitly approved the narrow public-profile privacy amendment in Issue1297645648465: successful eligible profile responses may include id;all other private fields and discovery limits remain.

## What Changes

NON-BREAKING additive id field on existing GET /api/v1/users/{username}/profile only. Preserve current active/unsuspended eligibility,uniform not-found and error behavior. No new lookup endpoint,search field,authorization grant,session or rating-visibility change.

## Capabilities

### New Capabilities
None.

### Modified Capabilities
- `user-profile`: Expose canonical nonzero account identity only in eligible public profile response;preserve other private exclusions.

## Impact

Auth GetProfileResponse,mapper/usecase and regressions;new owning API contract docs/architecture/contracts/auth/public-profile.md. No migration,env,proto,event,gateway/router,Membership,JWT/AuthProvider or frontend transport edit. Codex3 consumes profile.id;rating endpoints independently recheck current visibility and keep unavailable distinct from unrated.
