## ADDED Requirements

### Requirement: CM-25 Authoritative aggregate review observations
The system SHALL supply separate exact Problem and Quiz waiting-review counts only when both kinds have complete authoritative lifecycle coverage. It SHALL count only undeleted Pending and claimed-undecided items, exclude Draft, failed Automatic pre-check and decided items, and observe both counts consistently despite concurrent transitions. Admission eligibility SHALL NOT be reapplied as a digest-time author entitlement or activity filter. Each count SHALL be between zero and 9007199254740991 inclusive. Missing coverage or storage failure SHALL fail closed; neither SHALL become a successful zero.

#### Scenario: Both kinds contain mixed review states
- **WHEN** an authorized observation encounters Pending, claimed-undecided, Draft, failed-precheck, decided, deleted and otherwise ineligible items of both kinds
- **THEN** each count includes only undeleted Pending and claimed-undecided items of its kind without rechecking the author's current entitlement or activity

#### Scenario: Authoritative queues are empty
- **WHEN** complete authoritative coverage exists for both kinds and neither has waiting items
- **THEN** the observation contains exact zero counts

#### Scenario: Quiz coverage or storage is unavailable
- **WHEN** either kind lacks authoritative coverage or owning storage is unavailable
- **THEN** the observation fails without returning counts

#### Scenario: Queue transitions race with an observation
- **WHEN** concurrent transitions change both queues during an observation
- **THEN** both counts describe the same consistent owning observation

#### Scenario: Exact maximum and overflow
- **WHEN** a count equals 9007199254740991 or exceeds that bound
- **THEN** the exact maximum succeeds and overflow fails without rounding or truncation

### Requirement: CM-26 Immutable daily observation recovery
The system SHALL accept a canonical nonzero request UUID bound immutably to its authenticated caller, counts purpose and valid native due timestamp. A new observation SHALL be for the current recovery day's 09:00 Asia/Ho_Chi_Minh, with due time no later than observation time and observation time strictly before the exclusive 09:15 expiry. Valid replay SHALL recover identical snapshot UUID, counts and timestamp evidence, including after a lost reply or uncertain commit. Concurrent retries SHALL create at most one durable observation. Changed bindings, historical creation, expiry and evidence eviction SHALL never create replacement evidence. Retained request identity SHALL prevent reuse across recovery dates.

#### Scenario: First response is lost and queues change
- **WHEN** a valid same-request retry follows a lost successful response and later queue transitions
- **THEN** it recovers the original snapshot identity, exact counts and native timestamp evidence

#### Scenario: Concurrent creation or uncertain commit
- **WHEN** multiple calls use one request or the first commit outcome is uncertain
- **THEN** recovery resolves the same durable request before returning any evidence and never constructs a replacement for a committed observation

#### Scenario: Request binding changes
- **WHEN** an existing request UUID is reused with another caller, purpose, due timestamp or recovery date
- **THEN** the system rejects it without modifying its original binding or evidence

#### Scenario: Due and expiry boundaries
- **WHEN** a request arrives before today's 09:00, at today's 09:00, at 09:15, or for an earlier day
- **THEN** only a request in today's inclusive 09:00 to exclusive 09:15 interval can create an observation

#### Scenario: SQL statement starts outside the window
- **WHEN** a consistent observation statement begins before the recovery window but samples time inside it, or starts inside it and crosses the exclusive cutoff
- **THEN** the system refuses that observation rather than relabeling its snapshot with a later timestamp

#### Scenario: Evidence eviction retains request identity
- **WHEN** evidence has expired or been evicted and the request UUID is retried, including on a later day
- **THEN** the system refuses recreation and preserves the original identity binding

#### Scenario: Native time precision and malformed input
- **WHEN** evidence contains submicrosecond native timestamp precision or an input UUID or timestamp is malformed
- **THEN** persisted and recovered valid evidence retains its exact precision and malformed input is rejected

### Requirement: CM-27 Restricted bounded digest access
The system SHALL restrict aggregate observations to a certificate-verified Notification workload authorized for this operation. Caller-supplied metadata SHALL NOT establish identity. It SHALL reject missing authentication or unauthorized identities, reject saturated admission, enforce at most two seconds per call, and propagate caller cancellation and earlier deadlines. Returned errors and telemetry SHALL reveal no raw storage errors, content, credentials or personal data.

