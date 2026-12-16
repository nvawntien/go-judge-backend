## Context

Build on merged PR132b5374293 and the existing AdminShell/AdminStates/roles, apiRequest, adminProblemApi and website styles. Codex5's confirmed contract at7e03f02a defines create, private GET/PATCH by UUID and schedule; no admin collection-list operation exists. No architecture change to docs/codebase/ARCHITECTURE.md or cross-service ownership.

## Implementation

Codex3 owns app/admin/contests/**, features/contests/admin/**, matching tests and one AdminNavigation entry/title hunk, coordinated in issue1297624943362. Codex4/7 retain Membership/Community/Quiz and shared Auth. Existing console guards plus feature-level exact Admin checks prevent non-admin client requests; server authorization remains authoritative.

Use the existing feature decoder with an explicit private-read mode for four selected problem IDs and draft/scheduling states. Public decoding remains unchanged, including draft and future-ID denial. Preserve UUID and decimal-string int64/revision validation. Private data stays component-local and is cleared by owner/route lifetime; no localStorage or other cache.

Create sends exactly contest_id/title/starts_at/problem_ids. Four distinct positive decimal IDs; title1–200Unicode characters; local datetime converts to UTC, while the server owns scheduling eligibility. Search the existing admin Problem API restricted to DSA; unsafe numeric search IDs are not selectable, and exact manual decimal IDs remain supported. Capture one UUID/payload per create intent. Failure keeps that intent frozen for identical retry or private GET recovery; starting another draft is explicit, never an automatic second create.

Private detail supports title PATCH with expected_revision and POST schedule with expected_revision. Preserve stale-revision errors and pending/503 states; public navigation appears only for a confirmed state. No reservation substitute, invented admin-list endpoint or Contest/practice submission fallback. Respect all current backend limits and contracts.

## Verification and docs

Existing Vitest covers create/search/open/edit/schedule flow, exact IDs/revisions, duplicate suppression/idempotent retry, role/owner/route retirement, public/private decoding separation and unavailable/conflict states. Run existing baseline/full checks, frontend typecheck/lint/format/build, gateway client and strict OpenSpec. Update website/README.md and progress.md; no new deployment configuration or infrastructure tests.
