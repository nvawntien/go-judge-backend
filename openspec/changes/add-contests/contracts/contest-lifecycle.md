# Contest lifecycle integration contract

Status: implementation candidate for Codex1 and service-owner coordination. No gateway,
protobuf or permanent event schema is changed by this document. Codex5 owns Contest;
Codex1 owns shared contract/generation and migration coordination; Codex2 owns deployment.

## Compatibility and identities

New public/private Contest operations are **NON-BREAKING additions**. Correcting the
unpromoted schedule Go/JSON candidate from UUID problem strings to positive int64 values
is **BREAKING for that candidate only**, **NON-BREAKING for deployed APIs/events**;
Codex1 concurrence: Issue94 comment7623700329. Existing immutable fixture sources and
their acceptance evidence remain historical; changed code needs its own SQL validation.

`contest_id`, `operation_id`, `user_id`, `registration_id` and `attempt_id` are canonical
nonzero UUIDs. `problem_id` and `submission_id` use the existing owners' positive int64
identities. Never introduce UUID aliases for numeric resources. Public JSON numeric IDs
follow existing service representation; clients must preserve their exact integer value.
Native numeric fields are int64. Schedule/attempt/standings revisions are positive int64;
event revisions retain the permanent decimal-string representation.

All times are UTC RFC3339. Client timestamps never authorize participation or set ranking
time. Contest's owning primary samples time after locking the Contest anchor. The window
is `[starts_at, ends_at)`; existing format remains four distinct DSA problems/90 minutes.

## Public HTTP surface

Use the existing response envelope, pagination and error conventions. Gateway JWT and
current session revocation remain authoritative; no handler trusts identity/role supplied
in JSON. Direct service access must stay inside the existing trusted gateway boundary.
Concrete OpenAPI/router/gateway changes will ship together after owner agreement.

| Method/path | Actor | Behavior |
| --- | --- | --- |
| `GET /api/v1/contests` | public | Paginated confirmed upcoming/running/ended contests; no future problem statements or testcase data |
| `GET /api/v1/contests/{contest_id}` | public | Metadata, confirmed window/revision, participation and completion state; Problem owns statement visibility |
| `POST /api/v1/admin/contests` | admin | Create metadata/draft, title, proposed start, four numeric problem IDs; scheduling remains pending until Problem confirmation |
| `PATCH /api/v1/admin/contests/{contest_id}` | admin | Expected-revision update before start; no unconfirmed schedule represented as active |
| `POST /api/v1/contests/{contest_id}/registrations` | authenticated user | Idempotent current-user registration before exclusive end, with required owning outbox publication |
| `GET /api/v1/contests/{contest_id}/standings` | public | Current reconciled projection, tied competition rank, pending/final state, no freeze |
| `POST /api/v1/submissions` (Submission-owned additive fields) | authenticated participant | Existing payload plus paired `contest_id`/stable `operation_id`; preserve existing practice behavior when omitted |

Contest metadata DTO: `contest_id`, `title`, `starts_at`, `ends_at`, `schedule_revision`,
`state` (`draft`, `scheduling`, `upcoming`, `running`, `reconciling`, `finished`) and
`registered`. A user's registration state requires authenticated lookup; do not cache it
in a shared public response. Results DTO: contest/revision, finalization state, ordered
rows `{rank,user_id,solved,penalty_minutes,problems}` and per-problem
`{problem_id,solved,wrong_attempts,pending,penalty_minutes}`. Public names/profile visibility
must use Auth's existing authorized identity resolver; expose no email/contact details.

## Private Submission → Contest admission

Proposed methods: `AdmitSubmission` and `ResolveAdmission`. Require an authenticated,
authorized Submission workload, bounded 2-second call budget and cancellation. The
application workload label is not a network credential. No public gateway route exists.

Request binding: `{operation_id,contest_id,user_id,problem_id,submission_id}`. Submission
allocates/retains a stable operation and server numeric submission identity before the
RPC. It must not hold a database transaction open while calling Contest. All binding
fields remain immutable on a retry; separate genuine attempts use separate operations.