#### Scenario: Missing or incorrect workload identity
- **WHEN** the caller has no verified client identity, supplies an arbitrary identity header, or has a verified identity without operation access
- **THEN** the system rejects the request before accessing observation storage

#### Scenario: Admission is saturated
- **WHEN** bounded operation capacity is exhausted
- **THEN** the system rejects the additional call without entering storage

#### Scenario: Cancellation or deadline
- **WHEN** a caller cancels, its earlier deadline expires, or the two-second call budget expires
- **THEN** cancellation reaches owning storage and the call cannot return successful late evidence

#### Scenario: Sensitive internal failure
- **WHEN** storage or authorization fails with private diagnostic data
- **THEN** returned errors and telemetry contain only approved bounded classifications

### Requirement: CM-28 Incomplete lifecycle coverage remains unavailable
The system SHALL treat hidden-draft visibility independently from review eligibility and SHALL refuse successful aggregate observations until both Problem and Quiz lifecycle authority is complete. Dormant aggregate components SHALL NOT alter existing authoring, publication, entitlement or track containment behavior, expose a public read path, or imply private runtime activation.

#### Scenario: Existing hidden drafts without review lifecycle
- **WHEN** the owning service supports hidden drafts but lacks complete Problem or Quiz review authority
- **THEN** digest counts remain unavailable and hidden drafts are not counted as Pending

#### Scenario: Dormant component is adopted
- **WHEN** source components are adopted without authorized private activation and lifecycle coverage
- **THEN** existing public behavior and track containment are preserved and no active digest dependency is claimed

### Requirement: CM-29 Dormant immutable lifecycle foundations
The system SHALL validate complete immutable Quiz revisions with four distinct nonblank options, exactly one correct option and an explanation. It SHALL bind each admitted review to its exact immutable submitted inputs and enforce the accepted at-most-three cross-kind reservation interval through precheck uncertainty. Dormant policy and storage preparation SHALL NOT establish trusted eligibility, successful precheck or complete queue coverage. Quiz reviews SHALL require full TrackAccess and immutable track binding. Problem reviews remain DSA-only until their separate cutover.

#### Scenario: Quiz revision is malformed or changed after construction
- **WHEN** a Quiz payload is blank, duplicated after outer whitespace normalization, invalid UTF-8 or exceeds approved byte limits, or a caller mutates retained input/output collections
- **THEN** invalid payload is rejected and a valid immutable revision remains unchanged

#### Scenario: Retry and unresolved execution retain reservations
- **WHEN** an author already has three live Problem/Quiz reservations or repeats a review with changed immutable inputs
- **THEN** a new reservation or changed binding is refused and uncertainty never silently releases a slot

#### Scenario: Only dormant foundations exist
- **WHEN** immutable policy/schema source exists without accepted external authority and complete lifecycle mutation coverage
- **THEN** admission and counts authority remain unavailable and no active migration or public behavior is inferred

### Requirement: CM-30 Atomic moderation publications
The system SHALL commit each required moderation fact and every publication obligation atomically with its owning authoritative transition. It SHALL retain immutable occurrence, event and publication identities and original payload bytes for primary recovery. All review-cycle types for the same content SHALL preserve their accepted cross-type ordering. Publication metadata SHALL exclude private reason/comment, content, solution and testcase material.

#### Scenario: Passed precheck enters the waiting queue
- **WHEN** an authoritative passed precheck actually transitions its exact submitted revision to Pending
- **THEN** completion and Pending are distinct ordered facts committed with that transition in the same owning transaction

#### Scenario: Publication fails or a command is retried
- **WHEN** validation or enqueue fails, or a caller retries an uncertain committed moderation command
- **THEN** failure prevents the owning state from committing, while committed recovery retains the original logical outcome, identities and bytes without a second publication obligation

#### Scenario: Decision publication contradicts stored classification
- **WHEN** an event decision identity, outcome, time or controlled reason category disagrees with the durable decision
- **THEN** the complete owning decision/publication transaction is rejected

### Requirement: CM-31 Authorized historical moderation detail
The system SHALL retain immutable author-facing decisions bound to the exact historical review and submitted revision. Every detail read SHALL independently enforce current ownership or current authorized moderation staff permission, current deletion/visibility and TrackAccess. Navigation identifiers SHALL confer no authority. Returned detail SHALL contain only the accepted identifiers, decision/category/time and plain-text reason/comment, SHALL forbid caching, and SHALL exclude content, solutions, testcase material and staff personal data.

