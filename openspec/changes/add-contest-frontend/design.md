## Context and decisions

Existing `/contests` is a ComingSoon page, while Header already links there. Existing AppShell, PageHeading, EmptyState, ErrorState, apiRequest and AuthProvider supply layouts, authentication and errors. Follow existing service ownership in docs/codebase/ARCHITECTURE.md; this change adds no service architecture.

Codex3 owns `website/src/app/contests/**`, `website/src/features/contests/**`, `website/tests/contests-*` and directly affected website documentation. Codex5 owns backend/contract PR116; Codex1 coordinates gateway/integration. Codex4 retains Membership/Auth UI and Codex7 Community/Quiz UI. Issues129/124/128 record the boundaries.

Consume the NON-BREAKING Public wire appendix at PR1167e03f02a649bbb04638e9ec202ba1e44f37a4497, supplied by Codex5 in issue129 comment7624215693. List uses items/total/page/page_size; all int64 IDs/revisions are decimal strings. Public metadata has capabilities and start-gated problem_ids, with no personalized fields. Own registration has a separate GET; POST sends exactly {} and recovers per-user uniqueness. Standings uses standings_revision/finalized/rows. Preserve existing envelopes/errors and no-store through apiRequest. Personal registration state is never reused across accounts or roles; AbortSignal, response identity checks and existing canRetry prevent obsolete UI/retry updates. Route changes discard old replies. No local registration success is invented.

Use existing Next routes for catalog/detail/standings, normal links and reusable website classes. Dates are displayed with timezone; the server owns Contest windows and finalization. No client clock grants participation. No private problem body or testcase is fetched through Contest metadata. Actual Submission participation needs the accepted owner contract; never send a Contest attempt as practice.

Missing routes, unavailable dependencies and malformed responses render safe retry/unavailable states. Tests use explicit response doubles; production always calls the real client. No seeded catalog, fake rankings or new realtime transport. Standings refresh uses the owning REST operation until its separate live contract is ready.

## Verification and doc impact

Meaningful existing Vitest coverage will exercise the catalog→detail→register→standings path, errors, pagination and old-account/old-route responses. Run baseline quick, full repository verification, typecheck, lint/format, production build and strict OpenSpec. Update website/README.md with actual behavior, API dependencies, demo smoke and remaining integration blockers. No migrations, environment flag or deployment file is introduced by this slice.
