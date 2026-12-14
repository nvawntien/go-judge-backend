# AstraCode — website

Front-end for the go-judge-system, implementing the `AstraCode.dc.html` Claude Design
prototype against the real services behind the Envoy gateway.

- **Next.js 15** (App Router) + **React 19** + **TypeScript**
- No CSS framework: the prototype is inline styles over CSS custom properties, so the
  design tokens are ported verbatim into [`src/app/globals.css`](src/app/globals.css)
- Session lives in the **HttpOnly cookies** issued by the auth service; every request is
  sent with `credentials: 'include'` and a 401 triggers one `refresh-token` retry

## Running

```bash
# 1. Backend (from the repository root)
docker compose up -d

# 2. Front-end
cd website
cp .env.example .env.local
npm install
npm run dev            # http://localhost:3000
```

> The gateway's CORS policy only allows `http://localhost:3000`
> (`envoy/generate.py`), so the dev server must stay on port 3000.

| Script                         | Purpose                                                                        |
| ------------------------------ | ------------------------------------------------------------------------------ |
| `npm run dev`                  | Dev server on :3000                                                            |
| `npm run build`                | Production build                                                               |
| `npm run start`                | Serve the production build (run `npm run build` first)                         |
| `npm run typecheck`            | `tsc --noEmit`                                                                 |
| `npm run lint`                 | Next.js, TypeScript and React hooks lint checks                                |
| `npm test`                     | Run the pure-helper Vitest suite once, without watch mode                      |
| `npm run format:check`         | Read-only formatting check across the frontend                                 |
| `npm run format:check:tooling` | Formatting gate for tooling, manifest and unit tests                           |
| `npm run format`               | Format the frontend; do not run across legacy source as part of unrelated work |

## Quality gates and incremental adoption

Use Node.js 22 LTS (22.12+); CI and the pinned Docker image use Node 22.
The package engine also permits Node 24+. Install reproducibly with `npm ci`.
ESLint uses the Next.js 15 flat-config bridge with `next/core-web-vitals` and
`next/typescript`; Prettier owns formatting. Vitest runs TypeScript tests in a
Node environment without a DOM, backend, or component-testing framework.

```bash
npm ci
npm run typecheck
npm run lint -- --max-warnings 6
npm run format:check:tooling
npm test
node --test ../envoy/tests/frontend.mjs
npm run build
```

The existing gateway contract tests remain separate: they cover refresh/retry and
cookie behavior. Unit tests in `tests/` cover query encoding/URL origins, display
fallbacks and measurement boundaries, role inheritance, and the Contributions
workspace, which Users open while Moderators and Admins are sent to the Admin
Console. Tests do not grant or verify backend permissions.

Initial lint baseline: one empty-interface error and six warnings. The equivalent
type alias fixes the error. The six existing warnings remain visible: two native
image elements (`admin/users` pages), two unused bindings (problem workspace and
submission stream), and two effect dependency warnings (`profile`). They require
separate review; changing effect dependencies or image handling is outside this
tooling task. CI runs the full linter with a budget of six warnings, so errors or
an increased warning count fail. Reduce that budget as the warnings are resolved;
it is a count limit, not a per-diagnostic ratchet. No rule is suppressed for debt.

The first Prettier check found formatting drift in **49 pre-existing files**.
`npm run format:check` intentionally reports that debt and is **not yet a required
CI gate**. CI checks the new tooling/tests instead. For incremental adoption,
format explicitly selected files when their changes are reviewed, for example
`npx prettier --write tests/format.test.ts`. Avoid `npm run format` over the whole
frontend during unrelated work. Enable the full formatting gate after a separately
reviewed formatting cleanup; do not hide legacy files in `.prettierignore`.
Generated outputs, lockfile and local environment files are ignored by Prettier.

Dependencies are pinned for reproducibility; Next.js and React are unchanged.
ESLint 9 is the newest major accepted by the pinned Next.js 15 configuration, but
npm marks it unsupported. A supported-major upgrade needs a separate framework/
lint compatibility review. Existing runtime dependency advisories are also outside
this task; do not run `npm audit fix --force` as part of tooling setup.

## Environment

| Variable                   | Default                   | Notes                                                      |
| -------------------------- | ------------------------- | ---------------------------------------------------------- |
| `NEXT_PUBLIC_API_BASE_URL` | `http://localhost:8080`   | Envoy gateway                                              |
| `NEXT_PUBLIC_RUN_ENDPOINT` | `/api/v1/submissions/run` | Custom-test execution; **not implemented yet** — see below |

