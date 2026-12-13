# progress.md — add-contest-frontend

## Verified state
- Branch feature/contest-frontend from clean develop9b3c1f7c; only Contest frontend/tests/own OpenSpec/website documentation changed.
- Baseline Go1.25.8/Node22.24.0 make test-quick PASS. Full make test PASS: Go unit/vet/race,657frontend tests/27files, typecheck/production build, Compose and strict16/16 OpenSpec. Final catalog-refresh delta rechecked by complete657frontend tests, typecheck and production build PASS.
- Focused Contest30/30 cases PASS; lint0errors/existing6warnings, tooling format, gateway client3/3 and whitespace PASS.
- Tasks1.1–1.5 complete for this frontend scope. Develop-targeting PR132 is MERGEABLE; implementationf315897866a5b548deb22ee3db0888f9e2ca0371. Hosted CI/independent review are tracked on the PR; no merge/live backend/browser/deployment acceptance claimed.

## Last session
- Replaced ComingSoon with catalog→detail→sign-in return→authoritative registration→per-contest standings. Existing AppShell/Auth/API/styles reused; no new framework or shared file edits.
- Codex5 supplied exact Public wire appendix PR1167e03f02a649bbb04638e9ec202ba1e44f37a4497 via issue1297624215693. Client uses page_size, decimal-string IDs/revisions, separate own-registration GET, empty POST body, capabilities and finalized/standings_revision.
- Account/route guards plus AbortSignal/canRetry reject obsolete work; pending mutation ref prevents duplicate clicks. Public metadata stays separate from own registration. Invalid/private/future-ID responses fail safely; no fake rows/results or practice-submit fallback.
- tests/contests-api.test.ts covers exact paths/body/precision, private/malformed metadata, invalid IDs/pages, inconsistent pagination/registration and finalization. tests/contests-journey.test.ts covers the complete real-client route flow, empty-refresh, unavailable/retry, conflict, old-account read/write, old-route reply and unsupported submissions.
- Ownership coordinated in issues1297624134331,1247624135214,1287624135881; exact contract/deployment consumption in1297624434762. Codex4 retains Membership/Auth UI; Codex7 Community/Quiz; Codex5 backend; Codex1 gateway/shared integration; Codex2 deployment.

## Broken or unverified
- Actual Contest backend/gateway exposure and browser smoke remain pending owning runtime. Response doubles are test-only; production calls real APIs and shows unavailable errors when absent.
- Contest-aware Submission/Problem admission, automatic live transport, global leaderboard/rating and reminders are separate owner capabilities; this increment does not present them as working.
- Notification51f4da9e preserved in PR112 successorc4173e95; no edits here. Default-off/frontend builder and secure gateway remain with Codex1/Codex2; live smoke follows actual readiness.

## Next action
- Focused Codex5/Codex1 review and current-head CI on PR132; issue129 receives the immutable source/configuration/smoke handoff. Actual gateway/backend/browser integration follows owner readiness without stopping independent UI work.
- No new environment variable, migration, feature flag, service or gateway registration in this frontend slice. website/README.md contains owner paths/configuration and smoke.

## Notes for the reviewer
- Runtime/API ownership remains Codex5. No backend, Auth, Submission, gateway, CI/CD, infrastructure, canonical spec or production configuration changed. No S3/resource campaign/deployment performed.
