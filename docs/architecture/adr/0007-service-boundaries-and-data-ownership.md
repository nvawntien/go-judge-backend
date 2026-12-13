# ADR-0007 — Service boundaries and data ownership for new capabilities

| Field | Value |
|---|---|
| Status | Accepted |
| Date | 2026-11-24 |
| Revision | 2026-12-06 — M0-12 reviewed integration and finding resolutions |
| Accepted | 2026-12-06 — Orchestrator approval after independent technical review of `4d4710368e7ab73f4504d3eb22f4c343b7107f20`; PR #86 final-commit checks remain required |
| Milestone | M0-12 |
| Requirement | FRD-1 (owning service of each new capability); NFR-A04, NFR-S03, NFR-R03, NFR-R04, NFR-C04 |
| Implementation | M1-13, M1-04, M1-06, M1-07, M1-08, M1-10, M2-01, M2-04, M3-04; Should capabilities in M4 |
| Owner | Orchestrator |
| Review | Service and capability owners |

This ADR is a **frame**. It assigns each new capability to a service and a data store, sets the rules for how services
talk to each other, fixes the direction of every cross-service dependency, and decides two cross-cutting mechanisms
(premium entitlement propagation and track access). Feature changes design their flows, schemas, contracts and
product rules **inside** this frame. A change that needs to move ownership or add a synchronous dependency to a core
journey needs a new ADR that supersedes this one.

