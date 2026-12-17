# Domain event semantics and approved owner handoffs

NON-BREAKING new domain contracts, revised before first release. This does not approve runtime Apply.
Accepted ADR-0005 and ADR-0007 govern ownership, atomic publication, privacy and compatibility.
The local branch predates ADR-0007 acceptance; the normative reviewed baseline is
[accepted ADR-0007 at develop a395294](https://github.com/nvawntien/astracode/blob/a395294d89933c96354ab38512609b1d08178a39/docs/architecture/adr/0007-service-boundaries-and-data-ownership.md#33-admission-closure-standings-and-rating-completion).
Accepted files are not rewritten or merged here.

## Contest lifecycle (G1-01)

Admission closure is the end of eligibility for new contest submissions, not completion of judging.
M2-01 Contest reconciles all admitted logical submissions and their applicable attempts before finalization.
Pending verdicts, missing revision evidence or incomplete reconciliation block finalization, not admission closure.
`astracode.contest.standings-finalized.v1` is produced by Contest/M2-01 in the transaction that freezes
standings and the immutable rating input evidence. Payload: contest ID, positive `standings_revision`,
`rating_input_id`. The input identifies the admitted submission set, applicable attempt revisions, verdicts,
trusted ranking times, eligibility snapshot and final ordered standings in Contest-owned storage. No user list is put in Kafka.
M2-03 rating and M3-04 Analytics consume it. M2-01 can complete without M2-03 deployed.

`contest.finished.v1` retains ADR-0007's combined meaning: standings AND rating application are final.
Contest/M2-03 commits rating history/application, marks combined completion and atomically records the fact
and publications. It includes the SAME standings revision and rating input identity, plus
`rating_application_id`; its durable application evidence also fixes the eligibility snapshot and algorithm version. Normal rating application is durably unique per contest, not per event or revision.
Replays and duplicate facts cannot apply ratings again. Rating pending/failure leaves finished absent;
standings-finalized remains valid. A new revision is NOT authorization for rerating. Post-finalization
correction/rerating is unspecified and requires a separate approved policy; do not emit replacement snapshots
or apply a second normal rating job. Both events use contest UUID subject/key; `time` is their committed
transition time. Fact ID stays stable on redelivery; no event is generated merely because the clock closes.

## Judged applicability (G1-02)

Current code: `services/submission/internal/application/usecase/result/apply_judge_result.go` locks the
submission, checks CurrentAttemptID equality and ignores terminal duplicates; the attempt row has an internal
int64 database ID but the public AttemptID is a UUID. No existing published revision is claimed.
M2-01 Submission integration must assign `attempt_revision` monotonically per logical submission when
selecting a new current attempt, in its owning transaction, and preserve it in the verdict fact.
The decimal-string revision has range 1..9223372036854775807, never wraps and is compared as an integer.
The same revision cannot identify two attempts or conflicting verdicts. Revision allocation, current-attempt
fencing, verdict and required publications must have transactional evidence in that owning change.
No judge command/result wire changes are required or authorized here.

| Identity/time | Authority and use |
|---|---|
| submission_id | Logical submission; Analytics counts once; Contest contribution replacement key |
| attempt_id | Judge AttemptID, preserved from current-attempt fence; not sortable |
| source + id | Committed verdict fact; stable across representations/redelivery |
| attempt_revision | Submission-owned applicability order, not Kafka arrival order |
| submitted_at | Original Submission receipt time, immutable across rejudges; practice activity bucket |
| admitted_at | Trusted Contest admission evidence returned by Submission → Contest check, required with contest_id |
| completed_at | Submission's verdict completion transition time; envelope time is fact occurrence |
| Contest ranking time | Contest-authoritative admission record and accepted ranking rules; never inferred from event arrival, UUID or completion time |

Consumers retain the greatest applicable revision per submission and replace the old contribution rather than
increment totals on rejudge. Duplicate same fact is a no-op. Lower revision arriving late is ignored. Equal
revision with differing attempt/verdict is quarantined and requires authoritative reconciliation, even when AttemptID is equal. A changed verdict under the same fact ID violates immutable fact identity; it is not a valid duplicate and also requires reconciliation.
A higher completed revision alone cannot prove there is no still newer pending attempt. M2-01 reconciliation
must obtain Submission-authoritative current revision/status for the admitted set through the accepted ADR-0007 §3.3 Contest → Submission background/recovery query dependency before freezing standings. Missing evidence blocks
finalization; timestamps are not fallback authority. Detailed API fields, authenticated Contest service identity/authorization, bounded deadlines and safe bounded retries are M2-01 contract obligations;
not a new Notification dependency or an implemented endpoint. Late verdicts after admission closure can update
an already admitted contribution before finalization. Events cannot admit unregistered/out-of-window work.
After finalization, conflicting/rejudged facts are held for review under the unresolved correction policy.
Out-of-order replay computes the same current projection; incomplete historical revision evidence requires
reconciliation, never guessing.

## Reminders and rescheduling (G1-03)

Contest/M2-01 owns scheduling. Logical reminder uniqueness is `(contest_id, schedule_revision, user_id,
30-minute-reminder)`. Contest persists this unique obligation and a `reminder_id` in the same transaction as
its fact and publications. Advisory job locking alone is insufficient: concurrent/repeated schedulers conflict
on durable uniqueness and reuse the existing fact ID, not allocate another one. Subject/key remain contest UUID.
Notification/M1-10 additionally deduplicates effects by logical reminder identity and channel as well as fact ID.
A genuinely new reminder requires a new Contest schedule revision, not a scheduler restart or a retry.
`starts_at` is the schedule snapshot, `remind_at = starts_at - 30 minutes`, `expires_at = starts_at`.
Do not create before remind_at or at/after expiry. A replay keeps those values and never extends eligibility.

D01 approves restricted background-only Notification → Contest authorization. Contest remains authoritative
for current schedule, registration eligibility and durable authorization. A new authorization cannot be issued
for an obsolete schedule revision. Notification owns channel effects, attempt identity and execution fencing.
A legitimately authorized attempt may execute/complete within its original bounded window after rescheduling;
the Orchestrator accepts an old-schedule reminder arriving after the new schedule was committed. Pending work
WITHOUT such authorization becomes obsolete. Rescheduling does not extend deadlines, grant another attempt or
permit reuse by stale workers. No physical start is allowed at/after the applicable captured contest-start
or authorization deadline. Contest transactions and SMTP are never atomic with each other.

The [Proposed ADR-0014 protocol](https://github.com/nvawntien/astracode/blob/75341a5e1399ba3e469032831d4be65fe08b738e/docs/architecture/adr/0014-contest-reminder-authorization.md) defines idempotent authorization/recovery, immutable bindings,
a durable authorization linearization point serialized with scheduling, bounded deadlines and stale-worker
fencing. The D01 direction/trade-off is approved; that new exact protocol still requires independent review
before acceptance or runtime implementation. The pinned protocol is the initial proposal; [PR #90](https://github.com/nvawntien/astracode/pull/90) tracks its focused refinements, separately from M1-06 completion. It is not a bare schedule lookup or cache check. Fail closed
when valid authorization cannot be established; managed delivery remains disabled until protocol/readiness gates.

D02 approves eligible late-registration catch-up before start and new-revision catch-up when rescheduling into
the final 30 minutes. Normal recipients are selected at the 30-minute trigger. A delayed scheduler can still
record an eligible obligation within the window; it cannot backdate occurrence or extend expiry. Normal and
catch-up use the SAME reminder kind and logical uniqueness, so crossing trigger/catch-up cannot duplicate a
recipient's reminder for the revision. Repeated/concurrent scheduling recovers the same fact/reminder IDs.
A new revision may create a genuinely new reminder; arbitrary event-ID churn cannot do so.

`remind_at` always remains starts_at minus 30 minutes, including catch-up. Fact time can be later but must be
strictly before expires_at/starts_at; no catch-up or new authorization is eligible at/after that deadline.
Existing legitimately authorized old-revision attempts keep their original bounded applicability; safe retries
require a new authorization under the still-current revision plus reliable durable transient non-acceptance
evidence. Indeterminate SMTP never automatically retries under approved D03. In-app delivery remains independent.
Fixtures verify contract shape/semantic examples, not real scheduling, authorization or durable channel effects.

## Moderation and producer ownership (G1-06)

D04 approves the Problem-owned authorized F-21 detail API: Notification stores only content/review/decision identifiers and a
controlled category; its notice links the authenticated author to Problem's own review detail UI/API.
Problem authenticates gateway-derived identity, checks current ownership and content visibility on every read,
then verifies review and decision belong to that content. An author may read their own historical decisions;
Moderator/Admin access requires independent staff permission. IDs in a link confer no authorization.
A decision is immutable history, not overwritten by a later review. A change of owner, deletion or visibility
restriction must fail closed unless an explicitly reviewed historical-access rule authorizes disclosure.
Problem returns only authorized reason/comment, never premium content, diagnostics or other authors' data.
Missing/unavailable details show a generic outcome and retry link; no cached free text in Notification or Kafka.
This is an approved M1-07/M1-10 frontend-to-Problem ownership handoff, with the detailed endpoint still requiring the owning API review, not an added
Notification-to-Problem RPC. The existing moderator count dependency remains solely the digest query.

Auth owns registration and verification transitions and must create their facts/publications atomically.
The canonical plan assigns entitlement emission to M1-04 but assigns no registration/verification publication
task. D05 explicitly assigns this follow-up to Auth; its separately authorized change/plan integration is prepared in the permanent handoff. M1-06/M1-10 cannot implement or claim it implemented. No sign-in/session activity event is invented here.

## Relay seam and committed integration baseline

Reviewed M1-13 PR #89 at `db21357d0f661e6ba4d6a6668a0a5498c3f4f111` (contracts/relay.md and handoffs.md):
M1-06 owns semantics/schema/allowlist/65,536 raw-byte validation. M1-13 owns durable publication IDs,
claims, retries and recovery. Fact `(source,id)` differs from publication `(fact,destination,full versioned type)`.
State change, fact identity and ALL required version publications commit atomically; invalid schema/routing/key,
revision metadata or oversize bytes reject the whole transaction. Stored bytes are immutable. Corrupt persisted
obligations quarantine visibly; no silent editing, skipping ordering barriers or generating replacement facts.
A representation lane is resolved by M1-13's versioned reviewed registry from producer, aggregate kind and
full fact type; it is NOT an independent lane automatically derived from each full type. Different types in
the same ordering cohort share the appropriate representation lane. The table below gives event-side
expectations for all 14 types; these fields are registry metadata, not additional CloudEvents payload fields.
M1-13 owns concrete lane identifiers, registry versions, sequence allocation, claims and runtime enforcement.
An earlier failed/leased/retry-wait publication blocks later facts across types in that same destination/lane
and aggregate stream. Same key across topics or distinct cohorts does not create a total order. Consumers still
handle replay/out-of-order facts and persist effect deduplication across version switches. Unsupported versions
and malformed supported facts create no effect marker. Required version evolution follows ADR-0005's parallel
release and all-consumer migration gate. Runtime crash/restart/atomicity evidence belongs to each owner.

M0-14 committed correlation contract at `8af49e2406530d5522af4c500427d20924126884` read from origin/feature/observability-baseline: request provenance is
not established by AttemptID/fallback equality. Preserve canonical known request IDs only; no legacy judge edits.
M1-03 committed contracts at `33b259473cc7d07b012842de92417b44fe25190f` (contracts/README.md,
contracts/problem.openapi.yaml and integration.md) support exactly `dsa` and `beyond-leetcode`.
Accepted ADR-0007 §4/§4.1 at a395294 supplies the committed M1-04 TrackAccess handoff; no separate M1-04
change/contract was found in the fetched refs. Its readiness is not asserted. `system-design` is reserved and
unsupported, including for staff. Problem owns classification; M2-01/M1-08 capture it through reviewed metadata.
Both judged and quiz schemas use only the two supported values. Contest-scoped judged facts require `dsa` plus
`contest_id` and `admitted_at` together; a practice fact carries neither contest admission field. Beyond-LeetCode
practice facts require M1-04 enforcement/readiness in their producing changes; schema acceptance does not
activate premium practice or relax current M1-03 containment. Unknown classification is never default DSA.
No other worktree was entered or modified. Planned integration-events.md is absent; no such artifact is claimed.


### Event-side aggregate kinds and ordering cohorts (G1-07)

All rows refer to v1 representations in the producer's registered topic. Within each producer/kind/key,
rows with the same cohort MUST map to the same v1 representation lane. The displayed cohort names are semantic
handoff identifiers, not concrete lane IDs or caller-supplied routing options. Full type still selects schema.

| Full type | Aggregate kind | Aggregate key | Ordering cohort |
|---|---|---|---|
| astracode.problem.content-submitted.v1 | payload content_kind: problem or quiz | content_id | content-review |
| astracode.problem.pre-check-completed.v1 | payload content_kind: problem or quiz | content_id | content-review |
| astracode.problem.review-pending.v1 | payload content_kind: problem or quiz | content_id | content-review |
| astracode.problem.moderation-decided.v1 | payload content_kind: problem or quiz | content_id | content-review |
| astracode.quiz.answered.v1 | quiz-attempt | quiz_attempt_id | quiz-evaluation |
| astracode.submission.judged.v1 | submission | submission_id | submission-verdict |
| astracode.contest.registered.v1 | contest | contest_id | contest-lifecycle |
| astracode.contest.starting-soon.v1 | contest | contest_id | contest-lifecycle |
| astracode.contest.standings-finalized.v1 | contest | contest_id | contest-lifecycle |
| astracode.contest.finished.v1 | contest | contest_id | contest-lifecycle |
| astracode.learning.node-completed.v1 | roadmap-node | node_id | node-progress |
| astracode.auth.user-registered.v1 | user | user_id | account-lifecycle |
| astracode.auth.user-verified.v1 | user | user_id | account-lifecycle |
| astracode.auth.entitlement-changed.v1 | user | user_id | account-lifecycle |
| astracode.auth.premium-notice.v1 | user | user_id | account-lifecycle |

Content kind is part of stream identity; content review cycles cannot escape failed older work by changing
review_id. Different users' node completions retain the existing node key, so the stream is intentionally
coarser than a user/node effect. Contest registrations, reminders and finalization share their contest lane;
a failed reminder publication can block later publication in that lane, not the independent durable standings
transition itself. This coupling is explicit; M1-13 recovery cannot silently skip the failed head. Neither
schedule_revision nor attempt_revision nor an event-name suffix may be used to bypass a barrier.

Version siblings share fact identity/sequence/key, have independent publication identities/status and require
explicitly reviewed representation-lane mapping for dual publication. No v2 lane is authorized by this v1 table.
M1-13's uniqueness `(fact_id, destination, lane)` prevents two outputs of one fact occupying one lane/sequence;
version migration must allocate reviewed sibling representation lanes or another separately reviewed grouping,
not weaken uniqueness. Distinct lifecycle transitions remain distinct facts. Mapping changes must quiesce,
drain/resolve old barriers and preserve sequence through M1-13's fenced registry-version migration; no per-type
lane suffixes, automatic rebucketing or incompatible mixed active mappings. Real mapping integration/atomicity
and cross-type failed-head tests belong to M1-13 and the producing changes, not M1-06 runtime implementation.

### Approval, contract review and runtime acceptance are separate

The Orchestrator explicitly approved D01–D06 after independent Round 3 passed M1-06 a7743a5 and M1-11
46297e3. D01 authorization and its bounded reschedule trade-off, D02 catch-up, D03 SMTP uncertainty,
D04 Problem detail ownership, D05 Auth publication ownership and D06 M3-04 KPI responsibility are settled.
ADR-0009 architecture acceptance is separately recorded on PR #90; owner implementation/readiness reviews
remain mandatory and are not claimed to have occurred. The new ADR-0014 protocol remains Proposed.

Independent finalized-head review passed at M1-06 `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d`; the Orchestrator explicitly approved Gate 1 and the 14 contract-only tasks are complete with reverification evidence. ADR-0014 focused protocol review remains separate; neither its acceptance nor runtime completion by M1-10/M1-13/M2-01/M2-03/M3-04 blocks M1-06 contract completion. See permanent [handoffs](handoffs.md).
Post-finalization standings/rating corrections remain outside D01–D06 and require their separately reviewed
policy. D06 assigns KPI completeness choices to M3-04; approval of ownership does not invent those choices.

Premium notice publication is NON-BREAKING. The term ID is the immutable entitlement change event ID, distinct from the client request ID. Renewals supersede the previous term. Scheduled events have no originating request. The reminder interval is [premium_until − 72 hours, premium_until). A revoked or replaced term is never current. Do not infer delivery authority from an event.

For scheduled Premium notices the event ID is UUIDv5 in the OID namespace over the UTF-8 string `astracode.auth.premium-notice.v1/{term_id}/{notice}`. The term ID is canonical lowercase UUID text. Retries preserve this identity.
