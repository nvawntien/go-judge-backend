# membership Specification

## Purpose
Provide one consistent premium access decision and simulated membership with exact expiration across supported content tracks.

## Requirements

### Requirement: Supported track access

The system SHALL grant full entitlement access to DSA content without premium. For Beyond LeetCode, it SHALL grant full entitlement access to Moderators and Admins or to a User whose premium expiry is strictly after the current time. Other callers SHALL receive teaser access. Unknown, malformed and reserved unsupported tracks SHALL deny access for every role. An unsupported nonempty role SHALL deny access. An unauthenticated caller SHALL NOT gain premium access from an expiry value alone. The entitlement decision SHALL NOT replace authentication, ownership, publication, visibility or contest restrictions.

#### Scenario: DSA remains free
- **WHEN** a Guest or supported signed-in role requests DSA content with absent, expired or active premium
- **THEN** the entitlement decision is full and the content's independent visibility rules still apply

#### Scenario: Premium expiry boundary
- **WHEN** a User requests Beyond LeetCode content before the premium expiry
- **THEN** the entitlement decision is full
- **AND** at or after that expiry the decision is teaser, even if the credential is still valid

#### Scenario: Staff access is independent of visibility
- **WHEN** a Moderator or Admin requests a supported premium track without premium
- **THEN** the entitlement decision is full but hidden or reserved content still requires independent authorization

#### Scenario: Missing membership and anonymous claims
- **WHEN** a Guest or a User without premium requests Beyond LeetCode content
- **THEN** only teaser access is available, including when an anonymous input contains an expiry

#### Scenario: Unsupported classifications and roles
- **WHEN** a caller supplies an unsupported track or an unsupported nonempty role
- **THEN** access is denied without a staff bypass or a fallback to DSA

### Requirement: Simulated membership lifecycle

The system SHALL allow an authenticated User to obtain premium through mock checkout and an Admin to grant or revoke another account's premium. A grant SHALL provide a fixed 30-day duration. No real payment SHALL be requested. Only Admins SHALL manage another account's entitlement. Expiration SHALL take effect on each access decision without depending on a background job.

Renewal SHALL add30days to the later of the current time and current expiry. Each mutation SHALL atomically record its actor, target, action, prior/new expiry and time. Audit records SHALL be append-only. A repeated request identity for the same actor, target and action SHALL NOT apply another renewal; reuse for a different target/action SHALL be rejected. Mock checkout SHALL require explicit confirmation. Checkout/grant SHALL refuse inactive or suspended target accounts; an Admin SHALL still be able to revoke them.

#### Scenario: Checkout and administrative grant
- **WHEN** an authenticated User completes mock checkout or an Admin grants premium
- **THEN** the system persists the account's expiry and reports its membership status

#### Scenario: Administrative revoke
- **WHEN** an Admin revokes premium
- **THEN** the authoritative entitlement becomes inactive and subsequent refreshed credentials reflect that state

#### Scenario: Reject unauthorized entitlement management
- **WHEN** a Guest, User or Moderator attempts to manage another account's membership
- **THEN** the operation is rejected without changing the account

#### Scenario: Renewal and retry are atomic
- **WHEN** an active premium account renews and retries the same operation
- **THEN** exactly one30-day extension from the existing expiry and one audit record are committed

#### Scenario: Revocation survives an old checkout replay
- **WHEN** a previously completed checkout is retried after an Admin revokes the entitlement
- **THEN** the retry does not renew membership and any returned credentials carry the current revoked state

#### Scenario: Refuse unconfirmed or disabled checkout
- **WHEN** checkout is unconfirmed or its target account is inactive or suspended
- **THEN** no entitlement or audit mutation occurs

#### Scenario: Audit cannot commit without entitlement
- **WHEN** either the membership write or audit append fails
- **THEN** neither change commits

#### Scenario: Captured actor changes while a mutation is queued
- **WHEN** a mutation includes an expected actor that differs from the currently authenticated account
- **THEN** it is rejected before any entitlement or audit mutation and the supplied actor never becomes an authorization source

### Requirement: Locked content containment

The system SHALL expose only reviewed title, structure and teaser metadata to callers without full premium access. Full statements, solutions, testcase data, quiz answers and derived private content SHALL remain inaccessible. Submission and Run SHALL require full access in addition to their existing authorization. Existing premium containment SHALL remain until all affected primary and secondary access paths enforce the shared decision.

#### Scenario: Free user views premium metadata
- **WHEN** a free or expired User views a published premium item
- **THEN** the response contains only safe teaser metadata and no private body or derived content

#### Scenario: Denied premium submission
- **WHEN** a free or expired User attempts a premium Run or Submit
- **THEN** no Judge call, submission, attempt, outbox entry or secondary event is created

### Requirement: Private simulated checkout receipts
Auth SHALL return a stable receipt for a confirmed simulated 30-day checkout and list the account's latest 50 checkout receipts on its own membership read. Receipts SHALL contain only an audit identifier, checkout time and resulting expiry. The website SHALL offer only synthetic card choices and send no payment fields.

