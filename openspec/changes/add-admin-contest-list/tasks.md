## 1. Owning Backend & Gateway Contract (NON-BREAKING)

- [x] 1.1 Add `ListAdmin` to `contest-service` `ReadStore`, `Queries`, Postgres `Store`, and `admin.Handler.ListContests` (`GET /api/v1/admin/contests`).
- [x] 1.2 Document `GET /api/v1/admin/contests` in `docs/architecture/contracts/openapi/contest.json` and register it in `envoy/routes.json` + `envoy/ROUTES.md`.
- [x] 1.3 Configure narrow `s3:GetObject` bucket policy on `arn:aws:s3:::avatars/users/*` in `services/auth` `avatarStorage.ensureBucket` with unit tests.

## 2. Website Contest Management & Verification

- [x] 2.1 Upgrade `/admin/contests` to display Contest overview, Drafts, Upcoming, Running, and Completed tabs from `GET /api/v1/admin/contests`, while keeping UUID lookup as a secondary utility.
- [x] 2.2 Upgrade `/admin/contests/new` into a structured 4-step authoring workflow preserving idempotent retry and four-DSA-problem validation.
- [x] 2.3 Verify `services/contest`, `services/auth`, Envoy parity tests, website Vitest suites, and `openspec validate --all --strict`.
