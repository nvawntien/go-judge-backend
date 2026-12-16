Implements: F-18 | Addresses: NFR-S02, NFR-S03 | Follows: ADR-0007

## Why
Learners need feedback on architecture choices that cannot be judged with stdin and stdout.

## What Changes
Add Premium diagram practice, reviewed contributions, an authored roadmap, human grading, private feedback and score-based XP. Reuse existing paid quiz authoring and grading. Exclude automatic grading, code execution and external mail.

## Capabilities

### New Capabilities
- `system-design-review` covers studio, submissions and grading.

### Modified Capabilities
- `learning-roadmap` supports scoped design practice.

## Impact
Learning owns its new Goose step. Envoy, the website, Inbox integration and release selection require coordinated enablement.
