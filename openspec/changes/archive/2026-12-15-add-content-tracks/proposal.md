Implements: F-02 | Addresses: NFR-D05, NFR-S03 | Follows: ADR-0005, ADR-0007, ADR-0011

## Why

M1-03 needs mandatory track classification before M1-04 entitlement readiness. Existing catalog and Submission history paths have no track checks; allowing premium judging now would retain premium metadata readable after staff credentials change.

## What Changes

- Add shared identifiers/validation in `pkg/` for exactly `dsa` and `beyond-leetcode`. Unknown, malformed and reserved `system-design` fail closed, including for staff; no teasers.
- Backfill all existing coding problems to DSA with a versioned Problem-owned Goose migration, preserving identity/content/visibility. Require track, with a two-value CHECK and an additional temporary DSA-only storage CHECK until M1-04. No premium seeding or runtime premium creation, including staff drafts.
- Preserve reviewed P1: omitted create input defaults to DSA; omitted filter means all caller-eligible tracks. Supplied empty/null/malformed/repeated values are invalid. Preserve reviewed P2: track is immutable; only otherwise authorized DSA mutations compare track and reject conflicts atomically, after existing ownership/visibility checks and premium mutation denial.
- **P3, technically accepted in Round 2**: reject Beyond LeetCode creation and all authoring mutations for every role. Deny public/User premium reads and learner Run/Submit for every role; internal admission metadata never authorizes premium judging. Staff inspection through existing privileged read paths is independently authorized and tested only against isolated synthetic fixtures.
- Add track fields/filtering to existing representations/catalogs, before count/pagination; use Redis v2 metadata with mandatory track and per-request authorization. Preserve DSA behavior, outbox and AttemptID handling.
- Include complete affected-operation contract drafts. Wire additions are **NON-BREAKING**; runtime coexistence is separately constrained. The newly validated formerly ignored `track` input changes meaning: conservatively classify that REST input tightening **BREAKING**, with coordinated website/server changes in the same PR/release under ADR-0005.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `problem-catalog`: classification, discovery, track-aware visibility, admission metadata and transitional Run/Submit denial criteria.
- `content-moderation`: narrowly qualify existing authoring/publication/testcase permissions for the transition; no new moderation lifecycle.

## Impact

Implementation scope: Problem migration/domain/application/ports/DTOs/repositories/cache, shared `pkg/` identifiers, additive protobuf response and Submission metadata validation, website track representation/filter and DSA authoring behavior. Submission persistence/history/Auth/JWT/refresh are not redesigned. Secondary Submission containment rests on DSA-only stored problems, immutable classification and zero premium admissions, with an explicit inventory prerequisite and stop-on-violation rule.

Authoritative refreshed `origin/develop`: `a395294d89933c96354ab38512609b1d08178a39`. PR #86 has now merged: ADR-0007 Accepted at `6a59b7329cc0ac7e539a339025ac58c3315c5c94` is present in this baseline. P1/P2, exact identifiers, migration/backfill, Redis v2 and filtering decisions were accepted by the independent Round 1 review; Round 2 accepted revised P3/rollout/compatibility and the access-matrix/handoff design. Independent Round 3 PASS at cc6b785 was accepted by Orchestrator, authorizing scoped implementation. See review-gate1-round3.md and acceptance.md; independent Gate 2 remains required. M0-14 remains an open draft and M1-06 remains an unmerged proposal. M0-04/M1-01/M1-02 archives remain satisfied.

Out of scope: full Premium/TrackAccess, entitlement claims, checkout/grant/revoke, System Design, quizzes, notification producers, contests, new infrastructure/flag frameworks, production configuration/deployment, canonical specs and product documents. No merge, archive or self-approval. See design's dedicated handoff/access matrix and review record for finding dispositions.
