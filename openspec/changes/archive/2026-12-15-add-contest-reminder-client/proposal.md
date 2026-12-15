Implements: F-21 | Addresses: NFR-R04, D05–D09, S01–S03 | Follows: ADR-0005, ADR-0007, ADR-0009, ADR-0011, ADR-0014

## Why

Implement the reminder vertical slice against the reviewed Foundation and permanent contracts.

## What Changes

- Freeze and generate reviewed Contest native response/state contract first.
- Implement same-attempt authorize/resolve/report recovery.
- Implement logical aliases and independent channel coordinator.
- Implement local in-app transaction recovery/deadline barrier.
- Verify typed outcomes and durable native recovery.
- Publish client-ready and M2-01 joint acceptance handoff.

Owner role: Central authorization owner. No named assignment. All tasks remain unchecked; Gate 1/Apply unapproved.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `notification`: exclusive NC-08

## Impact

NON-BREAKING new Notification contracts; existing Auth public behavior, accepted events/ADRs and Submission SSE remain unchanged. See the permanent [program/ownership ledger](../../../../docs/architecture/notification/program.md), [contracts](../../../../docs/architecture/contracts/notification/README.md) and [onboarding](../../../../docs/architecture/notification/onboarding.md). No runtime files or migrations are implemented by this proposal.


## Approved proposal branch and review boundary

The Orchestrator explicitly approves a proposal-only branch from immutable DEV-READY
`ba3a36e152b8cfcfe0026142f94ea280f544c0fb` while develop lacks the Notification program/validators.
All eight inherited change packets and52 task IDs remain; inherited Foundation is disclosed in the
develop-targeting draft PR and is not approved for merge through this child. Only this child's current
planning/contracts are imported from `ac3026d7517d551c493c491a499d15dba9a226d6`.
Normal non-destructive own-branch maintenance adds already-merged develop55d86739 and the reviewed
shared CI sources3e16d2f0/689c46e1, with separate provenance. Feature proposal scope is exactly this
change directory; maintenance base `06cd615e8dee0a5a31d4b7be674aff8e7f4a1c5d` contains no R10 or member feature imports.
No Gate1, Apply, dependency exception, managed activation or lifecycle approval is supplied by branch preparation.
