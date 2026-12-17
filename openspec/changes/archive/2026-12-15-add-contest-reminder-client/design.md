## Context

Implement the reminder vertical slice against the reviewed Foundation and permanent contracts.

Reviewed packet edc70e5 is the historical program proposal; this child is now concrete and exclusively owns NC-08. Read the permanent [supported architecture](../../../../docs/architecture/notification/design.md), [shared actor policy](../../../../docs/architecture/notification/authorization.md), [persistence/native contracts](../../../../docs/architecture/notification/persistence.md) and [program ledger](../../../../docs/architecture/notification/program.md).

## Goals / Non-Goals

Accountable role: Central authorization owner. Prerequisites: foundation. One owner updates this child tasks/progress; shared hotspots require Foundation/central coordination. No named members, new event schemas, owner database access, Contest server, deployment or email activation.

## Decisions

**E01 — Freeze and generate reviewed Contest native response/state contract first.** Own `proto/contest/v1/reminder_authorization.proto; generated client; shared approved DTO mapping`. Acceptance: M2-01/Notification native review; Authorize/Resolve/report all complete binding/decision/grant/outcome recovery, no first generation deferred to integration.

**E02 — Implement same-attempt authorize/resolve/report recovery.** Own `outbound/contest; usecase/reminder`. Acceptance: All accepted R01 cases; seal-vs-authorize, no replacement under uncertainty, immutable grant and independent outcome revisions; conflicting replies fail closed.

**E03 — Implement logical aliases and independent channel coordinator.** Own `inbound/kafka/reminder*.go; postgres/reminder*.go`. Acceptance: Normal/catch-up same tuple; per-channel uniqueness; contiguous shared partition frontier and replay effects; no Contest server.

**E04 — Implement local in-app transaction recovery/deadline barrier.** Own `reminder in-app adapter; shared transaction port`. Acceptance: Strict admission cutoff, rollback/fenced-primary proof vs RECOVERING; no SMTP indeterminate state for local effect; gate execution if bound unproven.

**E05 — Verify typed outcomes and durable native recovery.** Own `own reminder/client/SQL tests`. Acceptance: R01/R02 matrix plus lost report/Resolve-stored-outcome, full-binding mismatch, out-of-order revision/conflicting evidence; real remote serialization not claimed.

**E06 — Publish client-ready and M2-01 joint acceptance handoff.** Own `own docs/progress/PR`. Acceptance: Mock client conformance enables M2-01 server development; real schedule/grant/deadline/security proof and activation remain joint owner gates.

No duplicate authorization or offset implementation; reuse Foundation ports/policy/frontier. Approved native generation happens in Foundation tooling or the first affected child adapter task after exact owner review, never first at final integration. Unapproved wire adapters stay blocked, deterministic ports/doubles enable unaffected work.

## Risks / Trade-offs

Remote/security approval and resource windows may delay affected adapters/activation. Do not invent wire fields, interpret skipped tests as evidence or claim live server readiness from doubles. Scope is 5–15 session tasks and one owner; split again before Apply if its actual work exceeds the workflow size.

## Migration Plan

Future only: additive owning Goose versions centrally allocated, flags off and no runtime DDL. Reuse the merged Foundation harness and contract manifest; do not renumber its initial migration or edit another slice files.

## Lifecycle and gates

