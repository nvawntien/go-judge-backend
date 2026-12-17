## ADDED Requirements

### Requirement: ED-11 Track-aware content inventory checkpoint
For a track-aware content release, managed activation SHALL withhold serving and judging authorization after owning migration verification until quiescent separate owning inventories and independently reviewed provenance pass for the exact operation, release, configuration, database identities, owning versions and current node identities. The checkpoint SHALL include soft-deleted content and every historical submitted content identity/title association. Unknown, incompatible, stale or unverified evidence SHALL stop activation with a visible recovery condition; neither default classification nor staff identity constitutes provenance. The independent decision itself SHALL approve a fresh challenge and the exact current operation, environment, release and final snapshot/provenance tuple through the protected independent-review/operator boundary. Continuous authoritative write containment SHALL persist from final exports through first serving admission; file hashes alone SHALL NOT establish current database quiescence. Existing approvals, the ten-minute activation deadline, leases, contest rules and recovery boundaries SHALL remain authoritative. Compatible fallback or explicitly reviewed forward recovery SHALL satisfy existing admission checks without schema downgrade.

#### Scenario: Quiescent compatible content inventory
- **WHEN** old writers have exited and the current operation's owning inventories match independently reviewed DSA provenance and the approved schema constraints
- **THEN** the system records a bound inventory PASS before admitting any serving or judging process

#### Scenario: Imported or unknown historical association
- **WHEN** a historical association identifies premium or unknown content, lacks independent provenance or cannot be resolved to an inventoried identity
- **THEN** activation stops before serving admission and retains history without reclassification, deletion or sanitization

#### Scenario: Soft-deleted content lacks provenance
- **WHEN** a soft-deleted content identity or its historical association has no reviewed provenance
- **THEN** it blocks activation in the same way as active content

#### Scenario: Missing or altered protection definitions
- **WHEN** required owning constraint definitions, validation state, database identity, schema history or release catalog cannot be verified
- **THEN** no content-inventory success or serving authorization is issued

#### Scenario: Stale or replayed inventory approval
- **WHEN** proof belongs to another operation, release, configuration, node boot, owner snapshot or database
- **THEN** the system refuses it and requires fresh quiescent exports and independent review

#### Scenario: Poller skips the content gate
- **WHEN** a rollout caller directly requests serving or judging authorization without the current verified inventory result
- **THEN** the separate permit authority denies admission regardless of caller order or a supplied success flag

#### Scenario: Approval expires during content review
- **WHEN** the operating window, operation deadline, lease or current node identity becomes invalid while evidence is pending
- **THEN** admission remains closed, existing permissions are revoked and recovery requires a new exact approval without deadline extension

#### Scenario: Identical bytes do not authorize a new challenge
- **WHEN** a prior approval references identical snapshot and provenance bytes but a different current challenge or operation
- **THEN** the decision is rejected and a new independent current-challenge approval is required

#### Scenario: Installer is not an independent reviewer
- **WHEN** approval is self-authored by the installer or requester, lacks a designated independent source, was edited or cannot be verified
- **THEN** installation cannot convert it into inventory authority and no serving permission is issued

#### Scenario: A writer attempts mutation during review
- **WHEN** runtime, migration, recovery or approved operator paths attempt data changes after final exports and before first serving admission
- **THEN** the authoritative fence prevents the write or invalidates the operation before admission; old file hashes cannot authorize current state

#### Scenario: Fence or control session is lost
- **WHEN** any required database lock, control session or frozen-writer condition is lost or uncertain during the checkpoint
- **THEN** its challenge is invalidated, writes are not automatically restored and fresh approved recovery is required

#### Scenario: Existing authority cannot contain every write path
- **WHEN** the protected operator cannot establish the required continuous write boundary without additional privilege
- **THEN** work stops and escalates before an unsafe implementation or serving activation

#### Scenario: First activation has no compatible older release
- **WHEN** the new owning versions are incompatible with the prior release
- **THEN** admission requires a separately reviewed schema-compatible fallback or the existing explicitly reviewed same-candidate forward-recovery policy; an incompatible older artifact cannot be substituted

#### Scenario: Final review cannot fit the activation deadline
- **WHEN** final current-challenge review or later readiness/smoke cannot finish inside the original ten-minute operation
- **THEN** the operation stops and retains recovery state without using the longer infrastructure window as a timeout extension