## Screens → API

| Route                                   | Endpoints                                                                                                                                    |
| --------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `/` (dashboard)                         | `GET /api/v1/me`, `GET /api/v1/me/submissions`, `GET /api/v1/problems`                                                                       |
| `/problems`                             | `GET /api/v1/problems`, `GET /api/v1/tags`                                                                                                   |
| `/problems/[slug]` (workspace)          | `GET /api/v1/problems/{slug}`, `POST /api/v1/submissions`, `GET /api/v1/submissions/{id}` (polled), `GET /api/v1/me/submissions?problem_id=` |
| `/submissions`                          | `GET /api/v1/me/submissions`, `GET /api/v1/submissions/{id}` (row expansion)                                                                 |
| `/profile`                              | `GET /api/v1/me`, `GET /api/v1/me/submissions`, `GET /api/v1/problems`                                                                       |
| `/u/[username]`                         | `GET /api/v1/users/{username}/profile`                                                                                                       |
| `/settings`                             | `PATCH /api/v1/me/profile`, `POST /api/v1/me/avatar`, `PUT /api/v1/auth/password/change`                                                     |
| `/login`                                | `POST /api/v1/auth/{login,register}`, `POST /api/v1/auth/password/forgot`                                                                    |
| `/contests`, `/leaderboard`, `/discuss` | none — no service exists                                                                                                                     |
| `/design-system`                        | none — static design notes                                                                                                                   |

Types in [`src/lib/types.ts`](src/lib/types.ts) mirror the Go DTOs one-for-one; the
gateway's `{status, code, msg, data}` envelope is unwrapped in
[`src/lib/api.ts`](src/lib/api.ts).

## Derived data

The backend has no progress/statistics endpoints, so anything the prototype showed as a
stat is computed client-side from the caller's own submission history plus the problem
catalog ([`src/lib/progress.ts`](src/lib/progress.ts)):

- solved / attempted state on problem rows
- solved-by-difficulty bars, language usage, top topics
- streak, weekly activity, 52-week contribution calendar, milestones

Both feeds are cached in-module (60 s for submissions, 5 min for the catalog) and paged
at 100 items × 10 pages; past that the profile labels the count "last 1000".

## Known gaps vs. the prototype

These are backend limitations, not missing UI work. Nothing is mocked.

| Prototype feature                           | Status                                                                                                                                                                                                                           |
| ------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Run** (custom test execution)             | No endpoint. The button is wired to `NEXT_PUBLIC_RUN_ENDPOINT` and expects `RunResponse` from `src/lib/types.ts`; until that route exists it reports the gap in the Console tab. **Submit** runs the full judge and works today. |
| Runtime / memory per submission             | `GetSubmissionResponse` does not return `execution_time` / `memory_used` even though `entity.Submission` stores them — those columns are omitted rather than faked.                                                              |
| Per-test-case verdict breakdown             | The judge only returns a single status; the verdict panel shows the status, not a passed/total ladder.                                                                                                                           |
| Acceptance rate & solver counts on problems | Not in `ProblemResponse`; the table shows time/memory limits instead.                                                                                                                                                            |
| Leaderboard, discussions, editorials        | No services — the routes render an explicit "not available" state.                                                                                                                                                               |
| Rating history graph                        | Only the current `rating` scalar is exposed.                                                                                                                                                                                     |
| GitHub / Google sign-in                     | No OAuth in the auth service; the buttons were dropped.                                                                                                                                                                          |
| Bookmarks                                   | No endpoint.                                                                                                                                                                                                                     |

`time_limit` has no documented unit — the admin DTO caps it at 30 (seconds) while seeded
rows store `1000` (milliseconds). `formatTimeLimit()` reads values ≥ 50 as milliseconds.

## Gateway configuration

Envoy owns CORS, JWT verification and explicit API routing. See
[`envoy/README.md`](../envoy/README.md) for generation, verification and rollback.

## Notification inbox and realtime

The historical review disclosure is off by default. Set `NEXT_PUBLIC_NOTIFICATION_REVIEW_DETAILS=true` at build time only for an approved Community profile with the authenticated decision route. Each expansion fetches current authorized feedback.

