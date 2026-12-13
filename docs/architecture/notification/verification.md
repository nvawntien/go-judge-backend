# Requirements, discovery, dependencies and verification

## Requirement coverage

Scope authority: [PRD F-21](../../product/prd.md#f-21-notifications--must-core-events--new),
PRD Appendix A notification row; [FRD UC-01](../../product/frd.md#uc-01-submit-community-content),
UC-04 and UC-08; [delivery-plan M1-10](../../product/delivery-plan.md#m1--community-core-and-premium).
Only F-21/product-related use cases were consulted; no product document is changed.
Six behavioral children exclusively own 9 Notification and 3 realtime requirements, **46 scenarios** in total; Foundation and SMTP are explicit structural skip_specs changes. Existing
13 Notification and 17 Submission realtime requirements remain unchanged (eventual totals 22 and 20).

| Requirement / source | Delta / program cards | Testable acceptance and limits |
|---|---|---|
| Notification-owned persistence, ADR-0007/0011 | NC-01/09; T01–03,T12 | Own DB/least privilege, Goose, version-before-start, transactional receipts/effects, no cross-service FK/SQL |
| F-21 inbox/unread/on-site | NC-02; T04,T11 | API-01–05/10, owned page/count snapshot, first read idempotency, empty state, no staff override |
| F-21/UC-08 problem/quiz approval/changes/rejection | NC-03; T05,T11 | Each accepted outcome, exact historical review/decision, no content/comment, frontend authorized detail read |
| FRD UC-01 failed pre-check | NC-03; T05 | Failed only creates notice; passed/system_error no failure notice; safe reference and no diagnostics |
| F-21 moderator count digest; PRD Appendix A | NC-04; T06 | 09:00 UTC+7 nonzero counts, real authoritative query not event projection; snapshot/fanout restart and role authorization; approved exclusive 09:15 cutoff; authoritative eligibility/queue definitions still need owning review |
| F-21 registered contest reminder + D01/D02 | NC-08; T10 | Same logical normal/catch-up identity, independent channels/grants, original immutable window and obsolete/late denial; server/producer M2-01 |
| NFR-R04 at-most-once effect under replay | NC-01/05/08; T02,T04–06,T09–10,T13 | Duplicate/concurrent fact, version switch, offset gap, logical alias, persistent read/delivery evidence; no exactly-once mailbox claim |
| ADR-0009 generic SMTP/Auth isolation | NC-05, NC-06; T08,T09,T13 | Transcript/fault and Auth regression tests, DATA vs QUIT, accepted/uncertain no resend, actual controller fencing and cleanup |
| ADR-0007 eligible background Auth lookup | NC-07; T09,T12 | mTLS+scoped method, active/verified/nonsuspended, missing/ineligible indistinguishable, current lookup per permitted attempt, no address storage/logs |
| ADR-0014 accepted native protocol | NC-08; T10,T13 | Every R01-01..07 and R02-01..07 case, same-attempt recovery/seal races, typed channel outcomes, exclusive commit cutoff and uncertainty classes |
| F-21 realtime, NFR-P05/C04 | NTF-RT01, NTF-RT02, NTF-RT03; T07,T11,T13 | API-06–10; two replicas, p95<=10s event-to-visibility measured, current snapshot/reconnect, slow client/resource cleanup; preserve Submission RT-01..17 |
| NFR-A04 failure isolation | NC-05/07/09; T09,T12–13 | Stop Notification/lookup/relay under controlled fixture; in-app independent of email and core journeys unaffected |
| NFR-S01/S02/S03/S08/S09/S12/S13 | NC-01..03/06/07/09, NTF-RT01/03; T01–14 | Trusted ingress/direct-listener negatives, ownership/staff denial, role-limited digest, premium read matrix, private identities, no secrets/addresses/body/comments in telemetry |
| NFR-D05..D09 | NC-09; T01–03,T12–14 | Reviewed migrations/config/flags, scenario evidence, exact-head CI and independent review; no runtime Apply during Propose |
| NFR-O01/O02 | NC-09; T02,T12–14 | Safe correlation provenance, bounded kind/channel/outcome/reason labels, lag/backlog/age/quota/uncertainty signals; no user/event/attempt ID as metric labels |
| D04/D05/D06 owner limits | NC-03/09; T05,T11,T14 | Problem detail authorization; Auth publication separate follow-up; Analytics completeness M3-04; no implementation takeover |

The tests named in task cards are planned acceptance obligations, not passing existing tests. All 46 scenarios
map through their requirement row to those cards; final child evidence must identify each scenario by name,
test/command/source SHA/result and intentional skip. No box can be checked from this proposal-only audit.

Excluded explicitly: social/post/follow, premium granted/expiry, System Design, mute preferences, Analytics,
rating, Contest server/producer and broad retention/notification settings. These remain their delivery-plan
owners. No new user business feature is inferred from a convenient framework.

## Committed discovery evidence

| Source at baseline / inspected remote | Observed versus proposed |
|---|---|
| services/* and workers/judge; docs/codebase ARCHITECTURE/FLOWS/DATA | Four implemented runtimes; no Notification or Contest service/database. GORM with owning SQL tx; Gin ports/use cases/adapters/container/Wire layout |
| services/auth/internal/domain/entity/user.go; owning PostgreSQL model | UUID string user ID, is_active activation/verification, independent suspension and supported role. No need for a fictitious email_verified column |
| proto/auth/v1/user_internal.proto and Auth grpc server | PublicUserService returns UUID/username only; no recipient or moderator-directory methods; current constructor has no supplied TLS/method auth options |
| services/auth/internal/adapter/outbound/mail/smtp_provider.go | DialContext, SMTP socket deadline, TLS/STARTTLS; after successful DATA Close returns Quit error. No durable delivery/claims; Auth policies/templates live here and must be preserved |
| services/submission HTTP ticket/events handlers and application/result use case | Existing purpose ticket pattern, instance-local SSE, committed terminal result events; not a reusable multi-replica Notification service |
| pkg/middleware/auth.go; pkg/response; envoy/routes.json | Gateway header trust/logout cutoff and legacy error codes; routing inventory must match new router. A direct listener trusting arbitrary headers is unsafe |
| docs/architecture/contracts/openapi/problem.yaml; proto/*; pkg/pb/* | OpenAPI 3.1 and native versioned protobuf conventions already established; use them, no alternative API framework |
| website/src/components/Header.tsx:300–334; AuthProvider/API/submission-stream modules | Existing static bell with “No notifications yet”, no Notification API integration; preserve shell/auth patterns through centrally owned edits |
| docker-compose.yml MailHog; scripts/verify.sh; scripts/test-postgres-integration.sh | Local SMTP 127.0.0.1:1025/UI8025; module-scoped checks; disposable real SQL tests require resource coordination. No Notification fixture exists yet |
| PR #89 f0d191aeb74f118ba9f61dafdff358164c10d306, committed pkg/outbox README/publication contract/progress | Isolated shared core only, 4/13 tasks accounted, 11 real SQL cases recorded; not merged/production relay integration. Registry cohorts/lanes and broker sender are M1-13-owned |
| PR #84 51a53b8af2f743f02a07e081c47284faef8dd723 | Active observability work, unmerged. Reconcile shared config/logging/private metrics interfaces before final wiring; do not copy or claim active work is on develop |
| PR #92 b6ff087e62ec6b259e2d0eca2315df980a46f804 | Draft content-track staging guard; baseline DSA containment remains. Never introduce premium content previews or unapproved tracks through Notification |
| PR #91 0bca0dadbe7d73e781ddc24241647993c4740509 | Workload revision unmerged; current committed NFR targets still govern, no relaxed load assumption |

Remote work was read through committed Git objects only, never other agents' worktrees. No active PR/ref for
M1-04/07/08/Contest was found in the inspected remote branch/PR inventory; their required new server/producer
interfaces are future dependencies, not implemented facts. Other active `add-content-tracks` deltas touch
problem-catalog/content-moderation, so these Notification/realtime additions do not overlap them.

## Cross-milestone gates

| Owner | M1-10 can do without it | Required real handoff / acceptance before activation |
|---|---|---|
| M1-06/M1-11 (complete) | Reuse 14 schemas/six cohorts, 13 canonical requirements, 206 fixtures, Accepted ADR-0009/0014 | Preserve artifact hashes and accepted policies; do not modify their contracts |
| M1-13 | Consumer parsing/effect tests against accepted event records; local offset/fault tests | Producing owners integrate reviewed shared outbox, atomic publications, lane ordering/recovery; Notification does not implement relay |
| M1-07 Problem | Moderation consumer and count/detail client/UI behavior via owned contract doubles | Atomic precheck/decision producers, authorized historical detail API, durable idempotent count snapshots, correct Pending/claimed definition; new server/storage in Problem-owned change |
| M1-08 Quiz | UUID quiz reference fixtures using accepted schemas | Quiz moderation facts/count coverage and authorized detail visibility through Problem; no new Quiz service |
| Auth | Scoped client and directory snapshot contract tests, local SMTP doubles | Owning native/TLS/method review; T12 private email/directory server; T08 transport regression; current eligibility/privacy; owner quota/reserve evidence |
| M2-01 Contest | Reminder consumer, complete Authorize/Resolve/Outcome client, independent channel state using R01/R02 scripted authority | Durable schedule/grant serialization, producer logical uniqueness/catch-up, server snapshots, both race orders, real deadline/skew/fencing/channel evidence jointly with M1-10 |
| Frontend/M1-07 | Typed safe reference/error state and injected detail-link adapter | Reviewed actual Problem detail endpoint and author/staff/historical visibility; do not guess a route or bypass content entitlement |
| Platform/infra/observability owners | Local/unit fixture planning, disabled service config and sanitized hooks | Scoped identities/certificates, protected private listeners, gateway JWT/header/query redaction, secret delivery/egress, approved fixture windows, measured relay quota/Auth reserve and deployment readiness |
| M3-04 / D05 Auth follow-up | Preserve references/controlled event effects only | KPI completeness and account-event production remain separate. They do not block inbox/client contract development |

M2-01 sequencing: after the reviewed M1-10 contract/F-READY client checkpoint it can begin its server and
scheduler work; M1-10 does not require M2-01 to be fully implemented first. M1-10 core client code may be merged
under disabled Contest features using normal gates, with mock-based conformance clearly labeled. Joint live
reminder readiness is a later cross-owner checkpoint, not falsely checked off as M1-10 unit acceptance. Confirm
this dependency interpretation at Gate 1; no canonical delivery-plan edge is silently removed.

## Test levels and resource coordination

### Ordinary member development — no Azure or full stack

Use Go 1.25.8, Node 22.12+ (repo Node22 recommendation), current OpenSpec, Make and Docker Compose config tooling.
Work in one own worktree on the approved branch. Read root AGENTS and any new module instructions first.
After foundation, targeted card `go test` commands use deterministic in-process broker/RPC/clock/SMTP doubles;
they require no live Auth, Contest, Kafka, database, external provider or cloud. Frontend uses existing Vitest
and API/AuthProvider mocks. A local loopback scripted SMTP fixture can model protocol replies/cancellation
without mailing anyone; MailHog is for a separately authorized shared integration window.

Already available commands from repo root:

```sh
GOTOOLCHAIN=go1.25.8 make test-quick
GOTOOLCHAIN=go1.25.8 make test
openspec validate add-notifications-core --strict --no-interactive
openspec validate --all --strict --no-interactive
npm --prefix docs/architecture/contracts/events/checks ci --ignore-scripts
npm --prefix docs/architecture/contracts/events/checks test
```

New service commands in cards do NOT exist until foundation. The current `make test` does not yet register
Notification; Foundation F01/F07/F08 must add its module/tests to the actual verify/CI/migration tooling before F-READY, rather than waiting for integration. Passing today's
commands cannot prove a future Notification runtime. Propose validates only artifacts/unchanged baseline.

### Real local acceptance — separately authorized resource window

`make test-db` currently builds/starts disposable owning PostgreSQL/Redis suites; it is not a no-resource unit
command and does not yet include Notification. Do not run it uncoordinated. Central owner adds an explicitly
marked Notification fixture with loopback ephemeral ports, least-privilege roles, source/hash/limits, cleanup
trap and unique project label; existing Compose fixed names/ports are not safe parallel test isolation.
No exact Notification fixture command is claimed to exist today. Publish/review it in F07 before F-READY before use.

Coordinate with the current host fixture owners (especially M1-13/M0-14); obtain scope/time/resource approval,
inspect active tests/ports, use an agreed lock, record image/source/cgroup limits and cleanup, and release only
owned resources. Do not reuse another agent's databases/containers or invoke their measurement scripts.

Real SQL tests cover effect/marker atomicity, uniqueness, row/fence races, count snapshot consistency, restart,
rollback and actual primary recovery. Real Kafka + SQL tests cover offset gap, malformed/unsupported routing,
replay and broker outage. SMTP fixture transcripts cover 4xx/5xx, accepted DATA + failed QUIT, lost final reply,
context deadline and cancellation; process tests cover pauses/death/cleanup and no credential inheritance.
Two Notification replicas test durable polling and reconnect with a browser client, recording p95 event-time
to UI visibility separately from consumer lag and historical replay age. No performance claim from unit clocks.

Sanitized quarantine stores original broker reference/hash/category, not raw value or PII. An operator replay
requires original permitted broker retention or producer-owned corrected publication and reviewed identity
policy; this proposal does not fabricate a raw-DLT replay tool or unsafe repair/resend endpoint.

### Cross-service / managed acceptance

Auth/Problem/Contest real servers must pass native compatibility, scoped identity, deadline, outage and recovery
tests before affected functionality is activated. Test doubles prove client transitions only, not durable remote
serialization or clock safety. In-app admission plus skew must precede the exclusive cutoff after lock waits.
Test cancellation, delayed WAL acknowledgement, recovery and late visibility under
[ADR-0014](../adr/0014-contest-reminder-authorization.md). Count late commits and
acknowledgements separately. Unknown commit timestamps cannot establish timeliness. Physical controller fencing needs paused-worker and cleanup evidence, not a CAS unit test.

Managed email remains off until Accepted ADR-0009/0014 owner gates pass: verified sender/TLS/egress/secret/scoped
identity, measured bounded sessions/rates/retries, shared quota allocation/reserved Auth verification/reset
capacity, controlled-recipient burst/outage evidence, and failure isolation. MailHog receipt is not provider
quota, real mailbox or production readiness evidence. No cloud/vendor/production recipient access is authorized.

## Proposal checkpoint evidence

Actual local commands/results, exact pushed SHA and hosted links are recorded in progress.md and the draft PR.
Contract draft checks cover five Notification REST operations plus one coordinated Problem REST candidate (all OpenAPI structure/examples), six private RPC methods/proto syntax, 52 unchecked leaf tasks plus 14 stable program cards, an acyclic child DAG,
requirement/card coverage and Markdown targets/anchors. They do not count as implementation acceptance.
Known config warnings: OpenSpec currently ignores scalar artifact rules; this packet manually follows their
stated instructions without modifying shared harness config. Existing website lint and long-requirement notices
are non-failing. Expensive DB/Kafka/SMTP/managed fixtures are intentionally not run in Propose.

### Historical local results at reviewed edc70e5

- Baseline `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS; final `GOTOOLCHAIN=go1.25.8 make test`: PASS,
  including 627 website tests/build, Go module tests/vet/race and configuration checks.
- `npm --prefix docs/architecture/contracts/events/checks ci --ignore-scripts` then `test`: 206/206 PASS,
  no tests modified. This is the permanent locked reference suite, not a new runtime consumer suite.
- `openspec validate add-notifications-core --strict --no-interactive`: PASS;
  `openspec validate --all --strict --no-interactive`: 14/14 PASS.
- Isolated Python venv installed from `checks/requirements.lock`; `python checks/validate-proposal.py`: PASS,
  five Notification + one coordinated Problem REST operations, 40 valid request/response examples and typed
  negative checks, six private method inventory, 14 unchecked tasks/cards, 19-edge acyclic DAG, all 37 scenarios,
  87 local Markdown targets/anchors, accepted artifacts unchanged. Initial audit caught shorthand coverage IDs;
  expanded explicit IDs in the coverage table, kept assertions intact and reran successfully.
- `protoc` 36.1 descriptor-only syntax validation of all three draft files: PASS; no Go/protobuf runtime output.
- Scope and `git diff --check`: PASS before commit. Only this change directory is added.
- Local Node is v25.9.0 rather than the recommended Node22 series; local checks passed. Hosted CI's configured
  Node22 run supplies separate exact-head evidence; it is not claimed until completed in the PR discussion.
- Real SQL/Kafka/SMTP/replica/clock/managed fixtures: intentionally NOT run (Propose-only/resource boundary).
  No owner sign-off, Gate 1 approval, runtime correctness, private server or managed readiness is inferred.

### Focused refinement checkpoint

M110-R01–R06 are addressed in the permanent program/authorization/ledger, exclusive child plans and native/API
contracts. Actual current commands/results are recorded in review-refinement.md and PR #95. Historical counts
above are retained as review provenance, not claimed as the new audit totals. No runtime or owner approval is
inferred; all 52 leaf tasks and all child Gate 1/Gate 2/lifecycle receipts remain pending.
