## 1. Live results frontend

- [x] 1.1 Confirm existing revision/finality rules and frontend refresh scope with Codex5/Codex8 in issue129; preserve the confirmed wire API and paused-owner boundaries. Verify exact contract references and ordering/finality tests.
- [x] 1.2 Implement visible pending-state refresh with one client request, cancellation/timer cleanup and no unavailable-service loop using existing patterns. Verify fake-clock refresh, hidden/resume, route and unmount cases.
- [x] 1.3 Preserve last results on failure, apply owner-confirmed snapshot ordering/finality guards and stop at server-finalized. Verify unavailable/manual recovery, exact revisions and final snapshot contradiction cases.
- [x] 1.4 Make the current user's standing discoverable using existing Auth identity and keep public rows independent of account state. Verify own-identity replacement and existing Contest regressions without guessed profiles or names.
- [x] 1.5 Run existing full/frontend checks and production build, update docs/progress and publish a small develop PR with issue129 dependencies/configuration/smoke. No backend, transport or deployment changes.

- [x] 1.6 Consolidate current accepted develop/Staff/ratings/participation without overwriting owned source; apply existing UI/UX guide and run current verification. Designated source review remains required before merge.
