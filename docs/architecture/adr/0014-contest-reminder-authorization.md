# ADR-0014 — Durable contest reminder authorization

| Field | Value |
|---|---|
| Status | Accepted |
| Accepted | 2026-12-06 — explicit Orchestrator acceptance after independent completion review PASS at `2cb33618b5a1bf4525b73594eedd188c8372708c`; reviewed protocol and bounds accepted, runtime proof still required |
| Date | 2026-12-06 |
| Amendment | 2026-12-13 — owner approved final serialized admission for InApp only. Activation requires independent review and E04–E06 acceptance. |
| Approved direction | Orchestrator D01/D02: restricted background Notification → Contest authorization; bounded old-schedule completion and catch-up reminders |
| Implements | F-21; supplements accepted ADR-0007 without rewriting it |
| Owners | M2-01: Contest protocol/storage; M1-10: Notification delivery/fencing and channel effects |
| Review | Independent completion review PASS supplied by Orchestrator; formal GitHub review/merge and owning runtime/readiness gates remain |

## Context and approval boundary

Independent Round 3 review passed M1-06 `a7743a5890d01892a3545b0502ff5743448e1ff8` and M1-11
`46297e3d612da09ef9c940496803cfd1230f85de`. The Orchestrator subsequently approved D01–D06 and the
shared SMTP transport/uncertainty trade-off. The detailed D01 protocol was subsequently reviewed at `2cb33618b5a1bf4525b73594eedd188c8372708c`: ADR0014-R01 and ADR0014-R02 both passed independent completion review, and the Orchestrator explicitly accepted the protocol and reviewed bounds. ADR-0009 records transport architecture acceptance. No runtime implementation/readiness acceptance is inferred.
Accepted [ADR-0007](0007-service-boundaries-and-data-ownership.md) retains service ownership and core-journey
isolation. This supplemental decision adds only a restricted background dependency, never a core request path.

Number allocation: fetched committed refs and active PR heads were checked; highest ADR identifier was 0013.
No committed 0014 existed, including PR #91 workload work. This file reserves 0014 on existing draft PR #90;
refresh that check before merge if another ADR appears. No other owner's branch/worktree was modified.

## Approved business semantics

Contest owns schedule revision and registration eligibility. A logical reminder is uniquely
`(contest_id, schedule_revision, user_id, 30-minute-reminder)`. Normal and catch-up triggers are the SAME kind,
not two independently deliverable reminders. Contest records one reminder UUID, one fact UUID and all required
publications atomically, preserving that identity across concurrent/repeated scheduling and replay.

The normal trigger is `starts_at - 30 minutes`. Eligible late registrants can receive catch-up before start;
a reschedule into that interval can create the new revision's catch-up obligation. Both use the same uniqueness
constraint and original trigger/expiry fields. No obligation is newly eligible at/after its revision's start.

Authorization linearizes in Contest BEFORE physical delivery. A legitimately authorized attempt remains valid
within its immutable bounded window after a reschedule. The Orchestrator accepts that its old-schedule reminder
may arrive after rescheduling. This never permits a new authorization for an obsolete revision, extends a
window, transfers a permit to a stale/new worker, or authorizes another physical attempt. New schedule revisions
represent genuine scheduling transitions, not an escape from delivery history. In-app and email have separate
authorizations/effect histories; SMTP failure does not suppress in-app delivery.

## Options

| Option | Disposition |
|---|---|
| Read current schedule or cache, then send | Rejected: reschedule can commit between read and send; no durable authority or recovery identity |
| Revoke every authorization upon reschedule | Not selected: requires stopping already handed-off external work; SMTP cannot be recalled atomically |
| Durable per-attempt authorization, bounded completion across reschedule | Architecture direction and detailed protocol explicitly accepted after focused independent review; runtime gates remain |

## Protocol identities, evidence and limits

