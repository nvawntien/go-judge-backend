# notification Specification

## Purpose
Define the domain event contracts that let Notification and other consumers react to committed AstraCode facts.
This capability covers exchange and compatibility. User-facing delivery is specified separately.

## Requirements

### Requirement: Versioned notification event contracts

Each event SHALL identify its producer, event type and version, aggregate, occurrence time and event identity.
Each supported type and version SHALL have a declared payload. The event SHALL preserve its known originating
request correlation as a canonical lowercase UUID in 8-4-4-4-12 hexadecimal form. Events without known
originating request correlation SHALL omit it.

#### Scenario: Supported event has its routing metadata
- **WHEN** a producer publishes a fact for a supported event type
- **THEN** a consumer can identify its producer, event version and aggregate and validate the declared payload.

#### Scenario: Scheduled event without a request
- **WHEN** a scheduled reminder originates without a request
- **THEN** the reminder has an event identity and occurrence time and omits request correlation.

#### Scenario: Request origin is unverified
- **WHEN** a submission verdict is committed without verified originating request correlation
- **THEN** the event omits request correlation and preserves separate fact and attempt identities.

### Requirement: Pre-check outcome facts

A pre-check outcome event SHALL identify the content author, content kind, content item, review cycle and outcome.
The event SHALL exclude free-text reasons, diagnostics, email addresses and content.
Analytics SHALL consume the pre-check outcomes. Notification SHALL use a failed pre-check to notify the author.

#### Scenario: Content fails pre-check
- **WHEN** Problem records a failed pre-check and returns a problem or quiz to Draft
- **THEN** Notification can identify the author to notify and the affected content and review cycle.

### Requirement: Moderation outcome facts

A moderation outcome event SHALL refer to the finalized decision and content item and identify the author to notify.
It SHALL distinguish approval, a request for changes and rejection. Rejections SHALL carry a controlled reason
category. The event SHALL exclude free-text review comments.

#### Scenario: Content is rejected
- **WHEN** a moderator commits a rejection of a problem or quiz
- **THEN** the outcome contract identifies the author, content item, decision and rejection category without exposing comments or content.

#### Scenario: Changes are requested
- **WHEN** a moderator commits a request for changes
- **THEN** the outcome contract distinguishes that decision from rejection and identifies the affected author and content item.

### Requirement: Contest reminder facts

A contest reminder event SHALL identify one registered recipient, the contest, logical reminder identity, schedule revision, scheduled start, 30-minute trigger and start-time expiry. Producer uniqueness SHALL cover contest, schedule revision, recipient and reminder kind.
A recipient's email address SHALL NOT be included.

#### Scenario: A contest has two reminder recipients
- **WHEN** reminders for two registered participants are recorded for the same scheduled start
- **THEN** each reminder identifies only its own recipient and has a distinct event identity.

### Requirement: Event privacy and size

Producers SHALL publish only contract fields needed for the fact. User information in the event SHALL be limited to
user identifiers. Secrets, source code, official testcase data and premium content SHALL be excluded.
Events SHALL satisfy the contract's serialized size limit.

#### Scenario: Unsafe or oversized data is proposed
- **WHEN** a producer assembles an event containing a prohibited field or exceeding the allowed encoded size
- **THEN** the producer does not publish it.

### Requirement: Redelivery and additive evolution

Redelivery and different representations of one fact SHALL preserve its event identity. Each consumer SHALL
select one supported version per effect, retain processing history across version changes and apply a supported
fact's effect at most once. Consumers SHALL tolerate added optional fields and skip unsupported types or versions
without registering their effects as processed. A malformed event of a supported version SHALL have no
business effect.

#### Scenario: A supported event is redelivered
- **WHEN** a consumer receives the same event again or receives another supported representation of the same fact
- **THEN** the consumer does not apply an already recorded business effect again.

#### Scenario: A sender adds an optional field
- **WHEN** a known event contains its required fields plus a previously unknown optional field
- **THEN** its known data remains usable by an existing consumer.

#### Scenario: A version is unsupported
- **WHEN** an unsupported version arrives before the supported representation of the same fact
- **THEN** the unsupported version has no business effect and does not prevent processing of the supported representation.

#### Scenario: A consumer switches its selected version
- **WHEN** a consumer switches versions after processing one fact and receives its replay plus a previously unprocessed fact
- **THEN** the replay causes no duplicate effect and the previously unprocessed fact takes effect once.

#### Scenario: A required field is invalid
- **WHEN** a supported version arrives with a missing or incorrectly typed required field
- **THEN** the consumer applies no business effect.

### Requirement: Independent standings finalization

Contest SHALL publish reconciled standings finalization separately from combined standings and ratings completion.
Both SHALL identify immutable standings revision and rating input evidence. Normal rating application SHALL be
at most once per contest. Pending reconciliation SHALL block standings finalization; pending ratings SHALL NOT.

#### Scenario: Rating is not yet available
- **WHEN** all admitted results are authoritatively reconciled and standings frozen while ratings remain pending
- **THEN** standings-finalized exists and combined finished does not.