Set `NEXT_PUBLIC_NOTIFICATIONS_ENABLED=true` before `npm run dev` or `npm run build`
to enable the existing header bell and inbox throughout the website. It defaults to
off; only the exact value `true` enables it. An explicit `enabled: false` on the
existing notification runtime prop overrides the build setting. This is a Next.js
build-time value: changing a running container's environment does not change its
browser bundle. The website Dockerfile forwards the build argument to the builder before the Next.js build.

Use a secure browser context with Web Locks and writable same-origin storage.
Before changing cookies, the Auth client must acquire the shared lock and read
back a fresh changing marker. If this fails, the request is blocked, including
refresh and logout. Restore browser permissions and retry the action explicitly.
If settlement fails after dispatch, reconcile with the server through `/me`
before showing private content again. Never replay the original mutation during
recovery. Storage contains an opaque change marker and supplies no identity.

For rollout, refresh all cooperating tabs onto the corrected writer bundle
before accepting cross-tab isolation. Verify that denying only the writer access
to storage stops logout before it reaches the gateway. Restore access, switch
accounts and verify the original tab clears feedback and closes its stream.
If the check fails, disable the notification and detail build flags together
and rebuild through the normal release path. Keep the Auth guard in place.

The bell, unread badge, paginated history and read buttons use one shared controller.
Read state is monotonic; the API has no mark-unread operation. Realtime uses a fresh
single-use ticket on reconnect, repairs history from REST and ignores old account
responses. Valid frames reset the consecutive-failure backoff; repeated failures
remain bounded. Loading, empty and safe retry/error states retain existing history
when possible. Historical moderation detail remains unavailable until its owning
adapter and access checks are integrated.

Codex1 owns final integration in PR #112; Codex2 owns deployment configuration.
Before enabling, the Notification backend and gateway must support these existing
contracts, preserving JWT/trusted identity and ticket validation:

- `GET /api/v1/notifications` (bounded page and limit)
- `GET /api/v1/notifications/unread-count`
- `PATCH /api/v1/notifications/{notification_id}/read` with `{"is_read":true}`
- `POST /api/v1/notifications/events/ticket`
- `GET /events/notifications?ticket=...` with SSE streaming and proxy buffering disabled

Use the existing `NEXT_PUBLIC_API_BASE_URL` for the gateway; production normally
uses same-origin `/api` and `/events`. This frontend change adds no migrations,
events, gateway registrations or backend feature flags. Enabling the client does
not establish backend readiness.

Smoke test against an enabled, integrated backend: sign in, open the bell and check
the unread count and history; load a second page; mark an unread notice read and
verify its count changes once. Create an owning notification and confirm the open
inbox updates. Interrupt the stream, restore it and verify current history with a
fresh ticket. Sign out and sign into another account while a page/read is pending;
the previous account's rows and count must disappear. With the flag off there must
be no Notification REST, ticket or SSE requests. Do not record ticket URLs.

## Contest journey

The existing **Contests** navigation opens the paginated catalog. Each round links
to `/contests/{id}` for schedule and registration, and
`/contests/{id}/standings` for refreshable pending/final results. Dates include the
viewer's timezone. Anonymous users receive a sign-in link that returns to the round.
Registration is shown only after its own authenticated read or successful write;
account/role/route changes cancel and discard obsolete requests. Public metadata
does not carry personalized registration state.

The client follows Codex5's PR116 `7e03f02a` Public wire appendix in
`openspec/changes/add-contests/contracts/contest-lifecycle.md` (on the backend branch).
It reuses `apiRequest`, cookies, no-store and existing errors. Catalog pagination is
`page`/`page_size`; problem IDs and revisions stay exact decimal strings. Production
calls the owning backend; unavailable routes show an honest retry state, never demo
rounds or fabricated rankings.

Backend/gateway dependencies coordinated in GitHub issue129:

- Public `GET /api/v1/contests`, `GET /api/v1/contests/{id}` and
  `GET /api/v1/contests/{id}/standings`.
- Authenticated own-user `GET /api/v1/contests/{id}/registration` and
  `POST /api/v1/contests/{id}/registrations` with exactly `{}`.

Codex5 owns Contest persistence/runtime, Codex1 owns shared gateway/integration
coordination, and Codex2 owns deployment. No new frontend environment setting,
migration, service registration or feature flag is required. Existing
`NEXT_PUBLIC_API_BASE_URL` points to the gateway; production uses the existing
same-origin convention. No gateway, CI/CD or infrastructure files change here.