#### Scenario: A later review cycle exists
- **WHEN** an authorized current owner or independently authorized current staff member reads an earlier immutable decision
- **THEN** access is checked against current canonical access facts while the returned decision remains bound to its original submitted revision

#### Scenario: Access is revoked or authority is unavailable
- **WHEN** ownership, current moderation permission, visibility, deletion or TrackAccess prevents disclosure, or a required authority is unavailable
- **THEN** no private reason/comment is disclosed and the accepted safe denied or unavailable response is returned without caching

#### Scenario: Dormant implementation has not been activated
- **WHEN** producer or historical-detail source is adopted without its remaining schema, authority, review or activation prerequisites
- **THEN** it establishes neither a public route nor successful lifecycle or Counts availability

### Requirement: CM-32 Bound Community submission eligibility
The system SHALL require current verified account and distinct-accepted threshold evidence bound to the exact author and submitted review inputs before Community admission. Missing, expired, future or inconsistent evidence SHALL remain unavailable. Definitive account/threshold or entitlement failure SHALL deny admission. Existing cross-kind reservation limits SHALL apply without releasing uncertain work.

#### Scenario: Missing authority or expired evidence
- **WHEN** required admission evidence is missing, expired or inconsistent with the submitted revision
- **THEN** admission remains unavailable and creates no reservation

#### Scenario: Threshold and reservation limits
- **WHEN** a verified eligible author meets the five-distinct-Accepted threshold but already has three live cross-kind reservations
- **THEN** a new reservation is refused while identical retained review replay preserves its original reservation

### Requirement: CM-33 Authorized claim and atomic decision orchestration
The system SHALL restrict review claims and decisions to independently authenticated moderation staff with current content access. Mutations SHALL bind the canonical author and exact frozen review inputs. A decision SHALL retain the existing current-claim checks and commit its required moderation publication in the owning transaction. Private reason/comment SHALL remain outside notification publications. Command replay SHALL preserve complete logical input and uncertain commit recovery.

#### Scenario: Foreign input or insufficient access
- **WHEN** a caller lacks staff permission, supplies a changed frozen revision, or cannot access current undeleted content
- **THEN** no review mutation or moderation publication occurs

#### Scenario: Decision and publication succeed or fail together
- **WHEN** a decision is recorded and its required publication succeeds or fails
- **THEN** both commit together or the owning transaction rolls back, preserving only controlled notification references

#### Scenario: Required approval cutover is unavailable
- **WHEN** publication or canonical payload cutover prerequisites are unavailable
- **THEN** approval remains unavailable without a success response or substitute publication

### Requirement: CM-34 Bound owning eligibility observations
The application SHALL obtain account and solve observations through separate explicit owning authority ports after canonical ownership and exact frozen revision lookup. It SHALL reject mismatched response bindings, missing or invalid freshness policy, future/expired observations and dependency failures as unavailable. An authoritative account denial or solve count below the existing threshold SHALL remain denial. It SHALL return no admission success and SHALL require the owning admission transaction to recheck evidence under its existing locks.

#### Scenario: Dependency unavailable versus authoritative denial
- **WHEN** an owner fails to respond or returns a bound negative decision
- **THEN** the former is unavailable and the latter is denied, without a reservation or fabricated eligibility

#### Scenario: Exact input changes or observation expires
- **WHEN** an observation names another author/review/revision/purpose or expires during a later owner call
- **THEN** no eligibility evidence is returned

### Requirement: CM-35 Retained admission observations and locked recheck
Admission evidence SHALL retain the complete request binding, original account/solve observations and explicit accepted policy revision/lifetime. The owning admission transaction SHALL validate those original observations against its expected request and current canonical identity, recompute the earliest expiry and enforce the complete three-slot reservation limit after lock acquisition, without external RPC or silently replacing evidence.

#### Scenario: Changed identity or expired lock wait
- **WHEN** the owning lock is acquired after evidence expires, the expected request differs, or the current frozen identity changed
- **THEN** no admission is granted using that evidence

### Requirement: CM-36 Frozen Quiz structural precheck
Quiz structural precheck SHALL use the existing immutable QuizRevision validator and bind its result to the exact review/content/revision/validator and precheck attempt. It SHALL expose no correct option or explanation and SHALL require no Judge execution. This structural result SHALL NOT itself constitute admission or publication.

