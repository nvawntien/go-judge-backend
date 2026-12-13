Implements: F-21 | Addresses: NFR-R04, D05–D09, S01–S03 | Follows: ADR-0005, ADR-0007, ADR-0009, ADR-0011, ADR-0014

## Why

Implement the realtime vertical slice against the reviewed Foundation and permanent contracts.

## What Changes

- Issue/verify Notification tickets through shared session policy.
- Implement coherent snapshot and durable version polling.
- Implement bounded SSE output and cleanup.
- Build deterministic reconnect and two-replica fixtures.
- Verify authorization transition/concurrency acceptance.
- Publish visibility/resource evidence and Gate 2 packet.

Owner role: Member C — Realtime. Assignments are tracked in the linked GitHub Issue, not architecture documentation. Actual task status belongs to the owning member PR. Child Gate1/Apply and the standing local scope are recorded in the program policy; no task completion or lifecycle approval is inferred here.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `realtime-updates`: exclusive NTF-RT01, NTF-RT02, NTF-RT03

## Impact

NON-BREAKING new Notification contracts; existing Auth public behavior, accepted events/ADRs and Submission SSE remain unchanged. See the permanent [program/ownership ledger](../../../../docs/architecture/notification/program.md), [contracts](../../../../docs/architecture/contracts/notification/README.md) and [onboarding](../../../../docs/architecture/notification/onboarding.md). No runtime files or migrations are implemented by this proposal.

## Assignment and review tracking

[Issue98](https://github.com/nvawntien/astracode/issues/98) records the actual member/task allocation.
[design.md](design.md), [tasks.md](tasks.md), and [progress.md](progress.md) are the implementation sources.
Gate1 is an actual child draft PR under Team Workflow; no committed review packet or status string supplies approval.
The approved limited DEV-READY exception is described in design.md; it changes neither this child's approval status nor its behavioral requirements.
