## Why

Show earned progress and consecutive active UTC days on the learner profile for F-07 and F-08. Separate these rewards from competitive rating.

## What Changes

Learning records verified successful attempts, awards first-solve XP and calculates current and longest streaks. Include contest solves using the same problem identity. Contest participation counts toward active days.

## Capabilities

### New Capabilities
- `gamification` covers experience, level and active-day streaks.

### Modified Capabilities

None.

## Impact

Learning owns a forward-only migration, ingestion and reads. Owner evidence must include trustworthy occurrence time and difficulty before activation. Profile integration uses a bounded aggregate with no private exercise details.
