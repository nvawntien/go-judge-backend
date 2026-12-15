Implements: F-16 | Follows: ADR-0007

## Why

M1-03 already classifies content but deliberately disables premium content. M1-04 must supply one shared access decision and Auth-owned simulated membership before premium content owners can safely enable their features.

## What Changes

- Implement the existing ADR-0007 TrackAccess contract in `pkg/contenttrack`, reusing the two existing identifiers; unknown tracks deny access even to staff.
- Add Auth-owned 30-day membership, admin grant/revoke and mock checkout, with exact expiry and current entitlement on refresh. No payment provider.
- Propagate trusted entitlement through credentials and sanitized gateway identity; supply corresponding membership UI.
- Replace M1-03 containment only after primary and secondary content access checks and safe teaser projections pass the access matrix. Preserve independent authentication, ownership, publication and contest visibility rules.
- Deliver the shared contract as the first independently mergeable slice. Later runtime changes retain the existing review and contract coordination procedures.

## Capabilities

### New Capabilities

- `membership`: shared access decisions, simulated entitlement, expiry and safe locked content.

### Modified Capabilities

- `identity-session`: current entitlement in credentials and refresh after mock checkout.

## Impact

Codex4 owns this change under the December 11 final-sprint assignment and explicit implementation directive. Codex9 coordinates Auth files; Codex1 coordinates shared contracts/migration numbers; Codex7 and Codex8 consume TrackAccess; Codex2 owns deployment and PR #92's staging follow-up. M1-03 source from merged PR #87 is reused, not reimplemented. No edits to PR #92 platform code, canonical specs, production configuration or other owners' files without coordination.

First slice changes only shared code, its tests and this change folder. Gateway/event/protobuf/schema changes require an explicit classified contract in a later slice before editing those surfaces. Real payments, reserved System Design support, notification producers and a generic learning engine are out of scope.
