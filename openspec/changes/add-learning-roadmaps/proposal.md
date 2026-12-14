Implements: F-15 | Follows: ADR-0007

## Why
Learners need a deterministic next step through readings and mixed problem/quiz practice. Issue [#135](https://github.com/nvawntien/astracode/issues/135) tracks the authorized full Learning feature; this delegated worktree delivers its independent initial business slice while runtime dependencies remain separate.

## What Changes
- Supply original unpublished DSA foundations and Beyond LeetCode OS basics reading templates for M2-05/M2-11, with worked examples/self-checks and no invented live practice references; M1-12 practice content remains a separate dependency.
- Add one-level roadmap DAG validation, staff authoring, reading completion, trusted solved-item projection, per-user progress, follow and Continue Learning use cases.
- Apply existing shared TrackAccess on every content read and learner mutation; expose premium structure through an explicit safe teaser projection.
- Add an isolated Go module and deterministic tests with transactional repository ports.
- NON-BREAKING: add Learning HTTP contracts and handlers for public Guest reads, separate authenticated personal reads/progress, and staff authoring; no gateway, protobuf or event schema changes.
- Add simple paged catalog and actual unpublished DSA readings/OS basics authoring templates; no generic LMS.

## Capabilities
### New Capabilities
- `learning-roadmap`: flat DAG roadmaps, mixed practice completion, safe access and next-node recommendations.
### Modified Capabilities
None. No canonical learning-roadmap specification exists on the base.

## Impact
Writes only new `services/learning/**` and this change folder. ADR-0007 assigns future storage to `learning_db`. Add the owning executable and non-root packaging around existing NewServer with loopback health/readiness; no auto-seeding or publication. No shared workspace, Auth, Problem, Quiz, deployed gateway or frontend changes. Runtime composition requires verified owning schema and gateway TLS identity. The schema remains an unnumbered candidate. Event/backfill, migration allocation, deployment and client work remain incomplete; no listener is activated or full F-15 delivery claimed.

## Interactive roadmap increment

Use the existing DAG for a connected learner tree and a staff preview. Keep
eligibility, recommendations, reading and practice credit with their owners.
Compose the existing practice evidence option with Contest in one Submission
runtime. The protected Contest deployment remains independent.
