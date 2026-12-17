## Context

See [proposal.md](proposal.md). The current Kafka traffic for official judging uses commands and results in
[pkg/judge](../../../../pkg/judge). Submission applies a result only for its current attempt before downstream
domain facts should be visible. See [flows](../../../../docs/codebase/FLOWS.md) and
[Submission's spec](../../../specs/submission/spec.md). The separate event contracts follow
[ADR-0005 §§3–5](../../../../docs/architecture/adr/0005-api-and-event-conventions.md#3-domain-events) and the
[ADR-0007 dependency map](../../../../docs/architecture/adr/0007-service-boundaries-and-data-ownership.md#3-dependency-map).
ADR-0005 is Accepted on develop and ADR-0007 is Accepted. Gate 1 is explicitly approved at reviewed SHA `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d`; contract-only Apply reverifies all 14 tasks.
NFR-R04 governs duplicate effects, NFR-S13 privacy and NFR-O01 request correlation.

## Goals / Non-Goals

**Goals:** Give producers and consumers the same reviewable contract and synthetic cases for M1/M2 integration.

**Non-Goals:** Changing the judging pipeline or implementing event transport, runtime consumers or notification delivery.

## Decisions

### Envelope and message identity

Use CloudEvents structured JSON over Kafka. Machine-readable drafts use
[JSON Schema Draft 2020-12](https://json-schema.org/draft/2020-12/json-schema-validation). Store one schema for the
envelope and a separate schema for each full event type. Select the payload schema by the envelope type. Validate
the broker topic, key and encoded length separately. Using a schema per event lets one payload evolve without
requiring unrelated producers to release. A single service-wide union would couple their contract updates.

The actual wire value is the CloudEvents object. The fixture wrappers record topic/key and request origin as
metadata. The [registry](../../../../docs/architecture/contracts/events/registry.json) records the payload schema,
producer, source/topic, subject field and correlation policy for each type. Retain `id` as the UUID of the fact across redelivery. An aggregate `subject` is a string.
Canonical decimal IDs go in `subject` and the UTF-8 Kafka key for existing numeric aggregates, while payload
`problem_id` and `submission_id` retain integer types. New entity IDs use UUIDs. Consumers must preserve numeric
identities when decoding legacy-sized integers. `time` is UTC with a trailing Z and is kept stable on replay.
Preserve known originating request correlation as an optional canonical lowercase 8-4-4-4-12 UUID
in `correlationid`. Omit it when no originating request correlation is known, including scheduled events
without a request and asynchronously recorded results with unverified request origin. An event ID or
`AttemptID` does not establish request origin.

ADR-0005 sets a **65,536 UTF-8 byte limit for the complete serialized value**. The checker measures actual raw UTF-8 broker bytes when supplied; compact fixture serialization is only a synthetic input. Producers emit only
declared fields, while older consumers allow new optional fields. A separate check enforces routing, encoded size
and the correlation policy from declared request, scheduled or unknown origin context. The fixtures model
dispatch and event identity across replay and a version switch. Runtime redelivery and durable effects need
their own integration tests.

### Event inventory — NON-BREAKING, new domain events only

| Producer / later change | Type | Subject / key | Trigger and consumers |
|---|---|---|---|
| Problem · M1-07/M1-08 | `astracode.problem.content-submitted.v1` | Content item | Content submission is recorded for review. Analytics. |
| Problem · M1-07/M1-08 | `astracode.problem.pre-check-completed.v1` | Content item | An automated pre-check outcome is recorded. Analytics for all outcomes. Notification for `failed`. |
| Problem · M1-07/M1-08 | `astracode.problem.review-pending.v1` | Content item | Successful pre-check commits the actual Pending transition. Analytics for review duration. |
| Problem · M1-07/M1-08 | `astracode.problem.moderation-decided.v1` | Content item | Review decision commits. Notification and Analytics. |
| Problem · M1-08 | `astracode.quiz.answered.v1` | Quiz attempt | Answer outcome commits. Learning and Analytics. |
| Submission · M2-01 | `astracode.submission.judged.v1` | Submission | A terminal verdict commits for the current attempt. Contest, Learning and Analytics. |
| Contest · M2-01 | `astracode.contest.registered.v1` | Contest | Registration commits. Analytics. |
| Contest · M2-01 | `astracode.contest.starting-soon.v1` | Contest | Normal 30-minute or eligible catch-up reminder recorded once per revision/recipient/kind. Notification. |
| Contest · M2-01 | `astracode.contest.standings-finalized.v1` | Contest | Reconciled standings revision and immutable rating input commit. M2-03 rating and Analytics. |
| Contest · M2-03 | `astracode.contest.finished.v1` | Contest | Final standings and ratings are recorded. Analytics. |
| Learning · M2-04 | `astracode.learning.node-completed.v1` | Roadmap node | Node completion recorded for one user. Analytics. |
| Auth · D05 publication follow-up | `astracode.auth.user-registered.v1` | User | Account creation commits. Analytics. |
| Auth · D05 publication follow-up | `astracode.auth.user-verified.v1` | User | Account verification commits. Analytics. |
| Auth · M1-04 | `astracode.auth.entitlement-changed.v1` | User | Premium is granted, extended or revoked. Analytics and later Notification. |

Each producer uses `astracode.<service>.events`, with `source` set to `astracode/<service>-service`. For instance,
the Quiz type above uses the Problem producer's topic. Producer change IDs in the table indicate the intended
handoff, rather than approval to expand any change. Auth owns the facts, and the implementation change/owner
for registration/verification publication is assigned to Auth by D05; a concrete separately authorized follow-up proposal is in the permanent handoff.

For pre-checks, `user_id` is the content author. The pair `content_kind` and `content_id` identifies the
content, and `review_id` identifies the review cycle. Legacy problem IDs are positive integers in the
payload, with decimal subject and key. Quiz IDs are UUID strings. Under
[FRD UC-01](../../../../docs/product/frd.md#uc-01-submit-community-content), a failed pre-check returns
the item to Draft. Notification uses `outcome: failed` and the author ID to create an author-facing notice
under M1-10. Analytics consumes all outcomes. Technical `system_error` is distinct from a content failure.
Problem owns recording the outcome and returning the item to Draft. M1-10 owns consumption and delivery
of the notice. The event excludes free-text reasons, diagnostics, email addresses and content.

For moderation, use controlled categories and a decision identifier. The detailed owner-controlled read handoff is in the semantic contract below. Arbitrary moderator comments can contain
personal or premium content and are excluded from Kafka. D04 assigns the authorized moderation-detail API to Problem; the authenticated frontend reads it using decision/content identity with ownership, staff, history and visibility checks. M1-07/M1-10 own endpoint/runtime acceptance; Notification stores no comments and has no detail RPC. The moderator digest remains a scheduled count lookup to Problem,
as described in ADR-0007. For a reminder, keep one event per recipient instead of one unbounded recipient array.
M2-01 owns scheduling and D02 normal/catch-up obligations. D01 permits an already authorized old-revision attempt to complete within its original bound after reschedule; no new obsolete authorization is issued. The supplemental protocol needs independent review before runtime. The existing contest subject and key stay in place.

A judged event carries the current attempt identity, original submission time and terminal verdict after the
accepted state transition. It carries no source, diagnostics or testcases and never substitutes for the judge
result message. Contest owns ranking time from trusted admission evidence; original receipt time alone is not admission authority. The event verdict is the lower_snake_case
form of the eight existing terminal statuses used by Submission. The checks cover all eight and reject pending
or judging states. M2-01 and M2-03 review how rejudging affects
final standings; the event contract supplies attempt and time provenance. `contest.finished` means finalized
standings and ratings, so the window closing alone does not trigger this event.

### Evolution and production ownership

New optional fields and new event types are additive. A breaking payload change needs a new version.
Representations of the same fact share `source`, `id`, `subject`, `time`, any known `correlationid` and
the aggregate key. Publication identity is separate per destination and full versioned type.
Each consumer selects one supported version per effect. It skips other versions before recording
processing and retains effect history under the same fact identity when switching versions.

During Apply, producers and consumers verify replay and durable idempotency under their changes. M1-13
owns relay guarantees, including reviewed representation lanes shared across types in each ordering cohort, per aggregate. Event producers
record the fact and the required publications in the transaction that commits the state change.
Consumers tolerate redelivery and out-of-order arrival. Submission preserves the current-attempt result
boundary and the existing judge message format.

## Risks / Trade-offs

- ADR-0007 ownership is accepted. D01–D06 ownership/policy approvals are recorded. New supplemental authorization protocol/artifact review and later owner runtime/readiness gates remain distinct.
- A shared delivery ID alone cannot guarantee an external effect runs once → verify idempotency at the producer
  and each consumer, including the channel-specific delivery behavior in M1-10.
- Optional-field compatibility is independent from producer privacy → verify published allowlisted fields and use
  synthetic data in examples and logs.

## Migration Plan

Review and merge the approved contract before dependent consumers. This contract change has no runtime rollout.
For a later version change, record the owner and selected version per consumer effect, evidence that backlog
facts still apply once and replayed siblings do not duplicate effects, and retirement evidence. Publish both
versions as specified by [ADR-0005](../../../../docs/architecture/adr/0005-api-and-event-conventions.md#4-versioning-and-compatibility).
Retire the old version only after at least one release of parallel publication and after every consumer
has migrated. The producer and consumer changes own runtime rollout and rollback.

**Doc impact:** Finalize the contract index in
[docs/architecture/contracts/README.md](../../../../docs/architecture/contracts/README.md).
The [draft catalog](../../../../docs/architecture/contracts/events/README.md) describes schemas and fixtures. The
planned architecture file `docs/architecture/integration-events.md` is absent. Record that in review and leave
the broader integration document for its own authorized work.

## Review remediation contract

The [semantic contract](../../../../docs/architecture/contracts/events/semantics.md) is part of this design:
standings finalization is independent of rating, finished retains the combined meaning; judged revisions
replace contributions; reminders have durable logical uniqueness plus D01 authorization and D02 catch-up; protocol review and activation gates remain.
The [KPI audit](../../../../docs/architecture/contracts/events/analytics.md) defines aggregation/time identities
and explicitly incomplete sources. The primary inventory table above includes all 14 types, including actual Pending transition and independent standings finalization.
All affected payload fields, examples and registry entries are revised together before first release.
D01–D06 and the SMTP trade-off are explicitly approved; the new exact authorization protocol is Proposed. No post-finalization correction/rerating policy or runtime implementation is authorized.
The checker validates consumer routing and actual raw bytes; synthetic compact serialization is not broker evidence.


## Round 2 contract refinement — NON-BREAKING, unreleased drafts

The registry now declares event-side aggregate kinds and ordering cohorts for every type. Related moderation
facts and related Contest facts share their cohort's v1 representation lane; full type chooses schema, not an
independent lane. Concrete lane IDs/versions remain M1-13-owned, pinned in the semantic handoff.
Numeric identity tokens must use canonical positive decimal integers in signed-int64 range, checked before
Number rounding. Unsupported types skip supported payload identity rules after raw-size/envelope checks;
unknown optional revision/numeric fields are opaque. Both track enums are `dsa`/`beyond-leetcode` only;
contest-scoped judged facts require DSA and paired contest/admission evidence. Conflicting equal-revision
verdicts require reconciliation even when AttemptID is equal. The synthetic tests verify these contracts,
not their future durable runtime implementation. The reviewed preparation checkpoint retained 0/14; the subsequent explicit Gate 1 approval enables 14/14 contract-only completion while assigning runtime evidence
to M1-13/M1-07/M1-08/M1-10/M2-01/M2-03/Auth/M3-04 as applicable.

The later Orchestrator finalization instruction explicitly approves D01–D06. The semantic handoff records these policies and the Proposed supplemental ADR-0014 protocol, which still requires independent review. No accepted ADR-0007 is edited.


## Finalization and archive maintainability

Permanent [catalog](../../../../docs/architecture/contracts/events/catalog.md),
[approval record](../../../../docs/architecture/contracts/events/approvals.md),
[handoffs](../../../../docs/architecture/contracts/events/handoffs.md) and the updated architecture contract index
are archive-independent. The existing inventory assertion compares the permanent catalog with all 14 registry
types; a separate current-change check verifies this planning table also matches. The isolated archive fixture
runs every contract/policy suite before and after a synthetic archive move; it never archives this real change.
D01 authorization is logically distinct from physical delivery. Legitimately authorized old-revision effects
within their bound are an approved trade-off, not stale-worker permission. Missing/uncertain authorization
fails closed. Managed delivery remains disabled pending accepted protocol plus implementation/readiness gates.
The reviewed checkpoint mapped all 14 tasks to prepared evidence. Explicit Gate 1 approval is now recorded, and actual reverification evidence completes 14/14 contract tasks. No M1-10/M1-13/M2-01/M2-03/M3-04 runtime completion is required to close M1-06.