The following are protocol concepts and native typed fields, not changes to protobuf, routes or Kafka payloads.
M2-01/M1-10 must publish the classified private RPC contract and establish protobuf tooling before implementation.
New methods are proposed NON-BREAKING private additions; no public route or anonymous caller is authorized.

| Evidence | Binding / authority |
|---|---|
| reminder_id and logical tuple | Contest-owned, unique across normal/catch-up executions for one revision/recipient/kind |
| channel | Exactly in_app or email; prevents one channel from consuming the other's authorization |
| delivery_id | Notification's durable logical channel effect identity; duplicate facts map to the same delivery |
| attempt_id | Notification UUID allocated durably before RPC; one proposed physical attempt, distinct from Judge AttemptID and event/publication UUIDs |
| worker_fence | Notification-issued immutable execution generation/owner identity; opaque to Contest, bound to the grant and enforced by Notification |
| authorization_id | Contest UUID identifying durable authorization evidence, not a bearer credential |
| authorized_at, starts_at, not_after | Contest server time and immutable revision snapshot; deadline is exclusive |
| predecessor and outcome evidence | Notification-owned terminal attempt record; required before a safe new retry authorization |

Accepted design bounds: authorization lifetime at most **30 seconds**;
`not_after = min(authorized_at + 30 seconds, revision.starts_at)`. For email, the entire physical operation, including connection setup and bounded cleanup, must finish/cancel by not_after; in-app serialized admission has the separate exclusive-cutoff rules below; start is prohibited at or after either
not_after or the applicable starts_at. The applicable contest-start deadline is the grant's captured revision
start, even if a later revision starts earlier. This is the approved bounded old-schedule trade-off, not an
extension to a new start or a grant renewal. Client deadlines/transport timeouts can only shorten the window.

Authorization/recovery calls use at most 2 seconds per call and 5 seconds total per operation, at most three
idempotent calls, bounded backoff and remaining delivery expiry. Exact deployment budgets may be reduced;
increasing the 30-second grant bound requires reviewed protocol amendment. Contest uses its transaction clock;
Notification must validate trusted clock health and conservatively map the remaining absolute deadline to a
monotonic local timer with an approved skew allowance. Unknown/unbounded skew fails closed. M1-10/M2-01 must
supply measured skew/cancellation evidence before activation; time agreement is not inferred from a token.

## Operations and durable linearization

### Decision classes, evidence and retry transitions (ADR0014-R01)

The immutable binding is the logical tuple, reminder_id, delivery_id, channel, attempt_id, worker_fence and
predecessor identity (if any). Bind it durably on first admission to the protocol. A changed binding is a
conflict, never idempotent reevaluation. Decision assessments carry a monotonically increasing
`decision_revision`, server `observed_at` and bounded category; preserve their append-only history.
A predecessor's later outcome is recorded by its own operation, not by changing the waiting attempt's binding.

| Authorization result | Authoritative meaning | Same attempt / replacement rule |
|---|---|---|
| GRANTED | One committed immutable grant/binding, authorized_at and not_after | Return the same grant forever for recovery, including after reschedule/expiry; never re-evaluate or renew it |
| DENIED_INELIGIBLE | Definitive, durably committed terminal decision under the attempt/channel serialization: no grant exists and this attempt is permanently sealed against future granting | Return identical denial. A fresh attempt needs this terminal no-grant evidence, fresh eligible/current checks, a live execution fence and remaining budgets; it cannot override obsolete revision/start denial |
| DEFERRED_NO_GRANT | A committed nonterminal assessment proves no grant exists THROUGH the returned decision_revision, e.g. unresolved predecessor, unconfirmed schedule or unknown eligibility | Only the SAME bound attempt may be re-evaluated after the prerequisite changes and within budgets. It is not permission to allocate a replacement: another same-attempt call could later grant |
| CLOSED_NO_GRANT | A committed terminal seal proves this attempt never received a grant and future delayed requests cannot grant it | Immutable no-grant certificate permits replacement under new attempt/fence and fresh current eligibility/budgets; no retry by resurrecting this sealed attempt |
| UNKNOWN / RPC error or timeout | Caller lacks an authoritative committed decision; a prior request might still commit | Same-attempt recovery only; never infer no-grant or allocate a replacement ID |

