# Approved domain event owner handoffs

D01–D06 are explicitly Orchestrator-approved. These handoffs do not authorize production Apply, new gateway
routes, protobuf generation, cross-service SQL, deployments or managed email activation. New native/RPC
contracts require owning review; concrete durable runtime acceptance stays with the owner below.

| Owner / milestone | Prerequisites | Scope and acceptance obligations |
|---|---|---|
| M1-06 | Accepted ADR-0005/0007, reviewed exact contract artifacts and Gate 1 | 14 types/six cohorts, schemas, privacy, source/topic/key/raw bytes, numeric/revision compatibility, synthetic fixtures, permanent catalog/index; contract-only tasks, no durable runtime implementation |
| M1-13 | Its own reviewed relay change and approved event-side mapping | Concrete versioned lane registry; same-cohort types share a lane; atomic all-publication enqueue, claims, blocked-head ordering, bounded retries, quarantine/recovery and durable IDs; preserve legacy judge wire/AttemptID |
| M1-07/M1-08 Problem | M1-06 schemas, M1-13 shared outbox and owning migrations | Atomic content/precheck/Pending/moderation/quiz facts; actual Pending timestamp; D04 authenticated frontend → Problem detail API with author ownership, staff authorization, immutable review/decision history and visibility checks; fail closed, no comments/content in Kafka or Notification; no new Notification → Problem detail RPC |
| M1-10 Notification | M1-06 contracts, accepted ADR-0009 architecture; independently reviewed ADR-0014/native protocol; authorized recipient lookup | Channel deduplication, current eligible Auth lookup, exclusive execution fence, durable outcome/uncertainty, deadline/controller recovery, independent in-app channel; SMTP extraction preserves Auth templates/policy and regression behavior |
| M2-01 Contest / Submission integration | M1-06 and M1-13; ADR-0014 protocol acceptance before runtime; applicable TrackAccess gates | Admission evidence, revision ordering/replacement, background reconciliation, independent standings, D01 authorization RPC/storage and D02 normal/catch-up scheduler; prove both schedule/grant orders and stale-worker/deadline handling with M1-10 |
| M2-03 rating | Immutable finalized standings, eligibility/input identity and reviewed deterministic algorithm | At-most-once normal rating application at contest scope, atomic/recoverable history effects, deterministic recomputation; no new correction/rerating policy or dependence of standings on rating availability |
| Auth publication follow-up | Reviewed shared M1-13 capability and M1-06 schemas; separately authorized work item | Registration and verification facts at owning transitions, atomic state+fact+all publications, replay identity, current producer allowlist/correlation/privacy; see concrete proposal below |
| M3-04 Analytics | Approved authoritative source contracts and producing integrations | Close every [KPI audit](analytics.md) limitation before complete KPI claims; source/denominator/cohort/backfill/calendar/classification decisions, durable deduplication and rejudge replacement; no cross-service SQL or assumed new dependency |

## D05 concrete Auth follow-up proposal — separate authorization required

Proposed change ID: `add-auth-registration-verification-events`. Accountable owner: Auth capability owner.
This is a concrete proposal for separately authorized work, not a created OpenSpec change, delivery-plan edit
or permission to implement Auth inside M1-06. Orchestrator should add a delivery-plan work item with decision
prerequisites M1-06/ADR-0005/0007 and runtime prerequisite the reviewed M1-13 shared outbox, plus owning
migration/security gates. No canonical plan file is modified by this handoff.

Scope:

- Auth registration transition emits `astracode.auth.user-registered.v1`; the first successful verification
  transition emits `astracode.auth.user-verified.v1`. Repeated confirmation without a new state transition
  cannot create another verification fact. No sign-in/session event is added.
- Register the Auth producer/topic, user aggregate/account-lifecycle cohort and versioned representation with
  M1-13's reviewed registry. Keep immutable UUID fact identities and separate required publication identities.
- Commit account state, fact identity and ALL required publications in one auth_db transaction, or roll all back.
  Reject invalid routing/metadata/schema/raw size before commit. No asynchronous best-effort send after commit.
- Use the existing schemas without addresses, names, credentials, verification/reset tokens or other personal
  content. Known request correlation is diagnostic only and must have verified provenance.
- Preserve existing registration, verification, password reset, tokens, Auth SMTP policies and public responses.
  Any additional API/schema behavior needs separately reviewed scope and versioned owning Goose migrations.

Acceptance under that future change:

1. Commit/rollback tests cover state+fact+required publications and validation failures; absent publication
   cannot coexist with a committed required state transition.
2. Concurrent/repeated verification and lost-response retries preserve logical transition/fact identity; relay
   ACK/status-write failure and restart preserve publication identity, bytes, lane/barriers and visible recovery.
3. Auth producer fixtures validate source/topic/key, required fields, correlation and privacy. Existing Auth
   registration/verification/reset regression suites pass.
4. M3-04 gets authoritative signup/verification occurrence semantics and an approved owner-controlled historical
   backfill plan; no table access by Analytics. Runtime acceptance evidence is recorded by Auth, not inferred
   from M1-06 synthetic tests.

## D01/D03 implementation and activation gates

Independent review must accept the supplemental authorization protocol before its runtime implementation.
M1-10/M2-01 then prove idempotency, uncertain RPC recovery, genuine authorization versus physical execution,
stale-controller fencing, grant/reschedule serialization and deadline/skew handling. Auth/Notification/deployment
owner reviews are mandatory implementation/readiness gates, not prerequisites to the Orchestrator's acceptance
of ADR-0009 transport architecture. No such owner sign-offs are claimed here.

Managed Notification email stays disabled until scoped service identities, encrypted/certificate-verified
transport, runtime secrets, sender authentication, approved egress, bounded workers/rates/retries and measured
shared-relay quota allocation preserve reserved Auth verification/reset capacity. Controlled-recipient burst
and outage tests distinguish relay acceptance from mailbox delivery. Logs/metrics/traces expose no addresses,
message data or raw SMTP errors. In-app effects and core journeys remain independent of SMTP failure.
