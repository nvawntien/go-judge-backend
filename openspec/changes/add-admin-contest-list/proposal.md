Implements: Final Product UI/UX Polish & Functional Corrections | Follows: ADR-0007

## Why
1. Administrators managing contests previously had no server-backed listing of private unscheduled drafts and had to paste a raw Contest UUID to reopen a draft.
2. Uploaded user avatars stored in the private `avatars` MinIO bucket returned HTTP 403 via direct unauthenticated gateway proxying, and S2 least-privilege `auth-service-runtime` IAM credentials intentionally forbid `s3:PutBucketPolicy` (`SetBucketPolicy`).
3. Product-wide learner and staff workflows needed cohesive behavioral safeguards alongside the UI/UX polish: bounded credential-scoped `Mark all as read` in the Notification Center and `/notifications` page, 4-step problem contribution authoring sequencing draft creation ahead of private testcase ZIP upload, bounded page-scoped Quiz review detail prefetching, explicit `reconciling` Contest visibility and credential-bound Contest ELO ranking isolation in Astra Arena, and population-matched solved-progress indicators in the Problem catalog.

## What Changes
- **NON-BREAKING HTTP & Gateway Contract Additions**:
  - Add `GET /api/v1/admin/contests` (`page`, `page_size`, `Admin` role required) to `contest-service`, `docs/architecture/contracts/openapi/contest.json`, and `envoy/routes.json` (`feature: "contest"`). Returns paginated managed contest views including private drafts (`draft`, `scheduling`) and confirmed rounds (`upcoming`, `running`, `reconciling`, `finished`), while keeping `GET /api/v1/contests` strictly limited to confirmed public schedules.
  - Add `GET /api/v1/avatars/users/{user_id}/{filename}` (`Public`, `feature: "social"`) to `auth-service` and `envoy/routes.json`. Keeps the dedicated `avatars` MinIO bucket 100% private without calling `SetBucketPolicy`, enforces `DedicatedAvatarBucket = "avatars"`, and streams only the current active, non-suspended account's uploaded avatar (`user.AvatarObjectKey == "users/"+userID+"/"+filename`) with `X-Content-Type-Options: nosniff`.
- Update the website Contest Management console (`/admin/contests`, `/admin/contests/new`, `/admin/contests/[id]`) to list drafts, upcoming, running, reconciling, and completed contests directly from `GET /api/v1/admin/contests` with a structured 4-step authoring workflow and secondary UUID lookup utility.
- Normalize legacy `/avatars/users/...` URLs in `website/src/lib/format.ts` (`avatarUrl`) to `/api/v1/avatars/users/...` so both newly uploaded and pre-existing profile avatars resolve through the owning `auth-service` delivery endpoint.
- Add a full-page `/notifications` view mounted beneath `AppShell`'s `NotificationRuntimeProvider` and a bounded credential-scoped `markAllRead` coordinator (max 4 concurrent `POST /read` workers, 20-page bounded scan per invocation with continuation cursor across >20-page inboxes, deterministic `(created_at, id)` snapshot boundary matching `ORDER BY created_at DESC, id DESC`, and server-authoritative unread counts).
- Sequence problem contribution authoring (`/contributions/new`, `/contributions/[id]`) through a 4-step workflow that persists the draft identity before unlocking inline private testcase `.zip` upload via the owning Problem API, and bound `/admin/quiz-reviews` detail prefetching to the active cursor page and 4 concurrent requests with consistent `401`/`403` denial handling and terminal `decided` cleanup.
- Ensure `/contests` (`ContestCatalog`) renders `reconciling` rounds explicitly, avoids mislabeling total confirmed schedules as completed rounds, and binds personalized Contest ELO ranking responses (`mine`) to the active credential token; ensure `/problems` matches solved-progress numerators and denominators across filtered views and `1,000`-submission `truncated` histories.

## Capabilities

### New Capabilities
- `notification-inbox-website`: Full-page `/notifications` route inside `AppShell` and bounded credential-scoped `Mark all as read` coordination with deterministic snapshot boundaries and multi-batch continuation.

### Modified Capabilities
- `contest-administration`: Adds administrator contest and private draft listing (`GET /api/v1/admin/contests`) and 4-step contest authoring without weakening non-admin isolation or public pre-start containment.
- `user-profile`: Enforces dedicated `"avatars"` bucket isolation before applying anonymous `s3:GetObject` read policy on `arn:aws:s3:::avatars/users/*`.
- `content-moderation`: Sequences 4-step problem contribution draft creation before inline private testcase ZIP upload and bounds staff Quiz review page prefetching with consistent authorization-denial handling.
- `contest-experience`: Preserves `reconciling` Contest visibility, truthful page/total counts, and credential-bound personalized Contest ELO ranking state in Astra Arena.
- `problem-catalog`: Aligns website solved-progress numerators, denominators, and truncation indicators with authoritative filtered/unfiltered populations.

## Impact
No database schema migration is required (`contest-service` and `auth-service` remain at their existing schema versions). No protobuf or Kafka event contracts change. Envoy route inventory (`envoy/ROUTES.md`) and staging contest gateway profile pick up the `NON-BREAKING` `GET /api/v1/admin/contests` route.