A transport Unavailable/DeadlineExceeded/permission error, database rollback response without serialized attempt
closure, missing grant field, stale-replica absence or empty lookup is NOT a definitive no-grant certificate.
A DEFERRED reply is authoritative only after Contest committed that assessment and its decision_revision;
otherwise the client treats the response as uncertain. Out-of-order responses cannot regress a stored higher
revision or replace GRANTED/terminal evidence with an older deferral. Notification conditionally persists the
highest evidence under its current worker fence; ambiguous/conflicting evidence is recovered, never guessed.

### AuthorizeReminderAttempt

Contest serializes the owning transaction against schedule/registration changes, competing channel grants,
all Authorize/Resolve-seal calls for the same attempt, and predecessor outcome updates. Use a consistent lock
order. Authenticate the Notification identity and validate the complete binding before exposing evidence.

1. If GRANTED, DENIED_INELIGIBLE or CLOSED_NO_GRANT already exists, return its immutable decision. An old-revision
   grant recovery is not a new authorization. A binding conflict fails closed without recipient disclosure.
2. If absent or DEFERRED_NO_GRANT, evaluate this SAME binding against current authoritative state. Known obsolete
   revision, time at/after starts_at, or definitively ineligible registration produces terminal
   DENIED_INELIGIBLE. Temporary uncertainty, unconfirmed scheduling or an unresolved predecessor produces a
   committed DEFERRED_NO_GRANT with a new assessment revision and a bounded retry hint, not a permanent denial.
3. Before granting, require the confirmed current revision, matching reminder, eligible recipient and server
   time at/after the 30-minute trigger and strictly before starts_at. At most one outstanding grant occupies
   the logical reminder/channel slot. A prior effect or email indeterminate state blocks a new grant. Retry
   predecessor evidence must be legal for that channel under the outcome rules below.
4. Commit the immutable grant and its binding/deadlines. **That commit is L, the authorization linearization
   point.** A reschedule committed first prevents a new old-revision grant; a grant committed first survives
   reschedule only within its original bound. Reevaluating a previously ungranted deferral sets authorized_at
   at this new commit; it never backdates or extends an existing grant.

An unresolved predecessor can therefore be DEFERRED at revision 1, become authoritatively retryable after its
own legal outcome report, and allow the SAME waiting attempt to obtain its first grant at revision 2. It
cannot change predecessor, channel or worker_fence while waiting. Lost responses resolve under the same attempt.
Auth account lookup remains separate in Notification; Contest never reads another service's database or calls
Notification synchronously back. No deferral/recovery resets delivery budgets or the applicable contest deadline.

### ResolveReminderAttempt and definitive no-grant sealing

OBSERVE mode reads authoritative primary/serialized decision evidence for the complete binding: existing grant,
terminal denial/seal, current deferral or UNKNOWN. It may return an expired grant as audit evidence only.
UNKNOWN proves no visible decision at the read point, not that an in-flight Authorize cannot later grant.
Within the existing 2-second call / 5-second operation / maximum-three-call budgets, the client may recover
or retry Authorize using the SAME attempt and binding. If validity cannot be established, do not execute.

When replacement rather than same-attempt reevaluation is needed, Resolve supports explicit SEAL_NO_GRANT
intent under the SAME authenticated binding. In one transaction using the exact Authorize serialization:

- If the attempt is absent or DEFERRED_NO_GRANT, commit CLOSED_NO_GRANT and its immutable decision revision.
  A late Authorize now reads that seal and cannot create a grant, even if its earlier RPC was still in flight.
- If Authorize committed first, return the existing GRANTED evidence; the seal cannot revoke or relabel it as
  ungranted. Grant/outcome recovery and channel rules apply instead.