### Requirement: Applicable judge attempts

Judged facts SHALL preserve logical submission, AttemptID, monotonically ordered applicability revision,
original receipt, verdict completion, track and trusted admission evidence when contest-scoped. Consumers SHALL
replace an older contribution, tolerate stale replay and require authoritative reconciliation for unknown applicability.

#### Scenario: An old attempt is replayed after rejudge
- **WHEN** a lower revision arrives after a higher revision for the same submission
- **THEN** it does not replace the higher revision or add a logical submission count.

### Requirement: Reminder validity

Obsolete schedule reminders SHALL NOT receive new authorization. An attempt legitimately authorized before rescheduling MAY complete within its original bounded window under its immutable binding and current worker fence. No new attempt SHALL start at/after its applicable contest-start deadline. Redelivery SHALL NOT create a new logical reminder. Normal and eligible catch-up reminders SHALL share logical uniqueness; detailed protocol review and runtime readiness SHALL precede activation.

#### Scenario: A contest is rescheduled
- **WHEN** an old schedule reminder remains pending or claimed before its external effect begins
- **THEN** it cannot send solely using its old start time: without a valid prior authorization it is obsolete, while a legitimately authorized attempt may proceed only within its original bound and execution fence.

### Requirement: Authoritative review time and identity decoding

Pending review facts SHALL represent the actual Pending transition, separately from pre-check entry.
Consumers SHALL validate source, topic, aggregate subject/key and raw byte size before effects and SHALL decode
positive int64 identities losslessly from canonical decimal numeric tokens, excluding signs, fractions, exponents and leading zeros. Supported payload rules SHALL apply only after selecting a supported type; unknown optional numeric or revision fields SHALL remain compatible. Unsupported or malformed events SHALL NOT poison durable effect history.

#### Scenario: A broker value exceeds the byte cap through whitespace
- **WHEN** the raw UTF-8 value exceeds 65,536 bytes although compact reserialization fits
- **THEN** it is rejected without effects or deduplication history.

### Requirement: Ordering cohorts and supported tracks

Event contracts SHALL declare producer, aggregate kind, aggregate key and ordering cohort. Related types in
the same cohort SHALL share the appropriate reviewed representation lane; the full type SHALL NOT automatically
create an independent lane. Judged and quiz track values SHALL be limited to dsa and beyond-leetcode.
Contest-scoped judged facts SHALL use dsa and pair contest identity with trusted admission evidence.

#### Scenario: Related review facts use one cohort
- **WHEN** content submission, pre-check, Pending and moderation facts concern the same content aggregate
- **THEN** their version's representation lane preserves the reviewed cohort ordering across those types.

#### Scenario: Equal attempt has conflicting verdicts
- **WHEN** two distinct verdict facts have equal attempt revision and equal AttemptID but conflicting verdicts
- **THEN** the consumer requires authoritative reconciliation and does not silently resolve the conflict.

#### Scenario: Unknown optional revision arrives
- **WHEN** a supported fact includes an undeclared optional field ending in revision with a string, object or wide integer
- **THEN** the consumer tolerates the field and the current producer still rejects undeclared output fields.

#### Scenario: Fractional identity would round to an integer
- **WHEN** a raw supported identity token is 1.00000000000000001
- **THEN** validation rejects the original fractional token before any rounded identity can authorize an effect.

#### Scenario: Reserved track arrives
- **WHEN** a judged or quiz fact carries system-design or a contest judged fact carries beyond-leetcode
- **THEN** it is invalid and produces no consumer effect.

### Requirement: Approved normal and catch-up policy

Eligible registered recipients SHALL receive the normal reminder at the 30-minute trigger. Eligible late
registrants and recipients of a new schedule revision created inside that window MAY receive catch-up before
that revision starts. Normal and catch-up SHALL share the same reminder kind, identity and durable uniqueness.
No trigger, redelivery or retry SHALL extend expiry or bypass authorization, recipient checks, limits or deduplication.

#### Scenario: Eligible recipient registers after the normal trigger
- **WHEN** the current revision is inside the final 30 minutes and strictly before start
- **THEN** its catch-up obligation uses the same logical reminder kind and unchanged trigger/expiry fields.

#### Scenario: A valid grant precedes rescheduling
- **WHEN** authorization linearizes durably before the schedule changes and the bound attempt remains eligible for execution
- **THEN** that attempt may complete within its original approved window, without renewing or transferring its permission.

### Requirement: Approved ownership handoffs

Problem SHALL own authorized moderation details read by the authenticated frontend; Notification SHALL retain
identifiers/categories only. Auth SHALL own atomic registration/verification publication through the reviewed
shared outbox in a separately authorized follow-up. M3-04 SHALL resolve all KPI source/denominator/cohort/history/
calendar/classification limitations before claiming complete coverage. These ownership approvals SHALL NOT
expand M1-06 into production implementation or authorize unreviewed cross-service dependencies.

#### Scenario: Moderation detail read
- **WHEN** an author or staff member follows a notification to Problem
- **THEN** Problem checks ownership or staff authorization, decision/review identity and visibility before returning the reason/comment, failing closed if unavailable or unauthorized.