Contest-aware submissions, reminders, global leaderboard and ratings remain
separate owner dependencies. The UI never submits a Contest attempt as practice,
reveals future problem IDs, or invents a finalized result. Problem statements and
testcases remain behind the Problem service's access rules. This is not a claim
that the backend is already deployed.

Smoke once the owning routes are registered: open Contests from the header, move
between pages, open a round, sign in and return, register once, reopen the round
and confirm registration, then open/refresh standings and observe pending/final
state. Switch accounts during a pending registration and verify that old success
does not appear for the new account. Missing routes should show unavailable with
retry. Browser/live-backend acceptance remains separate from response-double tests.

### Contest administration

Admins can open **Admin Console → Contests** to create a draft or reopen one by
its UUID. Creation selects four DSA problems through the existing admin Problem
search, or accepts exact decimal problem IDs. The chosen local start time converts
to UTC; the server owns eligibility and schedule confirmation. Creation captures
one UUID and payload. A failed response keeps that intent for identical retry or
the **Open draft** recovery link; a new draft is an explicit action.

The private draft page shows all selected IDs, supports title changes against the
returned revision, and requests schedule confirmation. A pending state or503 error
does not expose a fake public round. **View public contest** appears only after a
confirmed state. Private reads/actions are guarded for Admin and discarded after
account/route retirement. Public decoding still rejects drafts and future IDs.

This consumes the existing PR1167e03f02a admin contract: `POST /api/v1/admin/contests`,
`GET`/`PATCH /api/v1/admin/contests/{id}` and
`POST /api/v1/admin/contests/{id}/schedule`. There is no invented admin-list API.
No new frontend environment setting, migration, feature flag or deployment file;
Codex5 owns Contest runtime, Codex1 shared/gateway integration and Codex2 deployment.

Administration smoke once routes exist: sign in as Admin, create a draft with four
DSA problems, reopen it, edit its title, request scheduling, verify pending/503
does not claim confirmation, then open the confirmed public round. Retry an
uncertain creation and verify the original UUID/body is reused. Moderator/User
sessions must show forbidden without issuing admin operations. Live smoke remains
pending owning backend/gateway readiness; tests use response doubles only.

## Content tracks

Catalog, contributions and staff listings forward an optional exact track filter;
changing it resets the page. Creation remains DSA-only with fixed classification.
Staff premium fixtures, Hidden or mistakenly Published, provide inspection without
edit/delete/publish/hide/package mutation/Run/Submit controls. Backend policy remains
authoritative; no client-only Premium gate or teasers are introduced.

The interpreted track input is a BREAKING contract behavior shipped with the server
in the same release. New response fields are additive. Staff inspection metadata
must not be reused as learner submission authority. M1-04 must verify all primary,
secondary and derived access paths before replacing the temporary backend/storage
containment. `tests/content-tracks.test.ts` verifies both visibility states, positive
DSA controls, filter forwarding and page reset.

### Learning Library

The header **Library** opens `/library`, with track filters and server cursor
pagination. Open `/library/{id}` to follow a published roadmap, inspect node
prerequisites/progress and continue the owning recommendation. Node readings at
`/library/{id}/nodes/{node}` reuse the existing safe Markdown renderer, show
external HTTP(S) resources, and let signed-in eligible users mark reading done.
The home **Continue Learning** section lists followed roadmaps. Reading marks
refetch authoritative state; they never claim that practice was solved or that
a node is complete. Practice references stay exact strings without invented
problem slugs or unavailable Quiz routes.

This consumes Codex4 PR151's NON-BREAKING Learning API (initial45873510 plus
bounded identifier correction in issue1357643866276). Guests use
`/api/v1/learning/roadmaps`; signed-in views use `/api/v1/me/learning/roadmaps`
and `/api/v1/me/learning/continue`. Follow uses PUT `{followed:boolean}`;
reading uses POST `{}`. Authentication reuses the existing credential coordinator,
including its Auth-bound source, cookie lock and retirement behavior. Locked
readings omit content, retired account/route replies cannot update the view,
and current access/prerequisites are always enforced by the owning service.