- A definitive denial returns its existing terminal no-grant evidence. Conflicting bindings fail closed.

Only the committed terminal denial/seal, recovered authoritatively and durably recorded by Notification, proves
no grant can subsequently appear for that attempt. A lost seal reply is uncertain: keep the same attempt and
recover until terminal evidence or a grant is known. Do not allocate replacement IDs while the decision remains
uncertain. Replacement after terminal no-grant proof is a NEW attempt, not renewal; it must pass current
revision, eligibility, deadline, local fence and all limits. A new worker cannot reuse an old worker's grant.

No-grant evidence differs from no-effect evidence: a GRANTED attempt conclusively cancelled before execution
may report NOT_STARTED, but its grant still existed. Any later attempt must cite that legal predecessor outcome
and obtain a fresh current-revision grant; it must not fabricate CLOSED_NO_GRANT. Retention covers all allowed
retry/replay/recovery windows and identifiers are never reused after purge. Read-only recovery may continue
under bounded operations after expiry; it never authorizes a new effect or renews an elapsed delivery budget.

### RecordReminderAttemptOutcome — channel-specific validation (ADR0014-R02)

Notification atomically/durably records its local outcome before reporting the same grant/attempt/binding.
Contest checks the authenticated service, stored grant, channel and legal predecessor transition before accepting
an outcome. Same evidence is idempotent; conflicting reports fail closed for owning review and do not reopen a
retry slot. Reports contain bounded categories/evidence identities, never raw mail replies, bodies or addresses.
A delayed/lost report is recoverable coordination, not a distributed transaction; no ACK is permission to resend.

| Channel | Legal terminal outcomes | Legal local progression and retry eligibility |
|---|---|---|
| email | NOT_STARTED, TRANSIENT_NOT_ACCEPTED, PERMANENT_NOT_ACCEPTED, RELAY_ACCEPTED, INDETERMINATE | READY may be conclusively cancelled as NOT_STARTED before launch intent. MAY_HAVE_STARTED resolves to reliable non-acceptance, accepted DATA, or INDETERMINATE. Only proven NOT_STARTED or transient non-acceptance permits a fresh current-revision authorization within limits |
| in_app | NOT_STARTED, EFFECT_COMMITTED, EFFECT_NOT_COMMITTED | READY may cancel before the effect transaction. IN_APP_COMMITTING/RECOVERING resolves from the owning database to committed effect or proven completed rollback/fenced no-effect. Only NOT_STARTED or proven EFFECT_NOT_COMMITTED permits a fresh current-revision authorization within limits |

Reject RELAY_ACCEPTED, both *_NOT_ACCEPTED outcomes and INDETERMINATE for in_app. Reject EFFECT_COMMITTED and
EFFECT_NOT_COMMITTED for email. Rejection changes no outcome/authorization state and grants no retry permission.
A lookup timeout is not an outcome. In-app RECOVERING is a local nonterminal observation, NOT an SMTP-style
indeterminate terminal delivery and NOT no-effect evidence. Positive DATA acceptance survives QUIT failure;
email lost final DATA reply or crash after acceptance without durable evidence remains INDETERMINATE with no
automatic resend. Deadline expiry does not rewrite accepted effects or unknown execution into NOT_STARTED.

## Email execution and stale-worker fencing

The following physical-controller rules apply to email. In-app uses its separate local transaction protocol below.

1. Durably select one logical channel delivery, obtain an exclusive local claim/generation and allocate attempt
   identity/binding before RPC. Store grant evidence only by conditional update under that same current fence.
   A late RPC response cannot update a newer generation or confer authority on a stale worker.
2. After any required eligible-address lookup, obtain/recover the grant. Recheck claim, immutable binding,
   remaining deadlines and local eligibility before handing execution to Notification's controlled channel
   adapter. For granted old revisions, do not deny solely because a later schedule exists; L governs validity.