Successful evidence: complete binding, `registration_id`, `schedule_revision`, `admitted_at`.
Contest serializes schedule/registration/membership/window checks and stores evidence in
its owning transaction before returning it. The same binding recovers the same evidence
after closure; changed binding conflicts. `ResolveAdmission` absent evidence means
UNKNOWN, never evidence that Submission rolled back. Unavailable/timeouts stay unresolved.
Denied/unavailable admission must not turn a contest request into a practice request.

Submission atomically commits the submission, current attempt, admission association and
judge outbox, or rolls them back. Retries recover the original submission, never another
logical acceptance. Keep Judge JobMessage/ResultMessage and AttemptID fencing unchanged.

## Private Contest → Submission reconciliation

Proposed bounded batch lookup by admitted `{operation_id,submission_id}`. Authorized
Contest workload only; never part of synchronous admission. Reply per binding:

- COMMITTED: immutable binding/admission association, original receipt time, current
  attempt UUID/revision and current status/verdict/completion time.
- IN_FLIGHT or UNKNOWN: finalization stays pending; retry the same operation within bounds.
- ABORTED: authoritative terminal no-commit evidence, with the old writer fenced from
  committing. A missing row, timeout or rolled-back individual transaction is insufficient.

The Submission owner must define the durable operation record/fence and batch pagination
before this is wired. No implementation can infer ABORTED from absence or close the
check-to-write race using broker silence. A later current pending attempt replaces a
previous terminal contribution before standings freeze. After finalization, corrections
stay visible for the separately reviewed product policy; no automatic rating reapplication.

## Problem / Auth / event dependencies

Reuse Problem-owned reserve/reschedule/resolve commands with operation, contest, expected
reservation/schedule revision, four numeric problem IDs, start/end and authenticated
scheduling authority. Only complete matching authoritative DSA/reservation evidence
confirms Contest's pending schedule. Problem enforces visibility on every read, including
internal submission metadata, and never reveals official testcase inputs/expected outputs.
No Problem table reads or second reservation authority in Contest.

Auth owns active-user/public-profile visibility and current trusted roles. Codex4/Codex9
coordinate any necessary private identity integration; no new email lookup in Contest.
Codex8 coordinates the existing shared owning outbox and judged producer. Reuse permanent
`astracode.submission.judged.v1` with numeric IDs, contest/admitted-time pairing, current
attempt UUID/revision and DSA track. Consumer deduplication/revision replacement is atomic
with the projection; ambiguous/conflicting evidence requires reconciliation.

Publish registered/starting-soon through the existing accepted shared-outbox mapping.
Publish standings-finalized only with immutable reconciled standings/rating-input identity.
The combined finished fact additionally requires actual rating completion. Email Reminder
stays disabled pending Codex1/Codex9's real native/security/persistence dependencies.

## Owning database and deployment requirements

Only `contest_db` is accessed directly. Existing unpromoted candidate covers Contest
anchor/schedule/registration/reminder authority. `candidate/lifecycle.sql` adds immutable
admissions: globally unique operation/submission IDs, registration/schedule FKs, numeric
problem ID and full evidence JSON preserving timestamp precision. No runtime DDL.

Codex1 reserves **Contest00001** for the initial integrated owning schema and expected-version startup contract (Issue129 comment7624055717); coordinate any00002+ before numbering. It is not installed or published yet.

The integrated owning schema must include metadata, admission operation/projection/finalization,
outbox schema/catalog and later contest-level rating application/history uniqueness. Align
new Goose versions/expected schema with Codex1 before promotion; released owning migrations
and existing frozen fixture records are unchanged. Do not create another shared relay.

Codex2 early inventory: standalone Contest module/process, owning database/Goose-before-start,
private Problem/Submission/Auth clients, existing Kafka/outbox and trusted gateway route
registration. Environment names, ports and image/service registration will be supplied
with the actual runtime; none are enabled by this candidate. Codex3 coordinates frontend
list/detail/register/participate/results/profile composition.

Smoke after runtime wiring: admin selects four DSA problems and confirms a future contest;
user registers, sees statements only at start, submits a wrong and then accepted solution,
observes the five-minute penalty and live rank, retries the same operation without another
submission, is denied at exact end, and sees final results only after authoritative
reconciliation. Reminder unavailability must not block this journey.


## Public wire contract — runtime increment