Own independent Gate 1 before Apply, independent cross-tool/human Gate 2 and exact-head checks before merge to develop. Merge alone is not completion. Normal approved staging validation, explicit official archive authorization and postmerge CI remain required; managed activation has separate owner gates. GOV-01 explicitly approves M1-10 joint staged-evidence/dependency timing; it waives no staging, review, CI, external evidence, archive or activation requirement. See [per-child lifecycle](../../../../docs/architecture/notification/program.md#lifecycle-and-governance). No merge/staging/archive is authorized in this checkpoint.


## Notification-owned client sequence and protocol obligations

This remains Propose only: E01–E06 need this child's Gate1/Apply and Foundation lifecycle prerequisite.
Contract/client-first sequencing permits reviewed client conformance before a running Contest server; it
neither approves the native candidate nor establishes remote authorization, scheduling or managed readiness.
M2-01 owns every Contest server/transaction/scheduler; no server functionality is implemented by this child.

| Task / prerequisite | Existing interface and durable boundary | Required acceptance cases |
|---|---|---|
| E01 / own Gate1 and Foundation | Freeze candidate ReminderAuthorizationService with Contest/Notification/Platform review, then pinned generation; map existing ReminderAuthority Authorize/Resolve/RecordOutcome DTOs | Exact binding/decision/grant/outcome/channel/revision/timestamp validation and sanitized failure semantics; no unapproved clients |
| E02 / E01 | Persist one attempt binding before authorize; recover the same attempt on uncertain RPC result; seal only through authoritative no-grant proof | Lost grant response, immutable grant recovery, deferred no-grant reevaluation, definitive denial, unresolved predecessor, authorize-versus-seal, lost outcome report and Resolve recovery |
| E03 / E02 | Reuse EffectUnitOfWork, logical reminder aliases, per-channel uniqueness and contiguous generation-fenced partition frontier | Duplicate fact, different event IDs for one reminder, old revision, normal/catch-up aliases, expired event, independent channel failure and out-of-order replay |
| E04 / E02–E03 | Implement InAppExecutor.CommitAuthorized and DeadlineBarrier with durable uniqueness and primary recovery; never borrow SMTP uncertainty for a recoverable local effect | Exclusive deadline, known rollback, uncertain COMMIT/RECOVERING and fenced primary recovery; serialized admission remains gated until actual proof |
| E05 / E01–E04 | Typed state/outcome tests plus actual owning SQL and later joint remote tests | Full binding/fence mismatch, decision versus outcome revision, conflicting response, channel/outcome mismatch, delayed/stale worker and report idempotency |
| E06 / E05 | Publish client-ready exact source/doubles and separate M2-01 joint acceptance checklist | A mock-ready client can enable server development, while real serialization/deadline/security/physical fencing and activation remain pending |

For every response, compare the complete contest/revision/recipient/reminder/kind/delivery/attempt/channel/
worker-fence/predecessor binding; never use event arrival, UUID ordering or occurrence time as authority.
Unknown, incomplete or contradictory evidence fails closed and retains unresolved work. Decision revision
and outcome revision are separate. Existing immutable grant and outcome evidence survive lost responses;
idempotent reporting must not replace or silently discard conflicting durable facts.

Use the Accepted ADR0014 baseline: at most30s grant lifetime,2s per RPC within a5s operation budget and
at most3 calls, shortened by remaining absolute deadlines. No retry extends permission. Before start,
require current ownership and a bound attempt/grant; no attempt or retry starts at/after applicable contest
start/not-after. Authorization linearizes in Contest, physical SMTP does not share that SQL atomicity.
An already valid old-revision grant can finish only in its approved window, as accepted by the Orchestrator.
Rescheduling cannot issue a new old-revision grant. Normal/catch-up remain existing logical aliases, not a
new enum or event. The relaxed daily-digest cutoff policy does not apply to this child or ADR0014.

The existing candidate native contract remains unapproved until the actual Contest/Notification/security
owners freeze its exact hash. Its three RPCs already include Resolve and durable outcome recovery; do not
invent a replacement service, direct Contest SQL or eventual-cache authorization. Native syntax is not owner
approval. No requirement for a fully running Contest service precedes client contract/double preparation.

### Verification boundaries

Proposal: strict OpenSpec, current permanent contracts/lifecycle, candidate descriptor syntax, accepted
ADR/event/schema invariants and scope checks. After authorized Apply: deterministic unit/recovery matrix,
Go1.25.8 race/vet and repository quick/full; then actual committed SQL/clock/fence tests registered under the
existing supervisor with separate resource authority. Finally joint Contest server serialization/security
and channel-specific real recovery. Unit fixtures cannot prove serialized admission or failover behavior.
Workers stay off when any applicable bound cannot be established. No resource or remote execution now.


### Focused E01 r2 candidate — complete immutable binding

The historical native candidate remains byte-identical at SHA256
`5c1cf02c806223102bd6d774dd823e2dfb3f2e5e50f8e6aa4523f3c40e1dc453`.
The single revised artifact is [reminder-authorization-r2.candidate.proto](contracts/reminder-authorization-r2.candidate.proto),
with [exact conformance vectors](contracts/reminder-authorization-r2.conformance.json). It is not the active
registry source, a promoted contract, generated client or runtime mapping. All original field/enum numbers
are preserved; candidate categories9/10/11 distinguish EligibilityUncertain, TriggerPending and RetryBlocked,
legal only with DEFERRED_NO_GRANT. They never certify registration denial, no effect or replacement authority.

Binding field11 carries required-by-validation immutable starts_at through every request, no-grant/UNKNOWN
recovery, decision and outcome. Preserve native nanoseconds. Missing/invalid or one-nanosecond changed start
conflicts; no adapter reconstructs it from the current schedule or grant-only fields. Historical binding,
terminal decision, grant and outcome recover unchanged after reschedule/expiry. Grants still require exact
not_after=min(authorized_at+30s,binding.starts_at), with decision/outcome revisions independent.

The Orchestrator strict-exclusive disposition is recorded in PR110 comment7550800517: derive an advisory
retry_after from observed_at plus a positive domain duration exactly, then publish only when
observed_at<retry_after<binding.starts_at. Zero/absent duration or a derived value at/after start means no hint;
UNKNOWN/GRANTED/DENIED/CLOSED omit hints. Never fabricate start-minus-one-nanosecond or extend a call,
execution or replacement budget. A stale deferral cannot overwrite a newer immutable grant/terminal decision.

Binary additions are NON-BREAKING for existing deployed APIs because this remains an unpromoted private
candidate. This does not claim semantic adapter compatibility with historical incomplete candidate bindings:
those cannot execute through an r2 validator. Frozen Notification categories/validators still reject the three
new assessments; reviewed typed adoption, exact Contest/Notification and Platform/security decisions,
promotion and pinned generation are separate prerequisites. Accepted runtime is unchanged. The vectors are
prepared contract cases, not executed generated-client/server or physical-deadline acceptance.

### E02 first InApp attempt (NON-BREAKING)

The private FirstInAppAttempt port accepts an intake fact and proposed owner. It returns the
committed fence and whether this transaction created it. Only a confirmed first allocation may
call Authorize. Live undecided attempts allow OBSERVE only, using the original owner even
after a restart. A failed or uncertain database commit returns no usable fence. Recovery starts
with the same delivery under the primary lock. Lease expiry never permits replacement.
An observed grant still needs decision persistence and the E04 barrier before execution.
No new wire method, schema, active listener or worker is introduced.

### E02 decision persistence and explicit seal (NON-BREAKING)

The internal first-attempt port also implements the existing StoreDecisionCAS contract.
RecoverInApp takes the original fact, worker fence and an explicit seal intent. It must verify
the previously committed binding on the owning primary before any Resolve. It cannot allocate.
After a lost seal reply the operation may only OBSERVE the same attempt. A racing grant wins. Neither a timeout
nor UNKNOWN proves closure. Never expose a decision after an uncertain local commit.

Schema 5 stores the decision class, revision and grant identity and times on delivery_attempts.
The original start retains its nanosecond remainder on channel_deliveries. Re-read the full
decision from Contest on restart, including observation, reason and retry hint. Never fabricate
these fields from the SQL projection or use the projection alone for execution or replacement.
A deferred decision may advance only at a higher revision. Terminal evidence is immutable.
Outcomes, launch and successor allocation remain separate. No migration or route changes.

### E02 deferred reevaluation and outcome acknowledgement (NON-BREAKING)

ReevaluateInApp first observes the original binding and persists that decision. Only a
DEFERRED_NO_GRANT response may enter ReserveReevaluation. On the locked primary require
the original worker, matching durable revision, claimed state, live lease, eligibility
time and retry hint. Advance next_eligible_at for bounded backoff without changing
the fence or replenishing budgets. Limit the entire operation to five seconds, including
at most one Observe, one Authorize and one recovery Observe. No new attempt or launch.

ReportAndAcknowledge uses the existing primary reader to recover the committed Inbox
winner before reporting. Persist the separate Contest outcome revision and commit time
through AcknowledgeInApp only for that exact durable outcome. An identical acknowledgement
is idempotent. Uncertain persistence requires a primary reread. Keep the reader read-only,
do not infer rollback from missing evidence and leave the E04 execution gate closed.

### E04 locked primary clock check (NON-BREAKING)

An internal InAppAdmission.ProbeDeadline accepts the original fact, granted decision,
a caller deadline and independently measured bounds for clock skew, commit and
cancellation. Bounds have an explicit validity horizon and no enabled defaults.
Lock the delivery and attempt on the writable primary, verify the original alias and
grant, then sample clock_timestamp() and the live lease in a separate statement.
Use the earliest grant, start, lease, validity or caller cutoff. Deduct elapsed
monotonic time, skew and both margins. Reject equality, missing bounds, stale
observations, inconsistent clocks or exhausted time. The probe takes no write
action and never calls an executor. It releases the locks and returns only an
observation. It cannot establish a future transaction's commit time. Keep E04
open until commit and cancellation enforcement and abort proof are demonstrated.

### E02 restart after local outcome (NON-BREAKING)

ResumeInAppReport takes the original logical fact and an owning report store.
Load the first attempt fence only from a linked, terminal InApp delivery with
durable evidence on the writable primary. Release all locks before OBSERVE.
Use that original binding to recover the complete Contest decision. Read the
local outcome again under the exact grant and alias. If Contest already has
the same outcome, reconcile its independent revision and acknowledge locally
without sending another report. Otherwise report only the durable outcome.
A missing or contradictory decision, outcome or acknowledgement cannot enable
execution or replacement. Bound the whole operation to five seconds.

A committed effect requires its matching Inbox winner. An aborted effect
requires an existing effect_not_committed delivery and matching immutable
attempt evidence with no Inbox winner. Absence alone is never proof. The
reader and acknowledgement paths cannot create either outcome. This adds
no wire method, migration, worker selection or authority to execute.

### E04 atomic effect and rollback closure (NON-BREAKING, disabled)

The Notification adapter uses only the original validated grant, first-attempt
fence and immutable alias. Lock recipient state before delivery and attempt to
match intake. Recheck the grant, lease, owner, start, alias and absence of any
winner after lock waits. A single SQL statement stages the unique Inbox item,
recipient version increment, terminal delivery state and linked outcome. All
four writes must succeed. There is no production path to commit this effect.

An explicit successful rollback of that exact transaction permits a separate
closure transaction. Reacquire the same locks on the writable primary, then use
a fresh READ COMMITTED statement to check for any competing winner or evidence.
Only matching claimed state can become effect_not_committed. Persist its
attempt evidence atomically while holding those locks. Every writer must acquire
the same locks and reject terminal states. A competing committed winner takes
precedence and must be recovered through the original primary reader. A lost
rollback response, failed closure or ambiguous commit leaves the attempt in
recovery until linked evidence is available. Absence alone never closes it.

#### Accepted ADR-0014 amendment for InApp (2026-12-13)

The previous rollback-only experiment remains historical. Schema six adds
a restricted owning routine and immutable admission evidence. Use the final
serialized decision in a transaction that commits. After all locks, validate
the original delivery, grant, decision, recipient, alias and first-attempt
fence and stage all effect writes. Reject an invalid, stale or regressing
primary clock and require admission plus conservative skew strictly before
the earliest grant, start, lease and caller deadline. Clock validity must
also extend beyond that adjusted instant. Store admission, cutoff and grant
with the winner. A separate writer can only execute the routine. Keep the
application runtime unable to create winners directly.

The Go adapter takes a dedicated pool, original fact and decision, owner and
bounded clock observation. Resolve uncertainty only on the fenced writable
primary. A lost reply, missing row, cancellation or failover alone cannot
authorize replacement. Observe late commit replies and durable reports separately.
Show the absolute instant of the bound schedule, changing to started when
that time passes even while the Inbox stays open. No compensating delivery.
Email is unchanged. No runtime activation before E04–E06 and independent review.

The unselected Goose extension lives under services/notification/migrations/admission until
schema promotion. The deployed prefix remains 1–5. Assemble 1–5 unchanged
followed by 00006 for isolated tests. An owner grants routine execution only
to the dedicated writer. Neither that writer nor an additional runtime feature
is provisioned by this change. The adapter accepts a trusted primary clock
sample valid for at most 30 seconds. Use positive skew rounded up and cutoffs
rounded down to PostgreSQL precision. No default health sample exists.

### Local joint execution

Owner authorized isolated synthetic delivery on 2026-12-14. Keep generic
effect execution disabled. Only the separate serialized admission path may
use the schema-six routine with an execute-only writer, a fresh primary clock
sample and the original worker fence. Verify the actual Inbox row, durable
acknowledgements and loopback SMTP sink. This grants no managed activation.

### Managed candidate (NON-BREAKING)

Allow explicit schema 6 selection only with the existing reviewed Goose
prefix and the additive admission migration. Keep the current deployment on
5. Admission requires separate selection, authenticated intake, reports, a
dedicated database identity and fresh read-only clock monitor evidence.
Select only pending unclaimed obligations. Recovery of committed reports
continues independently. Neither the schema nor the scheduler enables delivery.

### CONTEST-R01 runtime recovery (NON-BREAKING)

Keep one process-local worker identity for the serial InApp loop. Scan original
claimed and recovering fences independently of pending intake and report retries.
Only the live owner that wins the first durable grant transition can enter the
serialized writer. Observe existing undecided attempts, reevaluate deferrals
under the existing lease and retry hint, and seal unresolved decisions once
the primary observes expiry. Expired recovering attempts retain closure intent
across restart until a terminal decision or grant is durable. After each reserved
backoff, first OBSERVE the original binding. Only a successful UNKNOWN or
DEFERRED_NO_GRANT observation permits one serialized seal request in that
operation. An uncertain seal allows only one follow-up OBSERVE within the
same five-second budget. A restart cannot inherit execution authority.
Recover grants through the fenced primary reader. Only acknowledged rollback
of the actual admission transaction permits the existing locked no-effect
closure. Ambiguous commits stay in recovery. No successor or schema change.
