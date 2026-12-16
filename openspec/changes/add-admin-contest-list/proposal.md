Implements: Contest Administration Polish | Follows: ADR-0007

## Why
Administrators managing contests currently have no server-backed listing of private unscheduled drafts and must paste a raw Contest UUID to reopen a draft. Additionally, uploaded user avatars in MinIO return 403 until a narrow object-read policy is applied to `avatars/users/*`.

## What Changes
- **NON-BREAKING HTTP & Gateway Contract Addition**: Add `GET /api/v1/admin/contests` (`page`, `page_size`, `Admin` role required) to `contest-service`, `docs/architecture/contracts/openapi/contest.json`, and `envoy/routes.json` (`feature: "contest"`). Returns paginated managed contest views including private drafts (`draft`, `scheduling`) and confirmed rounds (`upcoming`, `running`, `reconciling`, `finished`), while keeping `GET /api/v1/contests` strictly limited to confirmed public schedules.
- Update the website Contest Management console (`/admin/contests`, `/admin/contests/new`, `/admin/contests/[id]`) to list drafts, upcoming, running, and completed contests directly from `GET /api/v1/admin/contests` with a structured 4-step authoring workflow and secondary UUID lookup utility.
- Ensure `auth-service` configures a narrow `s3:GetObject`-only bucket policy on `arn:aws:s3:::avatars/users/*` (no `s3:ListBucket`, no write permissions, no access to private `testcases` storage) so uploaded avatars resolve cleanly via the gateway `/avatars/` route.

## Capabilities

### Modified Capabilities
- `contest-administration` adds administrator contest and private draft listing without weakening non-admin isolation or public pre-start containment.

## Impact
No database schema migration is required (`contest-service` remains at schema version 1, `auth-service` remains at its existing schema version). Envoy route inventory (`ROUTES.md`) and staging contest gateway profile pick up the `NON-BREAKING` `GET /api/v1/admin/contests` route.
