Follows: ADR-0007

## Why
Profile statistics already exist, but four independent reads can disagree within one response when a rejudge or submission commits between them. Reuse the accepted aggregates and fix that actual owning consistency defect.

## What Changes
- Return all existing statistics fields from one owning read snapshot.
- Fail without aggregate feedback when the snapshot cannot complete or an unverified enclosing transaction prevents that guarantee.
- Preserve existing totals, distributions, UTC window, DTO and Auth visibility rules.
- NON-BREAKING public contract: no schema, route, proto, event or configuration change.

## Capabilities
### New Capabilities
None.
### Modified Capabilities
- statistics: require internally coherent aggregates during concurrent owning changes.

## Impact
Submission PostgreSQL aggregate repository and focused tests only, plus docs/codebase/FLOWS.md. Existing self/public use cases, Auth resolver, shared contracts and owners are unchanged. No new abstraction/service/tooling or additional gate. Problem Leaderboard ranking, Auth/account changes, UI, full roadmap expansion, infrastructure and deployment are outside this increment. User P3 scope and Issue145 authorize implementation without a new routine approval.
