## Why

F-04 needs measured per-language practice leaderboards and runtime and memory comparisons after acceptance.

## What Changes

Show an authenticated top 20 per problem and language. Compare a selected personal acceptance against other solvers. Read current Judge measurements in Submission and check visibility through Auth and Problem.

## Capabilities

### New Capabilities

- `problem-leaderboard` covers public identity display and private comparisons.

### Modified Capabilities

None.

## Impact

Submission Gin, application and PostgreSQL read adapters, Auth public identity lookup, existing authenticated gateway and website. No schema or event changes.
