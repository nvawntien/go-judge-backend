## MODIFIED Requirements

### Requirement: ED-09 Future promotion eligibility
When production promotion is enabled, a protected semantic tag SHALL identify the exact release that passed staging. Promotion SHALL require a designated maintainer's approval and preserve that release's source, image digests, configuration revision and migration artifact. The promotion flow SHALL block operations during a contest window. M0-13 SHALL exercise promotion eligibility without deploying production.

#### Scenario: Eligible production release
- **WHEN** a protected semantic tag references a release with matching successful staging evidence
- **THEN** eligibility verification resolves the same immutable release and its digests without rebuilding artifacts

#### Scenario: Unapproved or invalid promotion
- **WHEN** the selected digest lacks matching canonical staging evidence, the only evidence is a temporary-test rehearsal, the approval is missing or a contest window is active
- **THEN** the release cannot be promoted

#### Scenario: Standing owner approval for M0-13
- **WHEN** the reviewed protected-main implementation applies the owner's explicit standing M0-13 approval decision
- **THEN** `nvawntien` is the sole M0-13 reviewer/approver and may approve the milestone's PR merges, S2 delivery and read-only promotion eligibility
- **AND** runtime self-review requires an explicitly reviewed M0-13 semantic mapping, canonical source/bundle, S2 run/operation and trusted workflow context, without a tag-prefix or global bypass
- **AND** actual native Environment approval remains required, recorded as owner self-review without claiming independent approval, and owner PR merge exceptions retain their actual merge/review history
- **AND** this standing decision requires no repeated authorization for the same M0-13 approval exception; new release bindings still follow the existing reviewed publication and deployment process
- **AND** the M0-13 exception SHALL NOT authorize other releases
- **AND** canonical receipt, image, configuration, schema, smoke, contest-window and infrastructure security checks remain mandatory; no production deployment is authorized

#### Scenario: Explicit repository owner decision for production GitOps
- **WHEN** the designated authenticated repository owner approves the exact protected production eligibility job on current main, even as its initiator
- **THEN** the validator SHALL accept that native decision and record the run, reviewer and approval mode without claiming independent review
- **AND** a different designated reviewer SHALL remain eligible
- **AND** missing or conflicting approval, self-review by a non-owner and stale or mismatched evidence SHALL block promotion
- **AND** production Sync, content moderation, backup, rollback and public admission SHALL retain their separate controls
