## 1. Owning Backend, Storage Policy & Gateway Contract (NON-BREAKING)

- [x] 1.1 Add `ListAdmin` to `contest-service` `ReadStore`, `Queries`, Postgres `Store`, and `admin.Handler.ListContests` (`GET /api/v1/admin/contests`) with Admin-only RBAC and repeatable-read pagination tests.
- [x] 1.2 Document `GET /api/v1/admin/contests` in `docs/architecture/contracts/openapi/contest.json` and register it in `envoy/routes.json` + `envoy/ROUTES.md`.
- [x] 1.3 Enforce `DedicatedAvatarBucket = "avatars"` without `SetBucketPolicy` in `services/auth` `avatarStorage`, expose `NON-BREAKING` `GET /api/v1/avatars/users/{user_id}/{filename}` in `services/auth` + `envoy/routes.json`, and normalize legacy `/avatars/users/...` paths in `website/src/lib/format.ts`.

## 2. Website Functional & UX Workflows

- [x] 2.1 Upgrade `/admin/contests` and `/admin/contests/new` to consume `GET /api/v1/admin/contests` across Drafts, Upcoming, Running, Reconciling, and Completed tabs with a 4-step authoring workflow and secondary UUID lookup.
- [x] 2.2 Mount `/notifications` inbox consumer inside `AppShell`'s `NotificationRuntimeProvider` and implement bounded credential-scoped `markAllRead` with deterministic `(created_at, id)` snapshot cutoff and >20-page continuation cursor.
- [x] 2.3 Implement 4-step problem contribution authoring (`/contributions/new`, `/contributions/[id]`) creating/reusing the draft identity before inline private testcase `.zip` upload, and bound `/admin/quiz-reviews` preview prefetching to the active cursor page with `401`/`403` denial handling and terminal pending cleanup.
- [x] 2.4 Preserve `reconciling` contests, accurate round counts, and credential-bound Contest ELO ranking state in `/contests` (`ContestCatalog`), and match `/problems` solved-progress numerator/denominator populations across filtered and truncated states.

## 3. Verification & Completion Evidence

- [x] 3.1 Add unit and integration tests covering dedicated avatar bucket enforcement, `/notifications` runtime mounting, `markAllRead` continuation and snapshot boundaries, Contest ranking account switching and `reconciling` visibility, `/problems` solved-progress accuracy, Quiz review prefetch scope/denial cleanup, and `Modal` focus stability.
- [x] 3.2 Run `services/contest` and `services/auth` Go tests, Envoy parity checks, website typecheck/lint/Prettier/Vitest/production build, and `openspec validate --all --strict`, and record completion evidence in `progress.md`.