3. The single execution entry point atomically changes local READY to MAY_HAVE_STARTED under the live fence,
   checking the bound attempt/grant and deadline. It commits durable intent BEFORE any SMTP/network work.
   Only that winning transition may hand this attempt to the bounded transport controller. A stale worker,
   duplicate RPC response or another scheduler cannot independently call SMTP using an authorization UUID.
4. The controller owns the one permitted session and credentials, admits no duplicate launch, checks expiry at
   the actual I/O boundary and after pauses, and enforces the earliest caller/SMTP/grant deadline with cancellation,
   socket closure and bounded cleanup. Ownership renewal failure stops new I/O and cancels the session. Workers
   must not bypass this entry point or retain reusable credentials/launch capabilities after losing ownership.
5. Lease expiry is NOT proof a previous sender stopped. Never hand a possibly running attempt or its grant to a
   new worker. A restarted controller does not launch MAY_HAVE_STARTED work. If a prior controller cannot be
   proven stopped/fenced, suppress takeover sending; retain uncertainty and surface it. Fresh generations cannot
   reuse old grants. This may miss a reminder, as approved under D03.
6. A conclusively unstarted READY attempt can be cancelled by conditional update before the launch transition;
   only that evidence permits NOT_STARTED. Once intent/launch may have occurred, lack of a durable outcome is
   INDETERMINATE. A crash after DATA acceptance before recording acceptance must not cause automatic resend.

The database transition is not physical SMTP execution. Neither Contest L nor Notification intent is atomic with
a network side effect. A database fence or an expiring token alone cannot prevent a paused process from later
using an uncontrolled socket; M1-10 must demonstrate controller fencing, deadline enforcement and safe cleanup
with paused/stale workers before enabling sends. If that proof is unavailable, managed delivery remains disabled.
No exactly-once mailbox delivery or physical simultaneous clock-boundary atomicity is claimed.

## In-app transaction, uniqueness and deadline recovery

M1-10 owns one durable logical in-app effect identity keyed by reminder tuple/recipient/channel, with fact aliases
mapping to that same delivery. Another fact UUID, worker, grant or attempt cannot create another inbox row.
Use a database uniqueness constraint plus an owning Notification transaction, not an in-memory dedup marker.

The effect transaction locks the delivery/attempt record, validates the live local fence and complete immutable
grant binding, and stages BOTH the unique inbox effect and EFFECT_COMMITTED outcome/reference atomically.
They commit together or both roll back. No Contest RPC or SMTP is performed while this transaction is open.
The winning attempt/grant is retained with the effect; duplicate/recovery reads return that original evidence,
not a falsely attributed second commit. A conclusively aborted transaction is EFFECT_NOT_COMMITTED, not an
SMTP rejection, and closes that execution attempt; another execution needs a fresh authorized attempt.

**Exclusive InApp admission (2026-12-13 amendment).** Eligibility is decided at
the last serialized database decision of a transaction that eventually commits.
Only the restricted owning routine may create the effect. After acquiring the
recipient, delivery and attempt locks, validate the exact fact, fence, lease,
decision revision and grant and stage the unique Inbox item, version increment
and outcome together. Sample the writable primary clock at final admission.
Require a finite, fresh clock-health bound. Reject regression, equality and
`admitted_at + skew >= min(grant.not_after, grant.starts_at, caller deadline, lease_until)`.
Persist immutable admission time, cutoff, original grant and links to the exact
winner atomically. No earlier sample authorizes the transaction.

A WAL wait or failover can delay visibility beyond cutoff or contest start.
Keep the original result. Show the absolute scheduled start and indicate that
start has passed once reached. Never renew, resend or compensate for delayed
visibility. Monitor late commit observations and acknowledgements separately.
An acknowledgement timestamp is an upper bound on commit time, not its exact
instant. Unknown commit status requires serialized primary recovery. Only
proven rollback plus exclusion of the old writer can establish no effect.
This amendment changes neither Email deadlines nor the Contest authorization point.