Out of scope: event envelope, error format, versioning and compatibility rules (accepted [ADR-0005](0005-api-and-event-conventions.md), M0-10). Event and API fields belong to M1-06 and each feature change. Physical placement on Azure ([ADR-0004](0004-azure-topology-and-subscription-layout.md), M0-09); product rules (PRD Appendix A, then specs).
[Delivery plan](../../product/delivery-plan.md) · [FRD capability map](../../product/frd.md#2-capability-map) ·
[PRD features](../../product/prd.md#part-3--features)

## Context

AstraCode runs Auth, Problem and Submission services, each owning one PostgreSQL database (`auth_db`, `problem_db`,
`submission_db`) on one PostgreSQL server, and a Judge Worker without a database. Services read each other only
through gRPC; no service reads another service's tables. [Data ownership](../../codebase/DATA.md) ·
[Architecture](../../codebase/ARCHITECTURE.md)

The context describes current behavior on `develop`; the Decision sections are future obligations, not a claim
that new services, RPCs, entitlement enforcement or domain-event delivery already exist.

Facts that shape this decision:

- **Events.** Kafka carries only the judging topics (jobs, results, DLT). Only Submission has a transactional outbox.
  Its relay reads pending rows without claiming them, so two relay instances would publish the same row twice.
  Reading the relay also shows that messages which reach the retry limit stay pending and are skipped forever: they
  can fill every batch, and a Kafka outage of a few poll cycles can strand accepted submissions (NFR-R01). These
  findings come from the code and are not yet reproduced (`TECH_DEBT.md`).
  [Outbox repository](../../../services/submission/internal/adapter/outbound/persistence/postgres/outbox.go) ·
  [Relay](../../../services/submission/internal/adapter/outbound/outbox/relay.go)
- **Realtime.** Submission pushes verdicts over SSE through an in-process `EventHub`. Delivery across replicas is not
  guaranteed (`TECH_DEBT.md`, NFR-C04).
- **Content moderation.** Drafts, publish and hide live in Problem, next to the catalog.
- **Email.** The only SMTP adapter is in Auth, for account emails.
- **Identity at the edge.** Envoy verifies the access JWT and maps `sub`, `role`, `username` and `iat` to `X-User-*`
  headers, stripping caller-supplied ones. Each service's middleware rejects tokens issued before the account's
  logout-all cutoff in Redis. On ordinary requests nothing reads `auth_db`. [Gateway routes](../../../envoy/ROUTES.md) ·
  [Middleware](../../../pkg/middleware/auth.go)
- **Refresh.** Access tokens last 15 minutes and refresh tokens 7 days (`services/auth/config/config.yaml`). Refresh
  loads the user record to check activation and suspension, but copies the role from the presented refresh token
  ([refresh use case](../../../services/auth/internal/application/usecase/auth/refresh_token.go);
  `identity-session` spec, "Refresh role and previous token"). A claim handled the same way would change only at the
  next sign-in, up to 7 days later.
- **Scope.** PRD v0.6 Must capabilities to place: membership, quiz, learning-roadmap, contest, rating, notification,
  kpi-analytics. Should: ai-assistant, social-follow, discussion, gamification, problem-leaderboard.
- **Constraints.** Budget of 5 student subscriptions × ~$100 (NFR-F01). The Compose reference separates the App
  and Judge roles. ADR-0004 proposes their Azure placement. A 6-person team owns capabilities in parallel.

## Options

### Where new capabilities live

| Option | Trade-off |
|---|---|
| A. Extend the three existing services | Fewest processes. Problem and Submission grow several unrelated workloads; contest peaks and per-user progress writes share the judging critical path; ownership blurs across the team. |
| B. One new service per new capability | Clean ownership. About ten new processes and databases for a budget-bound single-environment deployment; many services with almost no logic. |
| **C. Extend where the data and lifecycle already are; new services for distinct workloads (chosen)** | Quiz joins the catalog and moderation lifecycle it shares. Learning, Contest, Notification and Analytics have their own data, load shape and failure isolation needs, so they become services. Four new processes, with a packaging escape hatch (below). |

### How services learn that a user is premium

| Option | Trade-off |
|---|---|
| **a. Entitlement claim in the JWT, refreshed from `auth_db` (chosen)** | No runtime dependency on Auth for reads; expiry exact; grants and revocations take effect within one access-token lifetime. Changes the gateway contract (additive) and the refresh behaviour. |
| b. Synchronous gRPC lookup to Auth on each request (with cache) | Always current. Every content read depends on Auth being up, which breaks NFR-A04 and adds latency to every read. |
| c. Local projection in every service from entitlement events | No runtime dependency and near-real-time. Every content service stores and maintains a copy of entitlement state; the most work and the most places to get wrong. |

## Decision

### 1. Ownership

**Must capabilities**

| Capability | Owning service | Data store | Notes |
|---|---|---|---|
| membership | Auth | `auth_db` | Entitlement, expiry, grant/revoke, mock checkout. Track-access *decisions* are made by the shared `TrackAccess` check (§4). |
| quiz | Problem | `problem_db` | Quizzes and quiz answers. Uses the same moderation lifecycle and track attribute as problems. |
| content-moderation | Problem | `problem_db` | Already there; extended to quizzes. Whether other content types (posts, design problems) reuse it stays open as FRD-2. |
| problem-catalog | Problem | `problem_db` | Also owns the visibility of problems reserved for a contest (§3). |
| learning-roadmap | **Learning** (new) | `learning_db` | Roadmaps, nodes, readings, user progress, "Continue learning", and a projection of the practice items each user has solved. |
| contest, rating | **Contest** (new) | `contest_db` | Authoritative contest lifecycle, registration, standings, live leaderboard, ratings and rating history; Contest-owned projections of admitted submissions and applied verdicts. Submission remains authoritative for submissions, attempts and verdicts. |
| notification | **Notification** (new) | `notification_db` | Notification rules, in-app inbox, unread count, moderator digest, notification emails. Auth keeps account emails (verification, password reset). |
| kpi-analytics | **Analytics** (new) | `analytics_db` | Event-fed read model (per-user daily activity and daily counters) and the admin KPI API. |

Existing capabilities keep their owners: identity-session and user-profile in Auth; submission, statistics and
submission realtime updates in Submission; judging and code-run in Judge Worker. The profile page is composed by the
frontend from Auth (profile), Submission (statistics) and Contest (rating and history); there is no profile
aggregation service.

Contest projections are derived from Submission-owned state through reviewed APIs/events; they are not a second
source of truth for judging. Contest owns the admission decision and its evidence (§3.1). Submission owns whether
an admitted submission actually committed and which attempt/verdict is current. No cross-service database read,
foreign-table join or distributed database transaction is assumed, including when services share a PostgreSQL
server or deployable. Cross-service progress must be recoverable from each owner's durable records.

**Should capabilities** (placement reserved; details decided by their changes)

| Capability | Placement |
|---|---|
| ai-assistant | New AI service with its own database (vector storage per ADR-0010) |
| social-follow | Auth, next to user-profile |
| gamification | Learning, with other learner-progress data |
| problem-leaderboard | Submission, where accepted runtime and memory data live |
| discussion | Own service; how post moderation reuses the Problem lifecycle is decided with FRD-2 in M4-11 |

Each new service has its own database on the shared PostgreSQL server and its own Goose migrations, per
[ADR-0006](0006-schema-migration-policy.md), with local execution and protected cutover provisions superseded by
[ADR-0011](0011-local-goose-migrations.md). New services follow the module layout and boundaries in `AGENTS.md`.

### 2. Communication rules

1. A service reads and writes only its own database. Other services' data is reached through gRPC or events.
2. Every domain-event producer commits the state change, fact identity and all required publications atomically
   in its own transactional outbox. All producers use the shared relay in `pkg/`, implemented by M1-13 before
   additional domain-event producers. Replica-safe claiming prevents competing active ownership; broker delivery
   remains **at least once** because acknowledgement and database status updates are not one transaction. Preserve
   ADR-0005's separate event and durable publication identities, independent publication status/retry state,
   dual-version atomic creation and ordering per aggregate/version. Retry uses time-based backoff; exhausted or
   blocked work has visible failure state, metrics, alerts and a defined recovery path, not silent loss. Failure
   recovery must not bypass required aggregate ordering. M1-13 owns concrete storage, leases and recovery design.
3. Domain events travel over Kafka. Envelope, correlation, naming, versioning, replay and compatibility follow
   accepted ADR-0005. Request correlation, event identity, publication identity and Judge AttemptID remain distinct.
4. Consumers durably deduplicate their effects by event identity as specified in ADR-0005, atomically with the
   effect or through an equivalent idempotent operation. They tolerate redelivery and out-of-order arrival within
   a key. This does not promise exactly-once broker publication or exactly-once external email delivery.
5. gRPC serves queries and pre-write checks. This ADR also authorizes narrowly scoped Contest → Problem reservation,
   rescheduling and release commands (§3.2), with idempotency and recovery obligations. Synchronous calls define
   authenticated caller trust/authorization, deadlines, bounded retry safety and unavailable behavior under
   ADR-0005. A deadline or lost response never proves a remote operation did not commit.
6. **Core journeys** (sign-in, catalog, problem page, practice submit, judging) have no synchronous dependency on
   Learning, Contest, Notification, Analytics or any Should service (NFR-A04).

### 3. Dependency map

Event names are descriptive; M1-06 and each producing change define the contracts.

**Synchronous (gRPC)**

| Caller → callee | Purpose | When the callee is unavailable |
|---|---|---|
| Submission → Problem | Problem metadata and access before a submission (existing) | Submit fails (existing behaviour) |
| Submission → Contest | Trusted contest admission decision/evidence: registration, window and problem membership (§3.1). Only submissions carrying a contest ID | No unverified contest admission; an uncertain prior decision is reconciled. Practice submissions are unaffected |
| Contest → Submission | Authorized background/recovery reconciliation queries for authoritative committed submissions and applicable attempt/verdict state (§3.3); never part of synchronous admission | Bounded deadlines and contractually safe bounded retries; finalization stays visibly pending when completeness cannot be established |
| Contest → Problem | Restricted idempotent reserve/reschedule/release commands; Problem owns durable reservation and visibility (§3.2) | Scheduling changes remain unconfirmed until reconciled; already committed running visibility is independent of Contest |
| Learning → Problem | Batch metadata (title, difficulty, track) for practice items when a roadmap is read | Roadmap shows structure and progress without item metadata |
| Learning → Submission | One-time backfill of problems each user had already solved, at Learning's first deployment | Backfill retried; not on a request path |
| Notification → Problem | Count of items waiting for review, for the moderator digest | Digest skipped and retried |
| Any service → Auth | Authorized entitlement lookup, only on paths with no user request (jobs, consumers) | No premium access granted; recoverable work may defer rather than persist an outage as a permanent lack of entitlement |
| Notification → Auth | Restricted background-only current eligible email-recipient lookup by user ID (§3.4), separate from entitlement/public identity lookup | Bounded retry and deferred email within its validity window; in-app notifications and core journeys continue |

**Asynchronous (events through the outbox and Kafka)**

| Producer | Event (descriptive) | Consumers |
|---|---|---|
| Problem | Content submitted, pre-check result, moderation decision | Notification (outcomes), Analytics (review time, pre-check effectiveness) |
| Problem | Quiz answered | Learning (progress), Analytics (practice volume, activity) |
| Submission | Submission judged (final result of an attempt, with contest ID when present) | Contest (standings), Learning (progress), Analytics (practice volume, acceptance, activity) |
| Contest | Registered; starting soon; standings finalized; rating completed as distinct lifecycle facts (§3.3). Final type names/versions belong to M1-06 and owners | Notification (reminder), Analytics (participation/activity and reviewed finalization facts) |
| Learning | Node completed | Analytics (roadmap progress, activity) |
| Auth | User registered and verified; entitlement changed | Analytics (signups, retention, premium conversion); Notification (premium expiry, Should) |

Judge Worker keeps consuming only judge jobs and producing judge results. Official execution and result application
retain their legacy contracts and AttemptID fencing. The optional contest-admission call precedes acceptance of a
contest submission; it is not a new dependency for practice or worker execution. Contest, Learning and Analytics
consume judged facts only after Submission has applied the current-attempt result and committed its domain event.

### 3.1 Contest admission and durable reconciliation

- Contest owns registration, contest-window and contest/problem membership validation. It serializes admission
  decisions against concurrent registration/lifecycle changes and uses trusted server-side time. Submission
  captures server-side receipt time; Contest owns the authoritative admission timestamp/decision. Client-supplied
  timestamps cannot authorize admission or choose ranking time. M2-01 defines the precise server-time relationship,
  cutoff inclusivity and clock-skew handling in its contract; receipt time and verdict completion time are distinct.
- A successful check is not enough: before Submission acknowledges acceptance, it durably associates the committed
  submission with recoverable Contest-issued admission evidence. Evidence binds the actor, contest, problem and
  logical submission operation to the decision and trusted time, so rechecks/retries cannot silently change their
  meaning. Submission, its first attempt and judge outbox remain one Submission-owned transaction. Detailed RPC
  fields and storage models belong to M2-01; no transaction spans Contest and Submission databases.
- M2-01 must close the check-to-write race: a valid admission followed by delayed persistence remains discoverable
  during reconciliation; an admission whose Submission transaction fails is not counted as a submitted solution.
  Persist recoverable progress at each owner, identify uncertain/in-flight operations and resolve them through
  reviewed internal APIs/events. Neither a transient failure nor window closure silently deletes committed work.
- Give every logical submission operation a stable server-validated identity. A retry of that operation recovers
  its existing admission/commit outcome instead of creating a second logical submission. Concurrent distinct
  operations remain distinct and are each validated; concurrency for one operation cannot create duplicate
  acceptance. Do not deduplicate genuine separate attempts by source content, user ID or correlation ID. M2-01
  specifies client-retry signaling, identity allocation and recovery without weakening Judge AttemptID fencing.
- Calls have bounded deadlines and only contractually safe bounded retries within the overall request budget.
  On definite denial or unavailable Contest, fail closed for new contest admission; do not relabel it as practice.
  On uncertain remote success, resolve the same logical operation rather than issuing a fresh admission blindly.
  An already committed submission remains accepted even if its response was lost. Practice submissions make no
  Contest call and preserve their existing behavior.

### 3.2 Problem reservation and visibility

- Contest authorizes scheduling intent; Problem authoritatively validates and persists the problem's DSA track,
  reservation ownership and visibility schedule. Commands require authenticated service identity and authorized
  scheduling context; they cannot become an untrusted alternative to existing Problem authorization.
- Reserve/reschedule/release operations are idempotent for a stable operation identity and protect concurrent
  changes with owner-validated revisions or equivalent serialization. Stale reschedule/cancel retries must not
  undo a newer reservation or another contest's ownership. M2-01 defines command fields and storage.
- Cross-service scheduling is a recoverable workflow: Contest records pending progress and confirms success only
  after required Problem changes are established. Lost responses, partial multi-problem success and restarts must
  be reconciled by operation identity and authoritative Problem state. Compensation is conditional, never a blind
  release of possibly newer state; failed recovery stays visible for retry/operator resolution.
- Rescheduling and cancellation must coordinate all affected reservations before confirming the new schedule.
  While changes are incomplete, no read path may reveal material earlier than the authorized committed schedule.
  M2-01 defines safe sequencing, race resolution at start time and cancellation visibility with product review;
  this ADR does not invent a release-on-cancel product policy.
- Problem enforces visibility from its own durable reservation/schedule and synchronized server clock on every
  affected read/access path, including list/search/direct reads and internal metadata. Caches cannot expose stale
  premature visibility. Public statements become readable at the agreed start and normal practice follows the
  contest under settled product rules; official testcase inputs/expected outputs remain private. Once the running
  schedule is established, reads do not call Contest, so Contest outage cannot gate visibility or core journeys.

### 3.3 Admission closure, standings and rating completion

These are distinct durable transitions owned by Contest:

1. **Close admission:** stop admitting new operations according to the reviewed server-time rule. This is not
   evidence that all previously admitted submissions have committed or received their verdicts.
2. **Finalize standings:** reconcile admission evidence against actual Submission commits, account for every
   accepted submission and resolve applicable attempts before fixing a standings revision. Broker silence, an
   empty queue, wall-clock closure or a local projection alone cannot prove completeness. After durable admission
   closure, Submission owns one coherent, immutable, durable snapshot of the complete admitted set and its
   applicable terminal attempt revisions at one authoritative cutoff. Each operation must be authoritatively
   committed or aborted; uncertainty keeps finalization visibly pending. Independent reconciliation batches do
   not constitute this snapshot. Retries recover the same snapshot identity and content. Contest fixes and
   persists a final standings revision against that exact snapshot. This does not fence all Submission/rejudge
   writers or introduce distributed locks, cross-service transactions or another event pipeline.
3. **Complete rating:** under NFR-R03, normal rating changes apply **at most once per contest**, guarded durably
   at contest scope with rating/history effects, not merely by job identity. Different job identities, duplicate
   triggers, concurrent workers, restarts and repeated computations for that contest cannot apply another normal
   rating effect. Recovery resumes the same authorized application without repeating already committed effects.
   The identified finalized standings revision, eligibility snapshot and algorithm version are deterministic
   computation inputs and evidence; recomputation with those inputs yields the same result. New job IDs or changed
   input revisions/snapshots/algorithm versions do not automatically authorize another application. M2-03 defines
   the durable contest-level guard and atomic/recoverable effect protocol; corrections require the separately
   reviewed product policy below.

Accepted submissions receiving verdicts after admission closes must still reach the standings projection; they
cannot be discarded by checking consumer processing time against the contest window. Contest reconciles missing
commits/events through the explicit Contest → Submission background/recovery gRPC query dependency in §3,
never Submission's tables. Require authenticated service identity and authorization, bounded deadlines and only
contractually safe bounded retries within the recovery budget. Unavailability or an uncertain response is not
proof that no submission exists: keep finalization visibly pending until authoritative completeness is established.
This query is not invoked synchronously on admission or as a callback while Submission waits for Contest; there
is no Submission → Contest → Submission synchronous admission cycle. Practice requests and worker judging do not
wait for reconciliation. Submission → Contest judged events remain the primary projection feed, with event
contracts coordinated through M1-06; the recovery query supplies authoritative gap reconciliation. Detailed RPC
fields and schemas remain M2-01 work. Submission remains the attempt authority. A later applicable attempt
replaces that submission's projected contribution;
duplicate or stale results cannot add another solve or wrong attempt. M2-01 defines attempt ordering/reconciliation
metadata with M1-06, preserving existing stale-result rejection before any judged event is emitted.

Orchestrator decision (2026-12-11, Option 1; Issue #129): later rejudges or eligibility changes create durable,
explicit pending correction work referencing the affected finalized standings/rating revisions and owning
snapshot. Do not automatically reopen standings, recompute ELO or discard late contradictory facts. Pending
corrections must remain identifiable for administrators. Correction approval and execution UI are deferred until
the essential Contest journey is complete; this decision authorizes neither automatic correction execution nor
a second normal rating application. Rating remains at most once per contest as specified above.

M2-01 can complete admission, result reconciliation and standings finalization with rating unavailable/not yet
implemented. It must not report rating completion falsely. Coordinate separate completion semantics with M1-06:
its proposed `astracode.contest.finished.v1` currently means both standings and ratings are final. Do not emit it
at admission closure or standings-only completion, or silently weaken its meaning. M1-06 and M2-01/M2-03 must
reconcile names, triggers, payloads and compatibility before contract readiness; retaining that combined fact for
M2-03 and defining a separate standings fact is one option for their review, not a schema change made here.

### 3.4 Background email-recipient resolution

Auth remains authoritative for current eligible delivery addresses. Notification's background worker looks up
one selected recipient by `user_id` immediately before a permitted send. Auth returns only the delivery address
needed for that purpose, only for an active, verified, non-suspended account. This is a separate restricted RPC,
not an extension exposing addresses through the public identity lookup.

- Require encrypted internal transport with certificate verification and authenticated service identity scoped
  to Notification, plus per-method authorization. No public gateway route is added. Existing private-network
  plaintext gRPC is not sufficient evidence of readiness for this lookup.
- Keep the address transiently in memory for lookup/send only: no addresses in Kafka, Notification storage,
  outbox/delivery records, caches, logs, traces, metric labels or other telemetry. Redact lookup and mail errors;
  upstream messages may contain addresses. Auth keeps authoritative account data in its own database.
- Missing or ineligible recipients are skipped. Timeout/temporary unavailability defers email with bounded
  backoff, attempt budget and delivery deadline. Resolve eligibility/address again before a permitted retry;
  for contest reminders no new attempt starts at contest start. Expired work is closed with a safe reason category.
- Lookup or mail failure does not roll back/suppress the in-app notification or block core journeys. Persist
  only delivery identity/state/timing and sanitized failure categories in Notification. Business recipient
  selection remains with the producer (Contest for reminders); Auth determines current delivery eligibility.

This reconciles the member's **Proposed** ADR-0009 at `docs/m1-11-adr-0009-email-delivery`, commit
`edc31c73105fd4c70ffc62766fb66172584aec5b`, read through committed Git objects. That file is absent on this branch.
SMTP transport selection, extraction, external handoff uncertainty and the missed-reminder trade-off remain
M1-11 decisions; this ADR does not accept them. M1-10 owns the classified RPC contract, implementation, bounded
lookup retries, privacy checks and delivery integration after the M1-11 decision is reviewed.

### 4. Premium entitlement and track access

**Propagation (option a).**

- Auth owns the entitlement and its expiry (`premium_until`).
- Access and refresh tokens carry a `premium_until` claim (absent for users without premium).
- **Refresh sets `premium_until` from the user record it already loads**, not from the presented token. It adds no
  database read. The role keeps its current behaviour (see Consequences).
- A successful mock checkout returns new credentials, so the buyer's next request carries the entitlement.
- An admin grant or revoke takes effect at the user's next refresh, at most one access-token lifetime later
  (15 minutes with the current configuration). Immediate removal of access remains available through the existing
  suspension and logout-all mechanisms.
- Expiry is exact: services compare `premium_until` with the current time.
- Envoy maps the claim to `X-User-Premium-Until` and strips any caller-supplied value, like the other `X-User-*`
  headers. The shared middleware exposes it in the request context. This is a NON-BREAKING gateway contract change.
- A missing or unparsable value means no entitlement (fail closed).

**Track access.**

- `TrackAccess` is a pure function in `pkg/`: inputs are the content's track, the caller's role, `premium_until` and
  the current time; the result is `full` or `teaser` for supported tracks. Moderators and Admins get `full`
  for supported tracks, subject to independent authorization/visibility rules below. Track identifiers are shared
  constants in `pkg/`; no service owns tracks. M1-03 implements only `dsa` and `beyond-leetcode`. A future
  `system-design` definition is reserved, not permission to accept it, expose content or expand M1-03's scope.
- Unknown, malformed or reserved-but-unsupported track values fail closed: no full content, submission or
  privileged-role bypass. Writes reject unsupported values; reads never reinterpret them as free DSA. A teaser
  is allowed only through an explicitly reviewed safe metadata projection, otherwise deny. Coordinate supported
  values, validation and error classification with M1-03 through its owners without expanding that change.
- TrackAccess does not replace authentication, authorization, ownership, moderation/publication state or contest
  reservation/visibility checks. `full` is an entitlement result, not permission to read hidden content. Access
  requires all applicable checks. At `now >= premium_until`, premium access ends even if the token is still valid.
- Every content read path and submit path calls it, and the change that adds the path adds its rows to the
  access-matrix test (NFR-S03; delivery plan rule 6). Read paths include list, detail, search, roadmap content and,
  later, AI retrieval, notification previews and leaderboards. Submit paths require full access rather than teaser.
  No hidden/private fields may leak through a teaser or a secondary read path.
- Paths without a user request (consumers, jobs) that need entitlement ask Auth through gRPC (§3).

### 4.1 Transitional protection and M1-03 owner handoff

Between M1-03 track tagging and M1-04 entitlement readiness, `beyond-leetcode` must never be treated as unrestricted
public content. Unauthorized reads and submissions fail closed on every affected path; absence of TrackAccess or
entitlement infrastructure is not permission to return a full body or accept a submission. Any exposed teaser
uses an explicitly reviewed safe metadata projection that excludes protected content and hidden/private fields;
otherwise deny. Existing DSA access and submission behavior remains unchanged. Staff access is allowed only through
explicitly authorized staff paths and retains independent authentication, authorization, ownership and visibility
checks; an entitlement result or staff role does not by itself authorize disclosure of hidden/reserved content.

This is transitional containment, not implementation of premium entitlement in M1-03 and not an exception to
[delivery-plan rule 6](../../product/delivery-plan.md#sequencing-rules) or NFR-S03. M1-04 TrackAccess contract/design
readiness is an architectural prerequisite, and its working enforcement is a runtime gate, for subsequent content
read/submit paths subject to that rule. Their owning changes extend the access matrix before acceptance. This
includes M2-01 content reads/submissions where applicable, even though Contest is DSA-only; it does not make a
premium entitlement a requirement for DSA. Do not accept a new content path as rule-6 compliant merely because a
transition guard exists. If sequencing prevents compliance, raise the dependency/blocker to the Orchestrator
rather than widening M1-03 or silently waiving the gate.

| Handoff | Required owner action and acceptance evidence |
|---|---|
| M0-12 → active M1-03 owner | Review affected existing catalogue/read/submit paths for the two-track transition; document fail-closed Beyond LeetCode behavior and any safe teaser projection, demonstrate unchanged DSA behavior and independent staff checks. Report any new path requiring the M1-04 gate; do not implement entitlement or expand track scope in M1-03 |
| M1-03 → M1-04 owner | Identify guarded paths, supported track values and access-matrix cases. Replace containment only after shared entitlement/TrackAccess enforcement is verified on every affected path; no permissive deployment gap |
| M1-04 → subsequent content owners, including M2-01 | Supply reviewed TrackAccess contract and runtime readiness evidence; each owner verifies its content paths and access-matrix rows before acceptance |

This documented handoff is pending confirmation by the active M1-03 owner and review by M1-04/Orchestrator. It
records the coordination requirement without claiming agreement, editing member work or changing the delivery plan.

### 5. Deployment independence

The decisions above are logical. ADR-0004 maps services to machines. To keep them valid when the topology changes
(one VM, an App VM plus a Judge VM, more judge workers, or several replicas of an application service):

1. **No in-process source of truth.** A service keeps no state in memory that another replica would need; its
   database is the source of truth.
2. **Outbox relay is replica-safe.** The relay claims rows (for example `FOR UPDATE SKIP LOCKED` with a lease) before
   publishing. Recovery after a lease expiry or acknowledgement/status-write gap can still redeliver; durable
   consumer-effect idempotency remains required by §2 and ADR-0005.
3. **Scheduled jobs serialize across replicas.** Examples: moderator digest, contest reminders, rating computation,
   premium expiry notices. A job holds a PostgreSQL advisory lock while it runs and durably records completed
   effects so retries/restarts remain idempotent. The lock alone does not promise exactly-once execution or email
   delivery; external handoff recovery follows the separately reviewed M1-11 decision.
4. **Clocks are synchronized** (NTP) on every node, because contest windows, problem visibility and premium expiry
   depend on time.
5. **Realtime.** Until multi-replica realtime (NFR-C04, M4-06), each service that serves SSE (Submission, Contest,
   Notification) runs as one replica. Its push source is its own database or the events it consumes, never an
   in-process call from another use case, so M4-06 can add a shared pub/sub without moving boundaries. The contest load
   test (M2-07) measures Contest with one replica.
6. **Packaging.** By default each service is one deployable. If ADR-0004 or the FinOps model shows that resources are
   insufficient, several services may share one deployable, provided each keeps its own database, migrations and ports
   and they communicate only through the rules in §2.

## Trade-offs

- Four new services add processes, databases, migrations, gateway routes and pipelines to maintain. They also isolate
  failure (NFR-A04), give contest load its own process, and let capability owners work in parallel. The packaging rule
  limits the cost risk.
- Putting quiz in Problem keeps one moderation lifecycle but makes Problem the largest service. FRD-2 may revisit this
  when discussion arrives.
- Event-fed projections (Learning progress, Analytics) are eventually consistent: progress and KPIs lag events by
  seconds. Learning needs a one-time backfill.
- Premium changes made by an admin take up to one access-token lifetime to apply. Shortening the access-token lifetime
  would tighten this at the cost of more refreshes.
- A synchronous Submission → Contest check makes contest submissions depend on Contest. This is deliberate: a contest
  cannot run without its own service.

## Consequences

| Change | What it must do because of this ADR |
|---|---|
| M1-13 `fix-outbox-relay-delivery` | Implements §2 and accepted ADR-0005 publication/recovery invariants; preserves judge delivery and AttemptID fencing. Must precede additional domain-event producers, including Problem, Auth and Contest, and M2-07 failure tests. |
| M1-04 `add-premium-entitlement` | Delta spec for `identity-session`: refresh carries the current entitlement; checkout returns new credentials. Gateway contract update (NON-BREAKING) for `X-User-Premium-Until`. `TrackAccess` and middleware support in `pkg/`. Access-matrix test with a locked-track fixture. |
| M1-06 `add-notification-event-contract` | Reconciles envelope and all event contracts with accepted ADR-0005, this dependency map and §3.3 staged finalization. Owners agree judged-attempt/admission provenance and reconciliation needs before integration. |
| M1-07 / M1-08 | Problem gains an outbox using the shared relay from M1-13 and publishes moderation and quiz events. |
| M1-10 `add-notifications-core` | Creates Notification with `notification_db`; digest via gRPC count; restricted Auth recipient lookup under §3.4; in-app/email independence, safe previews and M1-11 transport decision; scheduled jobs follow §5. |
| M2-01 `add-contests` | Creates Contest with `contest_db`; engineers admission/reconciliation, Problem reservation commands, attempt-aware judged projection and standings finalization under §§3.1–3.3. Rating runtime is not a completion prerequisite. Produces reminders for M1-10 after shared contracts/relay are ready. |
| M2-04 `add-learning-roadmaps` | Creates Learning with `learning_db`; consumes judged and quiz events; runs the backfill. |
| M3-04 `add-kpi-dashboard` | Creates Analytics with `analytics_db`; consumes the events in §3. |
| Every change adding a service | Gateway routes in `envoy/routes.json`, Compose entry, migrations per ADR-0006 as superseded in part by ADR-0011, health checks. |

Documentation:

- `frd.md` §2.2 records the target ownership; closure of FRD-1 requires human acceptance of this Proposed ADR.
- `docs/codebase/TECH_DEBT.md` records that refresh copies the role from the presented token, so role changes apply
  only at the next sign-in (accepted, no fix planned), and the outbox relay defects that M1-13 fixes.
- `delivery-plan.md` adds M1-13 `fix-outbox-relay-delivery`; M1-07 depends on it.
- `application.md` and `data.md` (M0-15) describe the target structure from this ADR.
- [PRD Appendix A](../../product/prd.md#appendix-a--agreed-product-rules-temporary) already holds settled product
  rules: DSA-only contests, registration/late join, start-time statement visibility, solved-descending and
  penalty-ascending ranking with five minutes per wrong attempt before acceptance, no leaderboard freeze,
  Codeforces-style rating initially 1500 and stated rating exclusions. Preserve them. Exact tied-rank semantics,
  wrong-attempt verdict categories and cancellation visibility require owning-change/Orchestrator review where
  not already specified. The Orchestrator selected the finalization/correction policy recorded in §3.3.

## Dependency review and milestone handoffs

This matrix supplements the [delivery plan](../../product/delivery-plan.md), which remains Orchestrator-owned
and unmodified. An architectural prerequisite fixes a boundary; contract readiness fixes shared interfaces;
runtime readiness supplies working implementations; integration/acceptance supplies evidence. These are not
interchangeable gates. A reference to a pending member proposal does not accept it or authorize its implementation.

| Milestone | Architectural decision prerequisites | Contract readiness prerequisites | Runtime prerequisites | Integration / acceptance handoff and delivery-plan finding |
|---|---|---|---|---|
| M0-12 | Existing baseline ownership (M0-02…M0-08, M0-16); accepted M0-10 conventions | Review boundaries with Auth, Problem, Submission, Contest and Notification owners; reconcile pending M1-11 without importing its transport decision | None for ADR acceptance | Add/record M0-10 decision dependency: publication/finality rules now rely on it. Baseline dependencies already listed; this ADR remains Proposed pending review |
| M1-03 | Existing Problem ownership; coordinate supported values with M0-12/TrackAccess design | DSA and Beyond LeetCode only; unsupported/reserved values and future M1-04 handoff explicit | Listed M0-04 and M1-02 | Apply §4.1 transitional containment and documented owner handoff; preserve DSA. Do not add premium implementation or reserved tracks to active M1-03; M1-04 owns full enforcement |
| M1-04 | Listed M0-12; accepted M0-10 for identity-header/event contracts | M1-03 transition/path handoff (§4.1) and track semantics; M1-06 entitlement-event schema before emitting that event | Listed M1-03; M1-13 before Auth publishes domain events | Gateway sanitation, exact expiry and all-path access matrix; missing M1-06 contract and M1-13 producer gates must be recorded even if core entitlement can be implemented first |
| M1-06 | Listed M0-10; M0-12 ownership and staged lifecycle decisions before final contract review | Reconcile envelope correlation format/identity with accepted ADR-0005; producer/consumer review of judged and Contest completion contracts | None: schema work does not require a running relay or new services | M0-12 is an omitted decision prerequisite for the all-producer inventory; assign unowned Auth producer work explicitly. No new producer scope is granted here |
| M1-07 | Reviewed moderation ownership and entitlement boundaries | Listed M1-06; M1-04 access contracts; review authorized display path for moderation details omitted from events | Listed M1-01, M1-04 and M1-13 | Existing edges are appropriate; verify Problem outbox, access and notification-consumer integration when delivered |
| M1-10 | M0-12 restricted recipient dependency and access boundaries; listed M1-11 email decision | Listed M1-06; Auth private recipient RPC, Problem digest RPC and current preview-access contracts | Auth lookup and approved encrypted service identity for email; M1-04 entitlement support where premium previews exist | M0-12 decision and conditional M1-04 preview gates are omitted. M1-07 producer readiness is required for real moderation-outcome acceptance, not a prerequisite for synthetic consumer contract work |
| M1-11 | M0-12 authorization of background recipient lookup; consult M0-10 privacy/identity rules | Recipient boundary agreed with M1-10; no public lookup route | None for ADR acceptance; SMTP/provider runtime belongs to M1-10 | Record missing M0-12 decision edge. M1-11 retains transport choice and uncertain-handoff trade-off; it does not wait for running Contest |
| M1-13 | Listed M0-12 plus accepted M0-10 publication invariants | M1-06 envelope/key conventions coordinated; concrete relay contract preserves legacy judge format | Existing Submission transactional outbox; owning versioned migrations for schema changes | M0-10 decision edge is omitted. M1-06 running producers are not prerequisites for implementing the shared relay; verify atomic publication creation, ordering and recovery with fixtures |
| M2-01 | M0-12 admission/reservation/finalization boundaries | M1-06 reconciled event schemas; M1-04 TrackAccess readiness for content paths (§4.1); jointly reviewed admission, reservation and background reconciliation RPCs/REST under ADR-0005 | Listed M1-03 and M1-10, plus M1-13, M1-04 TrackAccess for applicable content paths and owning service migrations/auth | Missing direct M0-12 decision, M1-06 contract, M1-13 runtime and applicable M1-04 content-access gates. Require admission/reservation/late-verdict reconciliation evidence. M2-03 is not a runtime dependency |

M1-10 need not publish domain events merely to consume them or send email. Its private email delivery ledger is
not permission to introduce an additional Kafka producer; if one is proposed, M1-13 becomes a runtime prerequisite.
Keep the M1-10 → M2-01 relationship acyclic: M1-10 can verify a synthetic reminder, while M2-01 supplies the actual
reminder producer and end-to-end reminder evidence. M2-02 and M2-03 may engineer contracts in parallel against
reviewed M2-01 standings/finalization interfaces; runtime readiness still requires Contest Core. Delivery-plan
edge changes, producer-scope assignments and any rescheduling remain Orchestrator decisions.

### Committed member proposal evidence

Only committed Git objects were read; member working files, native fixtures and shared resources were untouched.
M1-03's visible local branch `feature/add-content-tracks` pointed at `8c377b0492ccf9b50d42ae322aea54d886661eaa`
when reviewed and contained no committed `add-content-tracks` change folder. This is not an assessment of its
uncommitted work or status. Coordination is specified through the authorized two-track scope and delivery plan.

M1-06 was reviewed at `origin/feature/m1-06-add-notification-event-contract`, commit
`2347b5df77e96be1207c9b94f1a2bed9f59774df`: its `envelope.schema.json` accepts any nonempty `correlationid`,
while accepted ADR-0005 requires canonical lowercase UUID correlation. Its design still calls both ADRs Proposed
and assigns the combined `astracode.contest.finished.v1` fact to M2-03; the payload description says both standings
and ratings are final. M1-06 must reconcile that envelope, stale status text and completion semantics with
accepted ADR-0005 and this proposed staged lifecycle before contract readiness. Do not silently change the
combined event's meaning or make M2-01 falsely claim completed ratings. No member schema is edited here.

## Future acceptance scenarios

These are concrete requirements for owning implementation changes, reviewed here as documentation walkthroughs.
They were **not executed as runtime acceptance tests** in M0-12. Detailed RPC fields, persistence models and any
remaining product choices belong to the identified changes and their review gates.

| Scenario | Required outcome / evidence | Owner |
|---|---|---|
| Admission boundary races | Race registration/window closure with a contest submit and delay persistence after admission. Server time and durable evidence yield one recoverable decision; forged client time never authorizes admission; no committed accepted submission is lost at closure | M2-01 |
| Duplicate and concurrent admission | Retry one logical operation after a lost response and run it concurrently; recover one commit/admission. Submit distinct operations concurrently; retain each legitimate submission. Failed local commit leaves no phantom counted solution | M2-01 |
| Contest unavailable / deadline | Denial/unavailable Contest does not admit a new contest submission or downgrade it to practice; uncertain success resolves the same operation. Practice continues without Contest calls | M2-01 |
| Reconciliation outage / admission independence | Delay judged events and make the authorized Contest-to-Submission background query unavailable or time out; finalization stays visibly pending, with bounded safe retries. Restore it and reconcile commits/current attempts once. Verify no admission callback cycle, practice/worker dependency or cross-database read | M2-01 with M1-06 |
| Accepted submission, late verdict | Close admission before a previously accepted submission is judged; delay/reorder its event and restart the projection. The submission is reconciled and counted once; standings stay visibly pending until completeness is established | M2-01 with M1-06 |
| Attempt replacement | Deliver duplicate old and new judged facts around rejudge/restart. Submission fences stale results; Contest replaces only the applicable contribution rather than accumulating solves/penalties. Post-finalization changes enter explicit reconciliation, not silent rerating | M2-01/M2-03 with M1-06 |
| Reservation partial failure | Reserve one problem, lose the response for another and restart Contest. Recover by stable operation identity/Problem state; scheduling is not falsely confirmed. Conditional compensation cannot release newer or foreign reservations | M2-01 |
| Premature visibility prevention | Race reschedule/cancel/start and stale command retries with list/search/direct/internal reads and caches. No pre-start content disclosure; newer reservations survive stale retries. After the committed start, stopping Contest does not block allowed Problem reads; private testcase data stays private | M2-01 |
| Auth recipient-lookup outage | Make Auth timeout while a reminder is handled. In-app persists independently; email defers with bounded retries/deadline and resolves current eligibility again. Untrusted identity/plaintext/unverified or suspended recipients obtain no address; no address appears in storage, Kafka or telemetry | M1-10 under M1-11 |
| Transitional premium protection | With M1-03 tracks available and M1-04 enforcement unavailable, try Beyond LeetCode list/search/detail/submission paths: unauthorized full reads/submissions fail closed and any teaser contains only reviewed safe metadata. Verify unchanged DSA behavior and independent staff/visibility checks. No subsequent content path passes acceptance without its rule-6 TrackAccess/access-matrix gate | M1-03 owner handoff; M1-04 and content owners |
| Entitlement expiry / unauthorized access | Read immediately before/at/after premium expiry with a still-valid JWT across all paths/previews; at expiry no premium body is exposed. Hidden/reserved content stays protected even for a `full` entitlement. Unknown/reserved track values cannot become free content or a role bypass | M1-04 and each content owner; M1-03 value coordination |
| Outbox recovery / duplicate delivery | Roll back state plus required publications; crash after broker acknowledgement before status persistence; race relay instances; fail one version's publication and restart. Recover independently with stable identities/order and visible failed work; consumer durable effects occur once despite redelivery. Legacy judge payloads and AttemptID fencing remain unchanged | M1-13 plus producers/consumers |
| Standings/rating independence | With no M2-03 runtime, complete M2-01 reconciliation/standings without emitting a combined ratings-final fact. Later trigger the same contest with different job IDs, duplicate events, concurrent workers and restarts: normal rating/history changes apply at most once per contest. Recompute identical finalized inputs and compare deterministic results; changed standings/eligibility/algorithm inputs authorize no additional effects. A correction is surfaced for separately reviewed policy, not silently applied | M2-01/M2-03 with M1-06 |

M0-12 documentation readiness requires coherent ownership and dependency text, preserved settled product rules,
explicit unresolved decisions, local-link/format checks, OpenSpec validation and independent technical review.
ADR-0007 stays Proposed until Orchestrator acceptance; a green documentation PR is not runtime acceptance.

## M0-12 documentation verification (2026-12-06)

The following is the initial revision evidence at `174173312c1af9affd8d423dde56858a3a6fc4cd`; the focused
review follow-up below records the additional checks and handoffs.

Baseline: clean `docs/m0-12-service-boundaries` at merged `develop`
`2c557509c460717bf43b08d9a63942b4fd3c906b`; baseline OpenSpec validation passed 11 items. Only this Proposed ADR
is revised. Accepted ADR-0005, the delivery plan, product rules, member proposals and runtime contracts are unchanged.
The committed member snapshots above informed self-review; independent technical review remains required.

Exact local verification commands, all successful:

```sh
git diff --check
OPENSPEC_TELEMETRY=0 openspec validate --all --strict --no-interactive
python3 /tmp/m0-12-doc-check.py
python3 envoy/generate.py --check
python3 envoy/tests/route_parity.py
POSTGRES_ENV_FILE=./environment/postgres.env.example REDIS_ENV_FILE=./environment/redis.env.example SERVICE_ENV_FILE=./environment/service.env.example GATEWAY_JWK_FILE=./envoy/symmetric.json docker compose config --quiet
```

Results: OpenSpec 11 passed, 0 failed, with existing informational long-requirement notices; route parity 1 test
passed; generation/Compose/whitespace checks exited 0. The temporary Python documentation checker resolved all
16 local links/anchors, checked table structure, the four technical subsections, all 11 future acceptance rows and
nine dependency rows, preserved capability owners/databases and chosen options, confirmed Proposed status and
verified that only ADR-0007 differs from the base. This is static coverage and a documentation walkthrough,
not execution or proof of the future acceptance scenarios.

`make test-quick` / `make test` were not run locally: their wrapper writes environment files and runs dependency
setup/runtime suites beyond this ADR-only change. Go/race/database, frontend, container builds, live network,
mail/broker, native acceptance fixtures, load tests and deployment were not run locally. Existing GitHub CI and
OpenSpec CI still apply to the draft PR; exact commit/run results and any skips are recorded there after push.
Remaining gates are independent technical review and Orchestrator acceptance. Remaining design/product decisions
are assigned to M1-06/M1-11/M2-01/M2-03 above; no transport/correction policy or other milestone is accepted here.

### Focused technical-review follow-up

Independent review of `174173312c1af9affd8d423dde56858a3a6fc4cd` confirmed the main resolutions and all 17 required
CI checks. This focused revision addresses M0-12-01 in §4.1 and the M1-03/M1-04/M2-01 matrix rows, M0-12-02 in
the Contest → Submission dependency and §3.3, and M0-12-03 in the contest-scoped NFR-R03 rating invariant and its
acceptance scenario. The documented M1-03 handoff still requires owner confirmation; no member agreement or
runtime acceptance is claimed. Previously reviewed ownership, admission/reservation and email-boundary text is
preserved; no additional file or product policy changes are introduced.

Exact follow-up commands:

```sh
python3 /tmp/m0-12-review-doc-check.py
git diff --check
OPENSPEC_TELEMETRY=0 openspec validate --all --strict --no-interactive
```

All passed: the static checker resolved 17 local links/anchors, checked table structure, 13 future scenarios,
nine milestone rows, Proposed status, the three focused invariants and preservation of reviewed sections; strict
OpenSpec validation passed 11 items with 0 failures and existing informational notices. The checker source and
exact-commit CI evidence are recorded in PR #86. These are documentation checks, not executed runtime scenarios.
Runtime suites/native acceptance fixtures were not run locally; gateway/Compose checks were not repeated for
this text-only follow-up. Existing GitHub CI remains required at the pushed revision. ADR-0007 remains Proposed;
independent review precedes acceptance, and no admin bypass or merge is authorized by this follow-up.

### Acceptance record

The Orchestrator confirmed independent technical review passed at
`4d4710368e7ab73f4504d3eb22f4c343b7107f20`, all three follow-up findings were resolved and all 17 required checks
were independently verified. The Orchestrator approved ADR-0007 and authorized its acceptance and completion
through [PR #86](https://github.com/nvawntien/astracode/pull/86), with the existing administrator bypass solely for
the independent human approval requirement after all final-commit required CI checks pass. No failed CI bypass,
ruleset change or deployment is authorized. This record supersedes historical Proposed/pending-acceptance wording
in the verification notes above; it does not waive runtime prerequisites or accept pending member proposals.
All reviewed decisions, unresolved product choices, delivery-plan corrections and owner handoffs remain intact,
including active M1-03 transition confirmation, M1-04 readiness, M1-06 contracts and M1-11 transport decisions.
Acceptance/status changes introduce no runtime implementation. Exact final-commit and merge evidence is recorded
in PR #86; acceptance does not claim that its future runtime acceptance scenarios have been executed.
