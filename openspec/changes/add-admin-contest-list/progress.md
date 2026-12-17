# progress.md — add-admin-contest-list

## Verified state
- Branch `feat/final-product-ui-ux-polish` synchronized with latest `develop` (`da54e2b73839fe5c85492600f1519b64c7c3b474`, after initial baseline `9c88ab1b62080efc721ac78f32195bd3e9804a6a`, PR #331).
- Initial implementation commit `96bb19816cfe8f99aa31d9ac0ba4e40024a3add8` delivered `NON-BREAKING` `GET /api/v1/admin/contests` (`services/contest`, `docs/architecture/contracts/openapi/contest.json`, `envoy/routes.json`, `envoy/ROUTES.md`), `services/auth` MinIO `avatars` `s3:GetObject` bucket policy, global `IBM Plex Sans` + `JetBrains Mono` typography, shared accessible UI primitives (`Select`, `TrackSelect`, `ActionMenu`, `FilterToolbar`, `SearchInput`, `SegmentedControl`, `Avatar`, `StatusBadge`, `MetricCard`, `CopyableId`, `Modal`, `Pagination`), 4-step contribution authoring (`/contributions/new`, `/contributions/[id]`), Dashboard deduplication, `/problems` redesign, `/discuss` 70/30 editorial feed + Trending rail, `/contests` Astra Arena trophy hero + ranking preview, Notification `Mark all as read` + `/notifications`, non-sticky Learning unit banner (preserving 100% of prerequisite edge styling and Coral hover highlight), and full 20-route `/admin/**` console overhaul.
- Follow-up remediation on `feat/final-product-ui-ux-polish` resolved all 8 Gate 2 findings (`B1`–`B8`) plus `Modal` inline-`onClose` focus stability:
  - `B1`: Mounted `NotificationsPageBody` inside `<AppShell maxWidth={880}>` beneath `NotificationRuntimeProvider`.
  - `B2` & S2 least-privilege MinIO IAM compatibility: Enforced `DedicatedAvatarBucket = "avatars"` (`validateDedicatedAvatarBucket`), removed `SetBucketPolicy` completely so the `avatars` MinIO bucket stays 100% private and starts cleanly under S2/S1 least-privilege `auth-service-runtime` IAM credentials, exposed `NON-BREAKING` owning-service `GET /api/v1/avatars/users/{user_id}/{filename}` (`ReadAvatar` enforcing active non-suspended owner + exact current `AvatarObjectKey` match), and normalized legacy `/avatars/users/...` URLs in `website/src/lib/format.ts`.
  - `B3` & `B5`: Bound `GlobalContestRankingPanel` response storage to `{ token: activeToken, board }`, rendered `reconciling` contests explicitly in `ContestCatalog`, and replaced global completion mislabeling with truthful page/total round labels.
  - `B4`: Added deterministic `(created_at, id)` snapshot boundary (`ORDER BY created_at DESC, id DESC`) and per-credential `markAllResumeRef` 20-page continuation cursor with incomplete-coverage `markAllNotice` in `useNotificationInbox.ts`.
  - `B6`: Matched `/problems` solved-progress numerator and denominator populations across filtered views and `1,000`-submission `truncated` histories.
  - `B7`: Scoped `/admin/quiz-reviews` preview cache to `{ token, cursor, version: queueVersion }`, cleared `pendingKeys` for both `review` and `decided` outcomes, and transitioned to `deniedToken` on HTTP `401`/`403` during prefetch.
  - `B8`: Reconciled OpenSpec change artifacts (`proposal.md`, `design.md`, `tasks.md`, `progress.md`, and delta specs across `contest-administration`, `user-profile`, `notification-inbox-website`, `content-moderation`, `contest-experience`, and `problem-catalog`).

## Verification suites
- `cd services/contest && go test ./...`: PASS.
- `cd services/auth && go test ./...`: PASS (including `TestAvatarReadOnlyObjectPolicyScope` anonymous principal assertion and `TestDedicatedAvatarBucketRejectsNonAvatarBuckets`).
- `python3 envoy/generate.py --check && python3 -m unittest envoy/tests/route_parity.py && node --test envoy/tests/frontend.mjs && python3 -B scripts/release/test_contest_publication.py`: PASS (including reviewed Contest gateway SHA256 digests in `scripts/release/contest_candidate.py`).
- `openspec validate --all --strict --no-interactive`: PASS (46/46 items).
- `cd website && npm run typecheck && npm run lint -- --max-warnings 6 && npm run format:check:tooling && NODE_OPTIONS=--no-experimental-webstorage npm test && npm run build`: PASS (`67/67` Vitest files, `1,097/1,097` tests, `0` lint errors, Next.js production build clean across all 55 routes).

## Broken or unverified
- Live S2 Staging (`https://staging.astracode.app/`) Chromium acceptance (including authenticated PNG/JPEG/WebP avatar upload & MinIO readback, inline private testcase `.zip` upload, `Mark all as read`, Admin Contests draft listing, and 404 check on `/design-preview`) will be executed immediately after PR #331 merges, canonical v14 publication completes, and Argo CD reconciles staging desired state.
- S1 Production remains deferred per owner directive.

## Next action
- Execute regression unit tests for `B1`–`B7` + `Modal` focus, perform exact-HEAD technical review, ensure all required GitHub Actions CI checks on PR #331 pass, merge PR #331 into `develop`, publish canonical v14 receipt, update `infra/kubernetes/gitops/staging/`, sync Argo CD, and complete real Chromium staging verification.
