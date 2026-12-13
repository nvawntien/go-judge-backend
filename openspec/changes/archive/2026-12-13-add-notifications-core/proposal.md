Implements: F-21 | Addresses: NFR-R04, D05–D09, S01–S03 | Follows: ADR-0005, ADR-0007, ADR-0009, ADR-0011, ADR-0014

## Why

Contributor-executable Foundation: module/CI, migration harness, shared authorization/offset/native interfaces and A/B/C probes before feature code.

## What Changes

- Register Notification module in repository verification and required CI immediately.
- Create reviewed owning schema/entities and migration startup contract.
- Implement shared Actor/session/visibility and exact ticket-claim primitives.
- Provide transactional effect/disposition and contiguous partition frontier infrastructure.
- Freeze shared native DTOs and reviewed generation tooling before clients.
- Publish deterministic doubles and executable A/B/C contract probes.
- Register migration/owning-DB harness and slice test commands.
- Wire disabled service composition and core contract/CI checks.
- Publish F-READY candidate evidence and lifecycle publication recipe.

Owner role: Central Foundation owner. No named assignment. Foundation-only Gate 1/Apply approved at a354bac37ce7df7d97c6add5e12407d38d73b90a; task completion requires actual evidence.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. Structural foundation/refactor only; `skip_specs: true` is explicit. No new user behavior or public feature is enabled.

## Impact

NON-BREAKING new Notification contracts; existing Auth public behavior, accepted events/ADRs and Submission SSE remain unchanged. See the permanent [program/ownership ledger](../../../../docs/architecture/notification/program.md), [contracts](../../../../docs/architecture/contracts/notification/README.md) and [onboarding](../../../../docs/architecture/notification/onboarding.md). The reviewed proposal is now in authorized Foundation-only Apply; no member feature implementation or activation is included.
