## Why

The baseline retains practical security and usability checks while longer capacity and reliability characterization needs a separately tracked scope.

## What Changes

- Characterize sustained resource use and query behavior using the original M0-14 criteria.
- Assess overload, rotation, backpressure, clock assurance and lifecycle permutations where justified.
- Preserve existing safeguards and historical outcomes. No production behavior change is implied.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `observability`: deferred reliability and capacity characterization.

## Impact

Depends on the observability baseline, approved local resource windows and separately authorized staging operations. See the baseline `rebaseline.md` for original criteria, evidence, triggers and risks.