There is no new environment variable, migration, flag or transport in this
frontend slice. Existing `NEXT_PUBLIC_API_BASE_URL`/same-origin gateway settings
apply. Codex1 retains Learning schema allocation/module enrollment and Codex2
retains the actual runtime, TLS and route registration. Backend/content PR151,
publication, owning practice facts/IDs and deployed acceptance remain incomplete;
unavailable endpoints display retry rather than sample roadmaps. Notification
remains unchanged and disabled until its separate secure runtime is ready.

Smoke after runtime registration and staff publication: Library → DSA roadmap →
reading; sign in and return, follow, mark reading, reload authoritative progress,
then open home Continue Learning. Verify prerequisites/premium denial without
content, account/route changes during pending requests, unavailable/retry and
empty catalog/follow states. A reading-only node may complete server-side; a
node with unsolved practice must remain incomplete after the reading mark.
This scenario is not a claim of live browser/backend acceptance.

### Staff Learning authoring

Moderator/Admin **Admin Console → Learning** supports blank or unpublished-template
creation and exact-ID lookup. `/admin/learning/new` creates a local draft;
`/admin/learning/edit/{id}` edits an authoritative definition (including valid
ID `new` without colliding with creation). Templates and RichText preview never
persist. Forms support ordered nodes, prerequisite selection, Markdown, exact
kind-sensitive practice references and external resources. DFS validation checks
bounded IDs, duplicates, unknown/self/cyclic dependencies and required/safe fields.

POST creates; PUT replaces with immutable path ID/track and explicit publication.
Save draft, Publish and Unpublish are distinct. Requests use the existing scoped
credential coordinator and no automatic mutation replay. Saved appears only after
authoritative GET; uncertain outcomes freeze editing and offer GET reconciliation.
401/403 or credential retirement removes privileged content. Same-account local edits
remain hidden until a fresh owning read authorizes recovery; account/role/route
changes or denial discard them. Suspended writes recover through GET without
mutation replay, and reconciliation is distinguished from confirmed save. The server retains
Moderator ownership/Admin authorization and all content access decisions.

Consumes Codex4 PR1510bbc8a62 strict JSON/bounded-ID contract. No new frontend env,
flag, migration, service, transport or route-registration file is introduced.
Codex1/Codex2 retain runtime/schema/module/TLS/gateway integration. No staff listing
endpoint or fake practice IDs/solved state is introduced. Notification stays off.

Design uses existing ui-ux-pro-max generation/searches mapped to current tokens in
`design-system/astracode/MASTER.md`, existing AdminShell/controls and safe RichText.
Actual local Next+Chromium captures at1440/1024/768/390 in light/dark verified no
viewport overflow, stacked editing/preview, keyboard focus2px and responsive
controls. Files: `/home/vantien/.cache/astracode/codex3-visual/`. These isolated
browser API fixtures are visual/source evidence, not deployed acceptance.

Smoke after registration: staff selects template → edits/reorders nodes and safe
preview → saves draft → reopens by ID → explicitly publishes → learner opens
Library/follows/reads/marks reading → sees authoritative Continue Learning. Verify
ownership denial, account retirement, uncertain-save reconciliation, unpublished
content protection and unsolved practice remaining incomplete.

### Contest ratings

The standings route composes an independent **Rating changes** section without
replacing the existing standings controller. It consumes Codex5 PR1560e0a0942
`add-elo-rating/contracts.md`: pending stays independent of final standings; an
applied empty pool succeeds; nonempty entries join a matching frozen standings
revision by canonical user UUID, preserving public row order. Old/change/new are
server values; the browser never calculates ratings or uses eligible rank as a
public join key. Your own verified Auth identity is labeled without inventing
other participant names.

Own `/profile` shows authoritative current rating and paginated history; Contest
participant links open `/contest-ratings/users/{uuid}` with the same visibility
checks. GET current/history use existing scoped credentials when signed in and
Guest behavior otherwise. Hidden/unavailable/retired responses remove old data;
there is no default1500 unless the owning API explicitly returns it. Revisions
remain exact decimal strings. No additional chart dependency is introduced.

Existing ui-ux-pro-max generation/Next.js/UX guidance informed compact semantic
tables, captions, signed deltas, theme colors,44px controls, bounded horizontal
scroll and focus. Page guidance is in design-system/astracode/pages. Local
Next+Chromium fixture captures at1440/1024/768/390 in light/dark live under
`/home/vantien/.cache/astracode/codex3-rating-visual/`; they do not establish
deployed acceptance. The existing standings table gets scoped minimum width
and header padding to prevent compressed mobile columns, with no controller edit.