### Requirement: ED-12 Verified Problem before strict content consumers
For a track-aware content release, managed activation SHALL verify the exact authorized Problem instance's readiness and DSA track-aware learner metadata before authorizing strict Submission consumers. Missing, unknown, premium or ineligible metadata SHALL fail closed. The proof SHALL remain bound to the current operation, Problem Pod and container/process/PID-namespace identity, release, configuration and node/session identity, independently of rollout call order. Activation proofs SHALL expire with activation authority; successful verified runtime SHALL continue only under its existing valid session authority and current-process checks, without reusing an expired activation proof as new deployment authority. Existing private testcase-limit verification, Submission termination, transactional outbox and result-correlation safeguards SHALL remain unchanged.

#### Scenario: Problem first and then Submission
- **WHEN** content inventory passes and the exact Auth and Problem instances become ready with valid DSA learner metadata
- **THEN** strict Submission startup is authorized only after those checks pass and later readiness and smoke still precede tester access

#### Scenario: Old or unsupported metadata response
- **WHEN** the Problem capability response omits track or returns an unknown or unsupported classification
- **THEN** Submission startup is denied without fallback or DSA inference

#### Scenario: Premium or hidden learner metadata
- **WHEN** the chosen learner fixture is premium, hidden or otherwise ineligible
- **THEN** the capability gate fails and grants no Submission or Judge startup permission

#### Scenario: Problem proof becomes stale
- **WHEN** Problem is replaced, restarts inside the same Pod, reuses a PID with a different process start, or its observed container/namespace/release/configuration/node identity changes after verification
- **THEN** dependent authorization cannot use the old proof and fresh verification is required

#### Scenario: Direct consumer authorization before readiness
- **WHEN** a caller requests Submission admission before current Problem readiness and track verification
- **THEN** the permit authority rejects the request even after schema and inventory checks passed

#### Scenario: Required fixture is absent
- **WHEN** the previously approved retained DSA fixture cannot be verified
- **THEN** activation stops rather than manufacturing content or weakening metadata validation

#### Scenario: Verified runtime outlives its successful activation operation
- **WHEN** activation was successfully verified, its ten-minute deadline has elapsed and the unchanged process still has current valid session authorization
- **THEN** normal runtime continues under existing short permit renewals, session expiry and observation requirements, without extending activation

#### Scenario: Expired activation or lost runtime session
- **WHEN** an unverified activation expires or a verified runtime loses its session, lease or current node/process authority
- **THEN** stale proof cannot admit or renew dependent consumers, and replacement needs fresh checks under valid existing authority

### Requirement: ED-13 Narrow track metadata cache authority
Staging SHALL permit Problem's approved v2 submission-metadata cache operations while keeping unrelated keys, commands and service identities inaccessible. A legacy cache entry SHALL never authorize track-aware admission. Completion SHALL require active-instance behavioral verification after reviewed ACL application; renderer or configuration-file success alone SHALL NOT suffice. Effective verification SHALL be bound to the current cache process and retain persistent data, session state, existing credentials, runtime credential secrecy and all server-side content-containment checks. Runtime ACL administration and data flushing SHALL remain prohibited.

#### Scenario: Approved v2 cache operation
- **WHEN** the authorized Problem identity accesses its valid v2 metadata through the reviewed operations
- **THEN** the operation succeeds and both cold and warm admission retain mandatory track validation

#### Scenario: Legacy or unrelated Redis access
- **WHEN** that identity requests legacy metadata, another service's private keys or an unapproved command
- **THEN** cache authorization denies the operation without broadening selectors or commands

#### Scenario: Configuration changed but old rules remain active
- **WHEN** intended cache policy changes but the running instance still has the previous effective rules
- **THEN** activation cannot complete until the active process passes the exact approved allow/deny checks

#### Scenario: Policy application or active verification fails
- **WHEN** configuration delivery or controlled reload fails, credentials are wrong, an allowed operation fails or a forbidden operation succeeds
- **THEN** cache acceptance fails and serving activation remains closed without granting runtime administration or flushing data

#### Scenario: Cache reload preserves existing state
- **WHEN** the protected operator applies and verifies the reviewed ACL on the active instance
- **THEN** retained data, sessions and service credentials remain intact, and any later process replacement requires new effective verification
