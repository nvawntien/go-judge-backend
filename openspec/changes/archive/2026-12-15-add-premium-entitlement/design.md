## Context

ADR-0007 §4 and §4.1 already decide propagation and TrackAccess. `pkg/contenttrack` supplies exact track identifiers; M1-03 currently denies all premium admission and storage. Existing Auth claims have no entitlement. See docs/codebase/ARCHITECTURE.md, FLOWS.md and DATA.md. Reuse merged M1-03 rather than its platform-only PR92 follow-up.

## Goals / Non-Goals

Deliver a reusable deterministic contract first, then complete Auth membership and content enforcement in small reviewed slices. Preserve independent authorization and safe default denial. No remote Auth request on each synchronous content read, payment system, new service, generic policy engine or reserved track.

## Decisions

The first slice adds `contenttrack.TrackAccess(track Track, role rbac.Role, premiumUntil time.Time, now time.Time) Access`. Results are `Full`, `Teaser` and `Denied`; the zero value is Denied so missing/default results cannot authorize content. Guests use the empty role; supported signed-in roles use existing rbac constants. An unsupported nonempty role denies access. Validate track and role before staff access. A User requires a nonzero expiry strictly after now. Anonymous inputs never acquire entitlement from an expiry. Use explicit now for deterministic boundary tests, never a global clock or cache.

This API is NON-BREAKING and introduces no wire/schema/gateway changes. `Full` concerns entitlement only. `Teaser` never authorizes a full read or execution. Callers must use an explicitly safe metadata projection or deny. No existing caller is switched by the first slice.

Auth owns nullable premium_until. Codex1 allocated Auth00002 (issue124 decision7623878427); Codex9 confirmed the User/JWT/refresh/public-router single-writer boundary (7623888761). Directory's historical unpromoted00002 candidate must become a separately reviewed00003 successor. Persist grants/revocation and an append-only audit in the same row-locked Auth transaction. Fixed duration is30days/720h; renewal from max(now,current expiry) is agreed in the Auth handoff. Per-actor request UUIDs bind target/action so ambiguous retries cannot add another extension. Replayed checkout issues from the current account, never the historical audit expiry. Refresh reads the already-loaded account and checkout returns new credentials, as ADR-0007 requires.

Before changing gateway/proto/event contracts, add explicit NON-BREAKING or BREAKING drafts for that slice and coordinate with the owners. The existing header trust boundary must strip client-supplied premium claims. Background consumers needing current entitlement use Auth APIs; this helper does not turn unverified identity into trusted claims.

Content owners inventory full/secondary reads and Run/Submit first. Only after the complete matrix passes may an owning migration remove the DSA-only CHECK and current premium guards. The owning content delta specs must be added before changing M1-03 behavior. Existing author access, moderation, visibility and testcase secrecy remain independent.

## Risks / Trade-offs

- Stale signed credentials after revoke → preserve ADR-0007's next-refresh/access-lifetime bound and existing immediate session invalidation.
- A teaser helper mistaken for full authorization → explicit denied zero value, exact full comparison, documented independent checks and negative tests.
- Concurrent feature ownership → no Auth/Problem/shared deployment file edits before coordination; publish the shared API early.

## Migration Plan

First slice requires no migration, configuration, service registration, feature flag or deployment change. Keep runtime premium disabled. Subsequent Auth and Problem migrations are versioned in their owning services, with ordering agreed by Codex1. Do not infer production readiness from the pure helper.

## Documentation impact

Publish the shared interface here with its tests and PR handoff. At runtime completion update existing codebase Auth/Problem/Submission and website documentation and contract index; never directly edit canonical specs. PR92's infrastructure work stays with Codex2.

## Practice entitlement integration

The NON-BREAKING ProblemService.GetProblem request adds optional int64
actor_premium_until at field 4. Only Submission supplies it from the verified
Auth context, as UTC Unix seconds. Zero represents no paid expiry. Absence
identifies a legacy caller which can only request DSA. Invalid values never
grant access. Staff roles retain TrackAccess precedence but may not bypass
visibility. The response contains the owning classification and no credentials.
Problem checks the caller after metadata lookup, including cache hits, and
Submission checks the returned classification against the current clock before
execution or durable effects. Neither caches an entitlement decision. Existing
Contest-specific admission and immutable snapshots do not use this RPC.

NON-BREAKING protected GET routes /api/v1/me/problems/{slug} and
/api/v1/me/quizzes/{quiz_id} reuse the existing detail responses with
no-store and verified identity. Public detail routes remain Guest reads.
Only safe published metadata is eligible for a locked catalog projection.
The DSA-only storage constraints remain until secondary paths and history
are covered and both services are compatible.

The same NON-BREAKING response adds premium_access_checked (bool, field 7).
Problem sets it only after checking an entitled premium request. An old
response defaults to false and cannot authorize premium execution, even for
staff. This per-call indication is never stored in shared metadata caches.

### Practice references and evidence (NON-BREAKING)

PracticeCatalog.Reference adds track at field 3 and Availability echoes the
matched track at field 2. Omitted track means DSA only. Learning refuses a
Premium reference unless Problem affirms the exact same track and publication
status. Legacy clients and servers retain their existing DSA behavior.

The existing submission.judged and quiz.answered shapes and topic mappings
remain unchanged. Both owners may emit the supported beyond-leetcode track
for ordinary practice after the consumers are upgraded. Contest admissions
and their verdicts remain DSA-only. Only successful, non-Contest activity
backed by the authenticated owner history qualifies. Retain the same event
and original attempt identities during replay. Enable writers after readers.

### Secondary Submission reads (NON-BREAKING)

The private detail, listing and stream-ticket reads use Submission's
immutable practice_track. Null is a retained legacy DSA or Contest record.
Only the active practice schema writes classified submissions. The signed
stream ticket adds an optional paid access deadline. A learner ticket is
capped at that deadline and an open stream stops before any subsequent
event. Existing DSA ticket semantics and ownership checks stay in force.

The explicit Beyond LeetCode catalog filter returns only published title,
slug, ID, difficulty and track in the existing list envelope. The default
list stays DSA-only. Search applies only to title and slug. Tag filters
return no premium rows to prevent disclosure by counting guesses. The
protected detail endpoint makes its own entitlement decision.
