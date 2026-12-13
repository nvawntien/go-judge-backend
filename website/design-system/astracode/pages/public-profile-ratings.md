# Public profile rating — page guidance

Apply the existing master and rating page guide. UI/UX Pro Max generation, Next.js/React effect-cleanup and UX loading/error/table searches were applied. Reuse the existing profile Hero/statistics/privacy layout and ProfileRatings; no redesign, new rating component, chart or dependency.

- Keep identity first, authoritative Contest rating/history next and existing coding statistics below. Public Auth UUID is only a resource identifier, never a caller credential.
- Preserve current rating typography, compact semantic history, signed text, contained horizontal scrolling,44px controls and visible keyboard focus.
- Hide previous identity/rating while route/account/credential authority retires. Loading and unavailable states must be explicit; a missing legacy id never becomes a guessed UUID or legacy1500 fallback.
- Every rating read independently checks owning visibility. Profile success never caches a grant; hidden/unavailable results clear old rating data.
