Implements: F-09 | Follows: ADR-0005, ADR-0007, ADR-0011, ADR-0014

## Why

Notification needs durable Contest-owned evidence that a reminder is eligible and that an attempt can proceed. The first M2-01 slice establishes that authority from the same schedule and registration records Contest will use for its lifecycle.

## What Changes

- Establish Contest identity, immutable confirmed schedule revisions, and durable registration identity and eligibility. Schedule confirmation depends on authoritative Problem reservation evidence.
- Implement the three transport-independent ADR0014 operations and durable decision, grant and outcome recovery.
- Plan the Contest-owned scheduler and producer for normal and catch-up reminders using the permanent event contract and shared relay.
- Complete the owner-assigned M2-01 journey: contest management, DSA selection and confirmed scheduling, registration/participation, recoverable submission admission, attempt-aware judged projection, reconciled standings, completion and usable frontend. Reuse Problem, Submission, Judge, Auth and shared outbox interfaces.
- Follow with M2-02 live standings and M2-03 rating after the core contracts stabilize; rating completion remains separate from standings completion. Notification delivery stays disabled until its actual prerequisites pass.

## Capabilities

### New Capabilities

- `contest` covers authoritative schedule and registration state, reminder obligations and attempt authority.

### Modified Capabilities

None. The existing Notification consumer requirements still apply.

## Impact

Contest owns the new source and candidate persistence in its own boundary. Notification consumes the existing event and later the approved private native protocol. The canonical M1-03 and M1-10 dependencies remain in force for full M2-01. Historical bounded early Apply evidence remains scoped to its original source. The owner final-sprint assignment authorizes the full Competition stream; service contracts and migration allocation remain coordinated with Codex1, and deployment remains Codex2-owned.