No new environment, flag, service, migration or gateway file. Codex1/Codex2 retain
actual rating schema/native/visibility/routes/runtime activation. Public
`/u/{username}` now consumes canonical `profile.id` from accepted Auth185's
existing profile response and reuses ProfileRatings. An older deployed response
without a valid id shows rating unavailable; usernames and legacy profile.rating
never supply a fallback identity or rating. Codex5/Codex8 retain actual safe Contest statement
and paired official Submit DTOs; no practice fallback. Notification remains off.

Smoke after activation: final standings with pending rating → explicit refresh →
applied old/signed delta/new in public order → participant history link → page
next/previous; verify applied empty pool, hidden profile, unavailable API and
account/contest retirement. Existing live results PR147 stays independently
reviewable; no earlier PASS is reused for this increment.

### Contest participation workspace

`/contests/{contest_uuid}/problems/{exact_decimal_problem_id}` opens from the
existing Contest detail problem list. A verified current account and registered,
started, selected Contest context precede the owning safe statement GET. Retained
post-end statements remain readable; new attempts require the authoritative
running/submission capability. There is no practice statement or RunCode fallback.

The existing CodeEditor, language/settings toolbar, preferences, RichText and
actor-scoped draft hook are reused. Contest draft scopes include Contest UUID and
exact Problem ID, keeping numeric practice keys unchanged. Credential retirement
hides private content and requires fresh owning access before redisplay. Account,
role and route changes retire old responses and reset the operation binding.

Official Submit uses `/api/v1/submissions` with paired Contest/operation UUIDs.
Problem/Submission IDs retain exact int64 decimal identities; opt-in wire codecs
in the existing API transport preserve numeric JSON fields without changing other
clients. No priority or actor assertion is sent. An uncertain operation freezes its
source/language/UUID and offers only explicit original retry, including after end;
mutations never automatically replay. A paired POST receipt binds the verdict GET,
which correlates actor/problem/source and displays server-owned status/AttemptID,
runtime/memory and counts. Pending verdicts refresh serially while visible, stop
on terminal/error/retirement, and have manual refresh. No frontend judging or
standings calculation, private testcase data or unsafe generic numeric-ID route.
The frozen operation is held only in the mounted account/route session; this slice
does not claim cross-reload operation lookup or recovery.

Contracts: Codex8 PR167637c70cb and PR168e4396f6d,
`openspec/changes/add-contests/contracts/participation.md`; Codex5 lifecycle and
statement authorization. Codex1/Codex2/owners retain private registration, owning
schema, gateway route, consumer/producer and Judge activation. In particular register
GET `/api/v1/contests/{id}/problems/{problem_id}/statement` to Problem with verified
JWT headers; preserve the existing Submit/detail route and sanitization. No new
frontend environment variables, flags, dependency, migration or service; existing
`NEXT_PUBLIC_API_BASE_URL` or same-origin gateway applies. Notification stays off.

Smoke after real activation: register → wait for authoritative start → select
problem → read statement → choose language/code → Submit → server verdict →
standings → final/rating views once separately integrated. Exercise unavailable and
unauthorized statements, account/route changes, uncertain Submit → identical retry
(including post-end), read-only post-end access and no new submission after end.
Local browser response fixtures prove source/render behavior only, not deployed
backend acceptance, priority scheduling or runtime integration.

### Public profile rating isolation

The public profile retains its existing Hero, coding statistics and privacy note.
Current Contest rating/history uses only the successful owning Auth profile UUID
and independently rechecks rating visibility on every read. Profile success is
not an ongoing authorization grant. Canonical identity is never sent as a caller
credential, inferred from a username/search response or replaced with legacy
profile.rating. Only an explicit owning unrated response can display1500.

The existing credential coordinator scopes signed-in profile/stat reads; Guest
reads remain public. Profile/account/role keys and response scope ownership hide
old identity/rating data during route or credential retirement. No new provider,
lookup endpoint, rating component, environment variable, flag or migration. Old
deployments omitting id show honest unavailability until the normal Auth rollout.

Smoke after actual Auth and Contest rating readiness: open an eligible public
profile → authoritative current rating → history Next/Previous; switch viewed
profile/account or retire credentials during reads and verify prior rating data
disappears. Hidden profiles deny access, rating-service failure remains unavailable
and no legacy/default rating is synthesized. Local response fixtures are separate
from real staging evidence.