### Requirement: NC-02 Authenticated inbox and monotonic read state

The system SHALL let an authenticated user list only their own eligible notifications and read unread_count alongside page metadata and recipient version from one coherent list snapshot, retaining the separate unread-count operation. Items SHALL be ordered newest first with deterministic tie breaking and bounded pagination. Marking an item read SHALL be monotonic and idempotent, preserving the first read time while returning the current locked-snapshot recipient version/count, including after intervening mutations. Staff SHALL have no other-user inbox override. Digest visibility SHALL require review-capable authorization.

#### Scenario: Owned history and empty state
- **WHEN** an authenticated user lists an owned inbox or requests its unread count
- **THEN** the system returns a bounded safe page or empty result and the matching authoritative count/version

#### Scenario: Concurrent read retries
- **WHEN** two requests mark the same owned unread item read
- **THEN** only one transition changes unread state and both recover the same first read time

#### Scenario: Anonymous foreign or invalid input
- **WHEN** a request lacks valid identity, targets another owner even as staff, or supplies invalid pagination/read input
- **THEN** it reveals no foreign data and applies no change; missing/foreign/invisible items share a not-found outcome

#### Scenario: List snapshot carries its own unread count
- **WHEN** an insert or read races with a paginated list
- **THEN** items, totals, unread_count and version come from the same owner/role-filtered snapshot

#### Scenario: Read retry after an intervening mutation
- **WHEN** an already read item is retried after another notification mutation
- **THEN** the first read_at is unchanged, retry adds no mutation and its response uses the current coherent recipient version/count

#### Scenario: Out-of-order or old-scope frontend response
- **WHEN** an older version or previous session/owner response arrives after newer state
- **THEN** it cannot regress the displayed version/count or disclose the previous actor state

#### Scenario: Cooperating Auth writer cannot announce a session change
- **WHEN** another tab still holds a settled Inbox scope and an app-controlled credential writer cannot obtain the shared cookie lock or publish and read back a fresh changing marker under that lock
- **THEN** the writer SHALL reject the operation before sending the credential-changing request, including any automatic refresh, and SHALL NOT retry outside the lock or report a successful sign-out

#### Scenario: Settlement fails after a coordinated cookie change
- **WHEN** a writer announced its change before dispatch but cannot settle the marker after the response
- **THEN** old Notification requests and streams SHALL remain retired and a fresh scope SHALL require locked recovery and verified session reconciliation, without replaying the mutation or accepting storage as identity

### Requirement: NC-08 Contest-authorized channel execution

The system SHALL follow Accepted durable per-attempt Contest authorization, immutable binding/deadlines and exclusive channel outcomes. Uncertain authorization SHALL recover the same attempt; temporary no-grant deferral SHALL not permit replacement. Only terminal no-grant evidence or legal predecessor outcomes SHALL permit a new otherwise eligible attempt. An authorized old revision SHALL retain only its original bounded window. Each committed in-app effect SHALL have immutable final serialized database admission strictly before the earliest grant, contest start, caller and lease cutoff, with valid clock health and conservative skew; unresolved local transactions SHALL recover authoritatively rather than acquire SMTP uncertainty semantics.

#### Scenario: Uncertain deferral and replacement
- **WHEN** a response is lost, a worker stops after claiming an InApp attempt, a predecessor remains unresolved or an old assessment arrives
- **THEN** bounded runtime recovery observes the same attempt, preserves newer evidence, ownership and deadline fences, and never repeats an uncertain effect, derives rollback from absence or executes a replacement without authoritative closure

#### Scenario: Reschedule order
- **WHEN** rescheduling commits before a new old-revision authorization or after an existing grant
- **THEN** the former denies new old-revision execution; the latter permits only the originally bound fenced attempt within its immutable window

#### Scenario: Local commit recovery and exclusive cutoff
- **WHEN** admission waits on locks, the response is lost, or WAL, restart or failover delays visibility
- **THEN** the restricted routine rejects unhealthy clocks and admission at or after cutoff, atomically records the original grant, admission time, cutoff, Inbox item, version and outcome on success, and recovers committed evidence once on the fenced primary. Unresolved work remains recovering. The system monitors late commit observations and acknowledgements and never renews, resends or compensates for late visibility. Inbox always shows the absolute scheduled start and indicates started once that time passes

#### Scenario: Channel outcome mismatch
- **WHEN** an email-only outcome is reported for in-app or a local-effect outcome for email
- **THEN** the outcome changes no authorization state and opens no retry slot

#### Scenario: Recover an uncertain outcome report
- **WHEN** a committed channel outcome report response is lost
- **THEN** same-attempt Resolve/report recovers complete immutable binding/grant/outcome evidence without a new execution

#### Scenario: Conflicting native recovery response
- **WHEN** a reply mismatches binding, grant, channel, immutable outcome or revision evidence
- **THEN** it is rejected or reconciled fail-closed and cannot authorize replacement or regress newer state
