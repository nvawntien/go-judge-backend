Implements: F-21 | Addresses: NFR-R04, D05–D09, S01–S03 | Follows: ADR-0005, ADR-0007, ADR-0009, ADR-0011, ADR-0014

## Why

Implement the integration vertical slice against the reviewed Foundation and permanent contracts.

## What Changes

- Assemble reviewed features without deferring Foundation tooling.
- Implement reviewed Auth private servers under Auth ownership review.
- Register public routes and shared frontend shell centrally.
- Run owned-stack and replica/session integration acceptance.
- Coordinate joint remote and managed-readiness evidence.
- Prepare reviewed runbooks/contract publication and per-child evidence mapping; publish canonical REST after actual staging and before archive.
- Complete pre-merge verification and Gate2 review packet; retain formal review/merge/staging/publication/archive/postmerge receipts as mandatory lifecycle gates.

Owner role: Central integration owner. No named assignment. All tasks remain unchecked; full Integration Gate 1/Apply unapproved. The Orchestrator separately authorized only the early I03 shared Auth credential source and its regression tests; see design/progress and ledger evidence.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `notification`: exclusive NC-01, NC-06, NC-09

## Impact

NON-BREAKING new Notification contracts; existing Auth public behavior, accepted events/ADRs and Submission SSE remain unchanged. See the permanent [program/ownership ledger](../../../docs/architecture/notification/program.md), [contracts](../../../docs/architecture/contracts/notification/README.md) and [onboarding](../../../docs/architecture/notification/onboarding.md). No runtime files or migrations are implemented by this proposal.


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

## Approved focused accounting interpretation

Independent ChatGPT review ofe9459e9313311f80b8821688e66f72264d32406d returned REQUEST CHANGES for
INT-R01/INT-R02. Orchestrator-approved I06/I07 interpretation is detailed in existing design/tasks: pre-merge evidence
completion permits requesting formal Gate2, while actual staged REST publication and all later operations
remain separately mandatory. Actual approval is recorded againstc9923797d259ff1ee820a8287dcd81b207bae0dd
[here](https://github.com/nvawntien/astracode/pull/112#issuecomment-7524707845). Focused affected-scope technical re-review remains required; full Integration Gate1/Apply is not granted.
No validator, task ID, delta requirement, contract byte, lifecycle receipt or Apply scope changes here.
