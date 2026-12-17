## Why

The repository owner can approve the protected Production environment, but the GitOps validator rejects the decision when the owner submitted the staging evidence.

## What Changes

- Recognize explicit native owner approval for the production GitOps job and record the approval mode.
- Preserve independent reviewer eligibility and all other release checks.

## Capabilities

### Modified Capabilities

- `environment-delivery` — ED-09 production eligibility.

## Impact

NON-BREAKING. Only release tooling and its audit record change. No application, image, database, API, event, environment protection or moderation changes.
