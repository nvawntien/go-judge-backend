## Why

Current Auth booleans cannot prove past rating eligibility. M2-03 needs an Auth-owned account-state history with an honest enrollment boundary and immutable exact-request evidence; older cutoffs must remain unknown.

## What Changes

Add candidate-only state journal and bound account snapshot store; keep all active migrations/versions unchanged until Codex1 coordinates promotion and grants. Journal actual INSERT/state UPDATE/DELETE atomically via owning database triggers. Baseline existing accounts at actual enrollment database time,never account creation time. Snapshot all canonical requested accounts at the authoritative cutoff in one coherent owning observation and persist/recover exact bindings. This supplies only the ACCOUNT component of existing RatingEligibilitySource,not disqualification/F22 proof or full rating completion.

## Capabilities

### New Capabilities
- `account-state-history`: Observed Auth state history and immutable bound account evidence.

### Modified Capabilities
None.

## Impact

New Auth domain/application/reader/tests and candidate SQL only; no existing User/Membership writer,active migration,proto/event/gateway/platform edit. Existing current visibility is separate PR165. Exact request reuses PR156 ContestID/RatingInputID/Submission SnapshotID/cutoff/full canonical participant set. Issue129 coordinates schema/version,private registration and non-Auth evidence owners.
