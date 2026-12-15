## 1. Contest frontend journey

- [x] 1.1 Coordinate exact public wire examples and frontend file ownership with Codex5 in issue129; implement the shared-helper client and strict identity/pagination validation. Verify API URL/body/response and unavailable cases with named Vitest tests.
- [x] 1.2 Replace the Contest placeholder with bounded browse/pagination and discoverable detail navigation using existing layouts. Verify populated/empty/loading/error and pagination behavior.
- [x] 1.3 Implement detail and authoritative registration with sign-in return links and account/route lifetime guards. Verify confirmed success, duplicate-click prevention, failure and stale-account/route suppression.
- [x] 1.4 Implement per-contest standings navigation, authoritative ranks/penalties and pending/final/refresh states. Verify precision, empty/unavailable states and correct route binding; no fake global ratings or practice fallback.
- [x] 1.5 Run existing frontend tests/typecheck/lint/format/build and full repository/OpenSpec checks, update website docs/progress, and submit a small develop PR with exact dependencies/configuration/smoke. Preserve Notification and other owners' files.