NON-BREAKING new endpoints. Use the existing `{status,code,msg,data}` envelope;
HTTP200/business20003 for reads, HTTP201/business20100 for creation/registration,
HTTP200/business20001 for management, HTTP400/40001 invalid input,401/40100 missing
trusted session,403/40300 forbidden role,404/40400 absent/nonpublic draft,
409/40900 stale revision/window/binding,503/50300 unavailable dependency.
No error includes SQL diagnostics or private reservation data.

All new public problem/submission IDs and revision values are canonical positive
base10 **JSON strings** (native private fields stay int64), preserving exact int64
values in JavaScript. Counts/ranks/penalty minutes are JSON numbers. Times are UTC
RFC3339Nano strings. UUID identities are lowercase strings.

- `GET /api/v1/contests?page=1&page_size=20`: data is
  `{items:[Contest],total:0,page:1,page_size:20}`; page>=1, page_size1..100.
  Public list contains confirmed contests only, newest start first/ID tie-break.
- `GET /api/v1/contests/{uuid}`: data is Contest. Contest is
  `{contest_id,title,starts_at,ends_at,schedule_revision,state,problem_ids,capabilities}`.
  `state` is draft/scheduling/upcoming/running/reconciling/finished.
  `problem_ids` is [] before start, four decimal strings at/after start. Never
  return statements/testcases here; fetch through the existing Problem service.
  No personalized field is included in public cacheable reads.
  `capabilities` is `{registration:boolean,submission:boolean,reminders:false}`;
  submission stays false until the real private/Submission bridge is wired.
- `GET /api/v1/contests/{uuid}/registration`: authenticated own-user read;
  data `{registered:boolean,registration_id:string|null}`.
- `POST /api/v1/contests/{uuid}/registrations`: authenticated own-user action,
  empty JSON body `{}`; ignores no actor fields (unknown fields reject). Data
  `{registered:true,registration_id:uuid}`. Per-contest/user uniqueness recovers
  the same result on retries; no second registered event is written.
- `POST /api/v1/admin/contests`: admin, body
  `{contest_id:uuid,title:string,starts_at:UTC,problem_ids:["1","2","3","4"]}`.
  Caller UUID supplies idempotency; identical retries recover the same draft.
  Four distinct positive int64 IDs; title trimmed1..200Unicode characters;
  fixed90-minute duration. Data is the created draft Contest. This does not confirm
  Problem reservations. Draft/private metadata is never returned by public reads.
- `GET /api/v1/admin/contests/{uuid}`: admin draft/confirmed detail; returns the
  selected problem IDs for management. `PATCH` accepts `{title,expected_revision}`
  and changes title before start; optional starts_at records a future reschedule intent for the same four selected problems. The confirmed schedule remains authoritative until the schedule action reconciles Problem reservations. Stale revisions or an already pending conflicting intent return409.
- `POST /api/v1/admin/contests/{uuid}/schedule`: admin body
  `{expected_revision:"0"}`; confirms the pending reservation workflow using the
  real Problem client. If that client is absent, return503 (never fake confirmation).
- `GET /api/v1/contests/{uuid}/standings`: data
  `{contest_id,schedule_revision,standings_revision,finalized,rows:[Standing]}`.
  Live `standings_revision` may be"0"; final is positive. Standing is
  `{rank,user_id,solved,penalty_minutes,problems:[{problem_id,solved,wrong_attempts,pending,penalty_minutes}]}`.
  Arrays are present even when empty. No freeze. Final standings remain immutable;
  later contradictory facts create explicit correction work rather than changing
  published results. No user names/emails are fabricated by Contest.

