## Context
`GET /api/v1/contests` filters `WHERE c.current_revision IS NOT NULL`, intentionally excluding unscheduled drafts from public discovery. Because no admin list endpoint existed, `/admin/contests` forced administrators to remember and paste a Contest UUID.

## Goals / Non-Goals
- **Goals**:
  - Expose `GET /api/v1/admin/contests` (`page`, `page_size`) behind existing `requireProtectedAccess`, `requireCanonicalClaims`, and `requireAdmin` guards in `contest-service` and Envoy (`feature: "contest"`).
  - Return `CatalogRead` items serialized with `handler.ContestView(view, true, h.protectedReady)` inside a repeatable-read read-only transaction ordered by effective start timestamp (`COALESCE(confirmed_start, draft_start) DESC, c.id`).
  - Configure narrow `s3:GetObject` on `arn:aws:s3:::avatars/users/*` in `auth-service` `ensureBucket` without granting bucket listing or touching private `testcases` buckets.
- **Non-Goals**:
  - No schema DDL or migration version bump.
  - No relaxation of public `GET /api/v1/contests` pre-start problem containment or moderator exclusion from admin contest endpoints.

## Decisions
- **Contract classification**: `NON-BREAKING` additive `GET /api/v1/admin/contests` operation on an existing path `/api/v1/admin/contests` (which already serves `POST /api/v1/admin/contests`).
- **Isolation**: Non-admin callers (including Moderators and Guests) continue to receive `403`/`401` at both Envoy and `contest-service`, and the website dispatches `GET /api/v1/admin/contests` strictly when `user.role === 'admin'`, discarding stale responses on account or route retirement.