#### Scenario: Exact valid Quiz payload
- **WHEN** the exact frozen immutable Quiz payload satisfies existing four-option/correct-answer/explanation validation
- **THEN** only the bound structural evidence is returned for the owning transaction to persist

#### Scenario: Foreign or invalid payload
- **WHEN** the Quiz payload is invalid, belongs to another content/revision or uses an unsupported validator
- **THEN** no successful structural evidence is returned

### Requirement: CM-37 Authorized moderation command entry points
Claim and decision HTTP commands SHALL use the existing moderation application, verified staff claims, canonical stable command/review/decision identities and strict bounded input. They SHALL reject browser-supplied actor/author/recipient/frozen fields, return only confirmed reference IDs, preserve no-store before authentication and suppress success after cancellation or uncertain commit. Private decision text SHALL remain outside public responses and error diagnostics.

#### Scenario: Unauthorized or malformed moderation command
- **WHEN** a request lacks verified staff authority or provides unknown/duplicate/body identity fields
- **THEN** it causes no application mutation, and unauthorized requests do not read the body

#### Scenario: Confirmed or uncertain decision
- **WHEN** the existing application confirms a decision or reports uncertainty/cancellation
- **THEN** HTTP returns only its confirmed decision reference or503 requiring the same stable command/input for recovery, without private content

### Requirement: CM-38 Prepared existing owning moderation composition
Moderation routing SHALL reuse the existing Problem Router and session middleware. Composition SHALL use canonical lookup and existing ReviewUnitOfWork/ReviewPublications without another repository, event producer or publication commit. Default production registration SHALL remain inactive until owning schema/ports/relay readiness; the existing unavailable approval guard SHALL remain intact.

#### Scenario: Owning approval cutover unavailable
- **WHEN** the owning decision operation cannot atomically approve and publish
- **THEN** the HTTP operation reports unavailable rather than bypassing that guard or synthesizing publication

### Requirement: CM-39 Contributor Quiz draft and review commands
Verified contributors SHALL save immutable Quiz drafts through the owning author/revision-fenced store and submit through the owning admission and structural precheck operations. Author/eligibility/pass evidence SHALL NOT come from caller fields. Submission success SHALL require committed admission and successful exact frozen structural precheck. Current authorization, strict bounded inputs, no-store responses and reference-only confirmed outputs SHALL be preserved.

#### Scenario: Precheck response is uncertain
- **WHEN** admission commits but precheck completion is uncertain
- **THEN** no review-submission success is returned, and the identical retry recovers admission before external observations and reuses its original precheck identities

#### Scenario: Unauthorized or stale authoring
- **WHEN** a caller lacks verified authority, changes a frozen revision or attempts an invalid owning transition
- **THEN** the operation is rejected without bypassing owning transaction, reservation or publication rules

### Requirement: CM-39 Staff current Quiz review inspection
The system SHALL expose an authorized Moderator/Admin-only bounded current Quiz Pending/Claimed queue and exact immutable submitted-revision detail through the existing Problem Gin/application/owning persistence layers. Every service response SHALL forbid caching before authentication. Reads SHALL validate current canonical Quiz binding, supported track and full TrackAccess, deletion and independent hide state in one consistent owning observation. Queue summaries SHALL omit Quiz payload and other staff identities. Detail SHALL disclose the frozen Quiz payload only for current Pending/Claimed work; current Decided reconciliation SHALL return the original decision identity without Quiz or private decision text. Caller-relative claim status and permitted actions SHALL be advisory and SHALL preserve existing locked Claim/Decide command authorization and retry identities. Keyset pagination SHALL preserve exact timestamp/ID order without claiming a retained membership snapshot or fabricated total.

#### Scenario: Moderator inspects and claims submitted Quiz
- **WHEN** verified moderation staff inspects an eligible current submitted Quiz and claims it through the existing command
- **THEN** detail contains the exact submitted revision and a fresh read identifies the caller-owned claim and permits existing decision actions

#### Scenario: Private or retired content is requested
- **WHEN** a nonstaff caller requests these reads, or the Quiz is deleted, independently hidden, on an unsupported track or no longer the current review
- **THEN** access is denied without revealing the frozen Quiz payload or staff personal data

#### Scenario: Decision response is uncertain
- **WHEN** the existing Decide command commits but its response is uncertain and its review remains current
- **THEN** a staff read returns the original committed decision identity, terminal state and no Quiz payload; retirement never proves command failure