**Lost response:** recover by querying the Notification primary under the same logical delivery/attempt fence
and serialization, resolving any in-flight transaction before interpreting absence. If the effect and its
atomic outcome exist, return EFFECT_COMMITTED exactly once, even when recovery occurs after expiry. If the DB
is unavailable or an old transaction can still commit, retain RECOVERING and issue no new attempt/transaction.
A stale replica, socket timeout or absent row observed without the execution/transaction barrier proves nothing.

Only completed rollback/abort plus authoritative absence under the fence, with the old execution closed so it
cannot later write, proves EFFECT_NOT_COMMITTED. Persist that proof before reporting it. Same-attempt retries
recover the outcome rather than rerun the effect. A fresh attempt after proven no-effect still needs a fresh
current-revision authorization, remaining limits and strictly positive time before its own cutoff. Read-only
outcome recovery/reporting after expiry is allowed; it is not a new delivery or deadline extension. No terminal
SMTP INDETERMINATE is imposed on this recoverable local database effect, and no uncertain email is resent.

In-app and email never share a failure transaction or retry decision. Accepted old-revision grants retain their
original bound under D01; a new obsolete grant remains forbidden. Database uniqueness, lost-response recovery,
exclusive serialized admission cutoff, rollback fencing and channel mismatch checks require real M1-10/M2-01 acceptance evidence.

## Race and recovery acceptance matrix

| Scenario | Required result / owner evidence |
|---|---|
| Reschedule before L | Old revision gets no new grant; pending old work closes; new revision can trigger normal/catch-up under D02 |
| Reschedule after L, before physical execution | Existing properly fenced attempt may execute within its ORIGINAL bound; user-visible old schedule is an approved trade-off |
| Earlier new start crosses old grant window | Original applicable deadline remains fixed; no extension/new old-revision grant; new revision is independently eligible only before its own start |
| Lost grant response; same request retried | Same immutable grant/deadlines or authoritative same-attempt recovery; a deferral may advance assessment revision but creates no execution permission until granted |
| Uncertain call resolves UNKNOWN | Only same-ID bounded authorize/resolve permitted; never infer denial/success or switch IDs |
| Concurrent normal/catch-up schedulers | Same logical reminder/fact; one logical channel effect and one outstanding attempt grant |
| Email worker loses claim before launch intent | Cannot launch; late grant response fenced out; proven cancellation may report NOT_STARTED |
| Email worker paused after launch intent or physical start | No takeover send; deadline/controller cancels; unknown outcome becomes INDETERMINATE, never automatic resend |
| Accepted DATA then QUIT fails / crash before status | Positive DATA acceptance retained where available; otherwise indeterminate; no duplicate retry |
| Email transient non-acceptance, revision still current | Durable outcome + new bounded attempt/grant may retry under budgets |
| Same evidence after reschedule/start | Audit/report recovery allowed, new obsolete/expired authorization forbidden |
| Recipient/Contest/Auth unavailable | Fail closed for new execution; defer only within budgets; core journeys continue. In-app is independent of email/Auth failure but still requires its own valid Contest authorization |

M2-01 supplies real serialized transaction/idempotency and reschedule race tests. M1-10 supplies transport,
worker pause/restart, stale-fence, clock/deadline, Auth regression and channel independence tests. Synthetic
contract fixtures are illustrations, not durable/runtime acceptance evidence. Cancellation or withdrawal
features not defined by current product policy must be reviewed by M2-01 before their reminder behavior is
activated; do not extrapolate the approved reschedule trade-off to a new feature silently.

## Security, privacy and rollout gates

Use certificate-verified encrypted internal transport, authenticated Notification service identity and
per-method authorization scoped to background reminder delivery. No public gateway route; no new trust in
caller-controlled X-User headers. IDs/bindings are necessary private state, not permission for public reads.
Rate/concurrency bound the authorization API and delivery queues. Errors expose sanitized bounded categories;
no addresses, comments, tokens, bodies or unbounded identifier labels in Kafka/telemetry. Each service owns its
own database/migrations; none are introduced here. Follow ADR-0011 for future owning schema changes.

