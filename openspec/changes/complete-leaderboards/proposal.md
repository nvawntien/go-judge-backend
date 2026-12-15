## Why

Global results are missing. A single practice board can currently combine different testcase revisions.

## What Changes

- Rank public accounts by applied Contest ELO, earned XP or unique solved problems. Include the viewer's eligible place.
- Compare measured practice attempts within one recorded Judge dataset and language, with independent fastest and lowest-memory ordering.
- Leave Contest standings and rating calculation unchanged.

## Capabilities

### New Capabilities
- `global-leaderboard` — public paged results and an authenticated personal place.

### Modified Capabilities
- `problem-leaderboard` — compatible measurement groups and selectable ordering.

## Impact

NON-BREAKING optional order query and gateway allowlist, additive global routes, private Auth visibility lookup, owner reads, and website. No schema or event change.