#### Scenario: A learner renews and retries
- **WHEN** the learner retries the confirmed request after an entitlement change
- **THEN** the receipt retains its original identity and expiry while access reflects the current entitlement

#### Scenario: A different account reads membership
- **WHEN** another learner reads their membership or an administrator looks up the original learner
- **THEN** the original learner's checkout history is absent

### Requirement: Practice entitlement at admission

Problem and Submission SHALL independently require full track access for Run and Submit. Classification SHALL come from Problem and entitlement from the verified session. Existing visibility rules SHALL still apply.

#### Scenario: Shared metadata cache
- **WHEN** a paid learner and a free learner request the same published premium exercise from a warm cache
- **THEN** only the paid learner receives the authorized metadata and the free request creates no execution or durable effects

#### Scenario: An entitlement expires during lookup
- **WHEN** a paid user's expiry is reached before Submission receives the premium metadata
- **THEN** Submission refuses admission before cooldown, execution, attempt, submission or outbox writes

#### Scenario: A legacy caller has no entitlement field
- **WHEN** an old caller requests a premium exercise
- **THEN** Problem denies the request even for a staff role and preserves the existing DSA behavior

### Requirement: Matching practice references
Learning SHALL require each practice reference to belong to the same track as the roadmap and be published. It SHALL accept authenticated evidence of successful ordinary practice on either supported track without awarding duplicate credit.

#### Scenario: A staff member tries to attach a Premium exercise to DSA
- **WHEN** the staff member submits a roadmap with a cross-track reference
- **THEN** the owner refuses the reference and Learning saves no updated roadmap

#### Scenario: Accepted Premium practice
- **WHEN** an approved exercise is solved in ordinary Premium practice and its authoritative fact is delivered twice
- **THEN** Learning credits the activity once and Contest standings remain unchanged

#### Scenario: A Premium learner loses access to practice submissions
- **WHEN** the verified Premium term expires
- **THEN** the learner cannot retrieve restricted submission details, list those submissions or obtain a new stream ticket, and an open paid stream stops sending updates

#### Scenario: Explicit public premium catalog
- **WHEN** a guest selects the Beyond LeetCode problem track
- **THEN** only visible published problem identifiers, titles, slugs, track and difficulty are disclosed
- **AND** a tag predicate cannot reveal private tags through result counts or page contents

#### Scenario: Following a moderation decision link
- **WHEN** the author or authorized staff opens a decision concerning Beyond LeetCode
- **THEN** Problem rechecks current visibility and TrackAccess after reading the decision
- **AND** an expired author, a different learner or a caller requesting hidden content receives no reason or comment

#### Scenario: Membership expires while an eligible author waits for the Quiz admission lock
- **WHEN** the author has five distinct accepted problems and fresh authority evidence but Premium expires before the locked admission check
- **THEN** no review, reservation or publication is committed
- **AND** a changed track invalidates the original evidence even for staff

#### Scenario: Staff moderates a Premium Quiz
- **WHEN** staff reviews a submitted Premium quiz
- **THEN** the review, owner and immutable quiz revision must agree on the track
- **AND** existing visibility, claim, eligibility and publication rules still apply

#### Scenario: An eligible contributor chooses the Quiz track
- **WHEN** the contributor saves a draft with an optional track
- **THEN** omission selects DSA and an explicit track must be supported, authorized at the owning lock and identical on every revision and retry
- **AND** the submit command cannot override the persisted track or bypass eligibility

#### Scenario: Publishing a Premium Problem
- **WHEN** a Moderator or Admin creates a Beyond LeetCode Problem or attaches its package
- **THEN** the same hidden-first, immutable classification, publication prerequisites, locking and package validation rules apply as for a DSA Problem
- **AND** a learner membership never grants privileged Premium authoring, package mutation or access to official files

#### Scenario: A retained submission is rejudged after a track cutover
- **WHEN** the owner records another outcome for an existing submission
- **THEN** the owning database preserves the original practice track, including a legacy absent classification
- **AND** Problem and Quiz updates cannot change the original track or transfer author ownership
- **AND** Contest remains DSA-only

#### Scenario: NON-BREAKING catalog track filter through Envoy
- **WHEN** a caller lists Problems through the public, own or admin GET catalog
- **THEN** Envoy passes the optional `track` parameter including repeated values to Problem for validation
- **AND** all other query, identity and authorization rules remain unchanged

#### Scenario: Managed Premium storage upgrade
- **WHEN** a managed operator selects Premium storage
- **THEN** the release SHALL bind the current verified v5 Practice History baseline to the exact new owner targets before any Premium write
- **AND** migration SHALL require authenticated quiescence, drained verdicts, compatible mappings and forward recovery
- **AND** supported older releases SHALL retain their original immutable inventories