Before runtime: independent protocol review and acceptance, reviewed M2-01/M1-10 RPC/native field contracts,
service identity/auth/deadline verification and durable protocol tests. Before managed email: all ADR-0009
capacity, security, quota, Auth-isolation and owner readiness gates. No infrastructure, runtime Apply, deployment
or activation is authorized by this Accepted architecture decision. It does not change M1-13 lane/outbox contracts or rating policy.


## Focused acceptance scenarios for independent re-review

These reviewed acceptance scenarios refine the now-Accepted protocol. They change no event schema, registry, ordering cohort or approved
business policy. The 30-second maximum grant, 2-second RPC timeout, 5-second operation budget and at most three
calls remain design baselines; runtime deadline/fencing measurements and owner acceptance remain mandatory.

| Scenario | Required observation |
|---|---|
| R01-01 temporary schedule/eligibility deferral | Commit DEFERRED_NO_GRANT revision 1, return no grant through that revision, and later reevaluate the SAME immutable attempt to GRANTED revision 2 only after authoritative prerequisites clear |
| R01-02 unresolved predecessor | Defer the bound waiting attempt; a later legal predecessor outcome allows same-attempt reevaluation. Do not manufacture terminal denial or allocate a replacement while unresolved |
| R01-03 definitive ineligible denial | Return immutable DENIED_INELIGIBLE on all same-attempt retries. A new attempt needs terminal no-grant evidence and fresh eligibility; an obsolete revision/start cutoff cannot be bypassed |
| R01-04 lost Authorize response after grant | Resolve/retry the SAME attempt and recover the identical grant/deadlines, including across reschedule. Do not renew or allocate another ID |
| R01-05 UNKNOWN with an in-flight Authorize | UNKNOWN alone permits no effect/replacement. SEAL_NO_GRANT racing Authorize either returns its prior grant or durably seals first so the late call cannot grant |
| R01-06 lost seal/deferral response | Keep the same attempt uncertain until authoritative recovery; no replacement based on a timeout, stale deferral or missing row |
| R01-07 out-of-order assessment replies | Older DEFERRED cannot overwrite newer GRANTED/terminal evidence or change immutable bindings |
| R02-01 channel mismatch | Reject email EFFECT_COMMITTED/EFFECT_NOT_COMMITTED and in_app RELAY_ACCEPTED/*_NOT_ACCEPTED/INDETERMINATE without mutating outcomes or opening retry |
| R02-02 in-app transaction rollback | Neither inbox row nor committed outcome exists; completed rollback plus fenced authoritative absence yields EFFECT_NOT_COMMITTED, allowing only a fresh eligible authorization |
| R02-03 in-app lost successful commit response | Primary/serialized recovery returns the existing inbox row and atomic EFFECT_COMMITTED; no second insert or SMTP-style terminal uncertainty, even after expiry |
| R02-04 in-app unresolved commit/DB outage | RECOVERING remains nonterminal; absence/timeout does not prove no effect. No new attempt until the old transaction/fence resolves |
| R02-05 exclusive cutoff | Admit only before the exclusive cutoff after lock waits. Test equality, cancellation, WAL delay, restart and fenced failover. Late visibility of an admitted committed winner never creates replacement authority. |
| R02-06 duplicate facts/workers/attempts | Logical database uniqueness returns one effect and the winning attempt evidence; no separate effect from changed fact or grant IDs |
| R02-07 independent channel failures | Uncertain email remains non-retryable; independent in-app primary recovery may succeed and is not suppressed by SMTP failure |

No production implementation, migration, native protobuf change, deployment or managed activation occurs here.
ADR-0009 remains Accepted and unmodified; its exact historical M1-06 pin remains valid review evidence.
