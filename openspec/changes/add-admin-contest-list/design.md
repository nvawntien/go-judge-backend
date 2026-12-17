## Context
1. `GET /api/v1/contests` filters `WHERE c.current_revision IS NOT NULL`, intentionally excluding unscheduled drafts from public discovery. Because no admin list endpoint existed, `/admin/contests` forced administrators to remember and paste a Contest UUID.
2. `auth-service` uploads user avatars into the dedicated private `avatars` MinIO bucket under least-privilege `auth-service-runtime` IAM credentials (which rightly do not grant `s3:PutBucketPolicy`). Instead of mutating MinIO bucket policies or exposing MinIO buckets anonymously, `auth-service` serves active non-suspended accounts' current avatar objects through `NON-BREAKING` `GET /api/v1/avatars/users/{user_id}/{filename}` (`feature: "social"`).
3. Frontend workflows introduced during Final Product UI/UX Polish coordinate multi-request operations (`markAllRead`, `/admin/quiz-reviews` preview prefetching, 4-step contribution draft + ZIP upload, personalized Contest ELO ranking preview, and `/problems` solved progress) that require strict credential isolation, bounded concurrency, and truthful metrics.

## Goals / Non-Goals
- **Goals**:
  - Expose `GET /api/v1/admin/contests` (`page`, `page_size`) behind existing `requireProtectedAccess`, `requireCanonicalClaims`, and `requireAdmin` guards in `contest-service` and Envoy (`feature: "contest"`).
  - Return `CatalogRead` items serialized with `handler.ContestView(view, true, h.protectedReady)` inside a repeatable-read read-only transaction ordered by effective start timestamp (`COALESCE(confirmed_start, draft_start) DESC, c.id`).
  - Enforce `DedicatedAvatarBucket = "avatars"` in `auth-service` `avatarStorage` before any `BucketExists`/`MakeBucket`/`SetBucketPolicy` call, applying anonymous `s3:GetObject` strictly to `arn:aws:s3:::avatars/users/*`.
  - Mount `/notifications` inbox consumer beneath `AppShell`'s `NotificationRuntimeProvider` and bound `markAllRead` to 4 concurrent `POST /read` workers, 20 pages per invocation with per-credential continuation cursor, and deterministic `(created_at, id)` snapshot filtering.
  - Bound `/admin/quiz-reviews` preview prefetching to the active `{ token, cursor, queueVersion }` page scope (max 4 concurrent workers), clear `pendingKeys` on both `review` and `decided` terminal responses, and propagate `401`/`403` to the denied state.
  - Bind `GlobalContestRankingPanel` results to the requesting credential token, display `reconciling` contests explicitly in `ContestCatalog`, and keep `/problems` solved-progress numerators and denominators population-matched across active filters and truncated histories.
- **Non-Goals**:
  - No schema DDL or migration version bump.
  - No relaxation of public `GET /api/v1/contests` pre-start problem containment, official `testcases` bucket privacy, or moderator exclusion from admin contest endpoints.
  - No fabricated metrics, client-side rating calculations, or optimistic unread-count zeroing.

## Decisions
- **Contract classification**: `NON-BREAKING` additive `GET /api/v1/admin/contests` operation on an existing path `/api/v1/admin/contests` (which already serves `POST /api/v1/admin/contests`).
- **Storage boundary enforcement**: `validateDedicatedAvatarBucket` fails closed during startup and `ensureBucket` whenever `strings.TrimSpace(bucket) != "avatars"`, guaranteeing private buckets (`testcases`, etc.) can never receive anonymous read statements even under accidental env misconfiguration.
- **Credential & population integrity**: Personalized ranking previews, quiz review prefetches, and notification batch coordinators bind state to the active bearer token and discard or suppress stale results synchronously on credential rotation.