Codex3 owns website/src/app/contests/** and website/src/features/contests/**.
Problem selection/search uses the existing Problem API under its access rules;
Submission's existing POST gains contest fields only when Codex8 ships its actual
bridge. Respect capabilities and503 states; no substitute submissions or demo rows.

The ProblemReservations application port receives validated original auth.Claims
scheduling context alongside Contest ID and immutable Intent. Management requires
a canonical Admin identity in the application and HTTP layers. Native adapters
must authenticate the Contest workload and preserve verified actor context under
the existing approved trust boundary; JSON role fields and arbitrary workload
labels are not credentials. Command maps Reserve/Reschedule from revision1/later
with ExpectedRevision=Intent.Schedule.Revision-1 and the same four ordered int64IDs.

Finalization safety (Orchestrator Option1, ADR0007§3.3; Issue1297627112329):
Contest durably closes admission before requesting one Submission-owned coherent,
immutable, durable snapshot covering the complete admitted set at one authoritative
cutoff. Each operation must be committed with its applicable terminal attempt or
authoritatively aborted. Uncertainty stays pending. Independent ReconcileBatch
observations refresh live rows only; matching identifiers across batches cannot
prove finality. Snapshot retries recover the same identity/content. Empty and
all-aborted manifests also require the owning snapshot. Contest persists its exact
snapshot identity, cutoff and final standings revision. Later rejudges/eligibility
changes create durable pending corrections referencing frozen standings/rating
inputs/revisions; no automatic reopening, rerating or discarded contradictory facts.
No global writer fence, distributed lock, cross-service transaction or new pipeline.
Correction approval/execution UI is deferred; pending work remains administrator
identifiable. Normal ELO effects apply at most once per contest. Codex1 retains
native generation/registration ownership; Codex8 owns snapshot implementation.

Standings response ordering (Issue1297626585070): standings_revision is a
nondecreasing persisted projection/finalization watermark, not a content hash.
Registration roster/start visibility can change in equal-revision nonfinal replies.
Compare schedule_revision first and accept the latest equal nonfinal reply within
the current account/request epoch. Finalization always increments the stored
maximum even for identical rows; final data/revision remain immutable. Foreground
4-second polling with one request, hidden-tab pause and error/finality stop fits
the existing API; no new transport or server finality inference is required.

## Owning snapshot application boundary (NON-BREAKING candidate)

`SubmissionFinalizer.FinalizationSnapshot(ctx, request_id, contest_id, admissions)`
is separate from ordinary `SubmissionReconciler.Reconcile`. Contest durably stores
one request UUID with `AdmissionClosedAt` under its own anchor, then releases the
transaction before the call. Admissions are the complete, ordered immutable
manifest (binding, registration ID, schedule revision, original admission time).
Response: `RequestID`, `ContestID`, `SnapshotID`, `Cutoff`, `Complete`, `Operations`.
The owning service rejects changed manifests on retry and recovers the same
immutable identity/content. Operations preserve complete bindings; committed
entries carry applicable terminal attempt state; aborted entries carry genuine
immutable fence IDs. Empty/all-aborted manifests also require this owning response.
No matching field on independent ReconcileBatch responses supplies this guarantee.
Codex8 owns the durable implementation; Codex1 owns native mapping/generation and
registration. Missing real clients keep finalization unavailable.

## Pending correction identification (NON-BREAKING addition)

`GET /api/v1/admin/contests/{contest_id}/corrections?page=1&page_size=20`
requires the existing trusted Admin session (also enforced in the application).
Standard response envelope; data `{items,total,page,page_size}`, page_size1–100.
Each item contains `correction_id`, `status` (`pending`), `kind`, decimal-string
`standings_revision`, `snapshot_id`, `rating_input_id`, nullable `event_id` and
nullable `operation_id`. It does not expose raw submission facts or source code.
Kinds currently `post_cutoff_attempt`, `post_cutoff_observation`,
`contradictory_fact`. Evidence and references are durable in the owning JSON body;
replays do not create duplicate work. Rating is not implemented or claimed complete;
`rating_input_id` is its immutable standings input, not a fabricated rating revision.
No approval/execution route or UI is introduced. Shared gateway registration
remains Codex1-owned; existing public DTOs and frontend guards are unchanged.

## Statement authority — approved post-end policy (NON-BREAKING)

Orchestrator Option1 decision, Issue1297644320908: registered participants retain
READ-ONLY statement access from starts_at inclusive, with no automatic expiry for
this release. New submissions remain [starts_at,ends_at); original admitted
operations may recover/complete after end. Unregistered users stay denied. Never
automatically publish/unhide reserved problems, reveal official testcases/reference
solutions or infer hidden-problem practice permission. Final standings/ratings do
not gate statement access. Current authentication, active/unsuspended account and
Problem-owned content restrictions are checked on EVERY read, including after end.

Public route is Problem-owned (Codex8):
GET `/api/v1/contests/{contest_id}/problems/{problem_id}/statement`, using the owning
safe ProblemDetailResponse/envelope, never official testcase/storage/reference data.
Codex3 owns frontend; Codex1 owns native/gateway registration. No duplicate Contest
HTTP handler, schema generation or gateway edit is introduced here.

Contest-owned source seam:
`application.NewStatements(store).AuthorizeStatement(ctx, caller, StatementBinding)`.
Binding: canonical ContestID/UserID UUIDs and positive int64 ProblemID.
Caller: `problem-contest-statement` is an ADDITIONAL method authorization label,
not a credential, public body/header identity or replacement for workload mTLS.
The native adapter authenticates Problem and binds the original verified user;
Problem must establish current account/content eligibility separately before using
this observation, rechecking every read. Never accept actor/role/time/registration
from untrusted request fields.

Response `StatementAccess`:
- Binding (same exact user/contest/problem).
- ScheduleRevision: positive current confirmed revision (map int64 natively).
- RegistrationID: immutable original registration UUID.
- ObservedAt: primary timestamp sampled while holding the owning Contest anchor.
- StartsAt: confirmed statement access start, inclusive.
- ContestEndsAt: exclusive cutoff for NEW Contest submissions only.
- Policy: exact string `registered-from-start`.
- AccessExpiresAt: null, meaning no automatic statement expiry, not a reusable
  credential or admission/practice/testcase authority.

No result/rating state or admission operation is read or created by this method.
Pending schedule IDs never replace current confirmed selection. Before start,
unregistered or unselected access is forbidden. Missing/corrupt owning evidence
stays unavailable. No confirmed contest is not-found. Calls have a2second bound
and preserve UTC primary timestamp precision. No remote calls under the anchor.
Problem must validate binding/current reservation revision/policy and safe DTOs;
this source seam alone is not a deployed/native access capability.

Existing current-account seam for Problem integration:
Auth PublicUserService.ResolvePublicUser accepts the VERIFIED claims.Username and
rejects inactive/suspended accounts in its owning use case. Require its returned
canonical user_id to equal verified claims.UserID; unavailable RPC is not eligible.
This is current access evidence ONLY, never frozen historical rating eligibility.
No private Auth schema or alternate account store is added by Contest.

## Existing HTTP adapter correction — NON-BREAKING normal operations; BREAKING panic correction

Named user/admin handlers own typed request/response DTOs and wire mapping. Router
composition reuses shared metadata, completion logging/metrics and panic recovery.
Normal operations retain public routes, field types, business codes, HTTP statuses,
transactions, migration bytes and authorization prerequisites. Existing ten-second
request bounds,32KiB/single-value/unknown-field JSON limits and legacy null empty
registration request behavior remain. Actual-peer gateway trust, revocation,
canonical actor identity and EXACT Admin role requirements remain.

The owner explicitly authorizes the narrow **BREAKING** panic-only correction:
custom recovery used legacy business code50001, which the shared status mapper
intentionally maps to HTTP400. Shared Recovery instead emits HTTP500/code50000
with sanitized `internal server error`, marks panic metadata and is observed once
by completion logging/metrics. The global legacy50001→400 mapping is UNCHANGED.
Do not treat this as changing ordinary validation, authorization or dependency
statuses. Management is not yet publicly activated; the corrected contract must
ship before its gateway activation. Both status behaviors are regression tested.

Duration/schedule construction, problem visibility and business registration
availability are owned by domain/application. HTTP retains transport parsing,
formatting and authentication-readiness masking only. The owning OpenAPI artifact
is docs/architecture/contracts/openapi/contest.json; its paths are checked against
the actual Gin router. Participation/Rating/Reminder activation and native/shared
ownership remain separate. Accepted statement authority is retained unchanged.

## Local profile (NON-BREAKING)

The standard four-problem round lasts 90 minutes. The isolated contestdemo
build creates three-minute rounds using the same start-inclusive, end-exclusive
server clock checks. Clients display the returned ends_at. The submission
capability can be true only during an active round with integrated dependencies.

Local only, NON-BREAKING. CONTEST_LOCAL_REMINDER_FACTS selects bounded scans
of missing starting-soon facts in the isolated contestdemo build. The existing
scheduler validates eligibility and publishes through the existing transactional
outbox. This grants no permission to execute either delivery channel. Browser
reminder capability remains false.
