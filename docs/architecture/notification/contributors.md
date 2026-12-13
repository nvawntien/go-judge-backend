# Contributor ownership and stable program cards

The Orchestrator directs A: Inbox/UI, B: Moderation/Digest and C: Realtime as initial human streams.
Foundation, SMTP refactor, complex delivery/authorization and integration stay central. Assignment authority is GitHub Issues [96](https://github.com/nvawntien/astracode/issues/96), [97](https://github.com/nvawntien/astracode/issues/97), and [98](https://github.com/nvawntien/astracode/issues/98); the generic roles below are not per-person assignment records. Each child design/tasks/progress owns its implementation plan, verification and current blockers; no personal prompts or duplicate Gate1 checklists are published here.
Read [program and actual child map](program.md), [onboarding](onboarding.md), [ledger](ledger.json),
[shared Actor policy](authorization.md), [design](design.md), [persistence](persistence.md),
[contracts](../contracts/notification/README.md) and [decisions](decisions.md).

## Foundation and dependencies

F01–F09 now own module/quick/full/CI registration, native generation tooling/approved DTOs, migration/test-db
harness, deterministic doubles and executable slice probes. These are no longer first introduced by T12.
See [measurable F-READY](program.md#foundation-ready); actual ready_commit is null until genuine lifecycle proof.
A/B/C use the same shared actor/visibility policy and partition infrastructure, not independent copies.
Private wire gates block only B04/D01/E01 or corresponding activation; unavailable digest servers do not block
Foundation or Inbox/Realtime/moderation-fact development against frozen ports.

## Member ownership

| Role | Actual child/tasks | Allowed vertical slice | Excluded hotspots | Estimate/risk |
|---|---|---|---|---|
| A | add-notification-inbox A01–A06 | inbox handlers/usecases/repositories and new inbox UI/page/tests | shared Actor/migration/codegen/router, Header/AppShell/AuthProvider | 3–4 expert days; auth/count races |
| B | add-moderation-notifications B01–B07 | accepted-event moderation, digest scheduler/repositories, reviewed count/directory clients | shared offset/policy/ports/SQL; Auth/Problem server | 3–4 days plus contract gates; snapshot/lock risk |
| C | add-notification-realtime C01–C06 | ticket/stream/revision adapters/tests | Submission SSE, gateway/shell, shared Actor | 2–3 days; bounded streaming/session risk |
| Central Foundation | add-notifications-core F01–F09 | common types/policy/fixtures/tooling/CI and migration sequence | no business handlers or active workers | 3–4 days plus approved fixture/lifecycle windows |
| Central Auth transport | extract-shared-smtp-transport S01–S05 | generic mechanics and preserved Auth adapter policy | no Notification business delivery | ~2 days plus Auth review |
| Central delivery | add-notification-email-delivery D01–D06 | durable email/controller/current resolver | shared contracts and Auth directory/server | ~4 days plus physical proof |
| Central authorization | add-contest-reminder-client E01–E06 | typed client/reminder and local in-app recovery | Contest server, another channel controller | ~4 days plus native/deadline proof |
| Central integration | integrate-notifications-core I01–I07 | final wiring/routes/shell/servers/evidence | no first module/CI/native tooling deferred here | 3–4 days plus joint readiness |

These are estimates, not commitments; split before Apply if 1–4 day/5–15-task bounds are exceeded. Only each
child owner updates its own tasks/progress; central owner controls migration numbering, shared DTO/policy changes,
approved codegen and final shell/router edits. Task branch/PR topology is independently develop-targeting;
[normal lifecycle and GOV-01](program.md#lifecycle-and-governance) do not permit a generic staging exemption.

## Stable card interpretation

T01–T14 below preserve reviewed program-card identity for traceability. Their old aggregate task lists are now
replaced by the actual 52 unchecked leaf tasks in eight proposals. The ledger is authoritative for executable
scope, dependencies and prerequisites; these cards provide feature context. M110-R01 supersedes T12's original
tooling ownership: module/CI/migration/native generation belongs Foundation/approved first adapter tasks.

Every card reads permanent canonical requirements, Accepted ADRs and the frozen contract manifest, not old
conversation history. Shared-interface gaps escalate with a failing case/compatibility impact to Foundation and
the owning service; stop only affected adapters, never invent wire or edit another child's files. Done requires
actual targeted tests, auth/concurrency/privacy negatives, owned DB proof where required, exact-head CI and
independent review. PR evidence records source/F-READY/manifest, commands/results/skips and external gates.
No fixture result supplies real remote/staging/managed evidence. No production/runtime/resource work occurs now.

## Task cards

### T01

**Establish Notification module and owning schema**

- **Objective / why:** Add reviewed schema with every uniqueness/FK/index from persistence.md, module/layout and disabled composition; no business workers started.
- **Requirements/contracts:** NC-01, NC-02, NC-05; ADR-0007/0011; read the common source pack and exact relevant draft.
- **Prerequisites:** Gate 1 and separate Apply authorization; F-READY is the output.

- **Role / wave:** Foundation owner; sequential foundation.

- **Owned files:** `services/notification/go.mod; internal/domain/entity/*; migrations/00001_initial_schema.sql; schema-version check`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Add reviewed schema with every uniqueness/FK/index from persistence.md, module/layout and disabled composition; no business workers started.
- **Positive, negative, authorization and concurrency tests:** Real isolated PostgreSQL: duplicate fact/effect/logical delivery/daily recipient; rollback atomicity; foreign FK; valid/up/down-on-empty and nonempty rollback refusal; runtime role cannot DDL; startup wrong-version stops.

- **Verification:** `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test ./internal/domain/... ./internal/adapter/outbound/persistence/postgres/...)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T02

**Freeze native ports, trust and event-consumer foundation**

- **Objective / why:** Implement bounded raw-envelope/selected-payload validator, receipt/transaction ports, shared auth/errors and consumer disposition infrastructure; no feature effects.
- **Requirements/contracts:** NC-01, NC-07, NC-09; ADR-0005/0007; permanent M1-06 fixtures; read the common source pack and exact relevant draft.
- **Prerequisites:** T01; F-READY is the output.

- **Role / wave:** Foundation owner; sequential foundation.

- **Owned files:** `services/notification/internal/application/port/*; internal/adapter/inbound/kafka/base*; internal/adapter/inbound/http/auth*; internal/domain/errors.go`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Implement bounded raw-envelope/selected-payload validator, receipt/transaction ports, shared auth/errors and consumer disposition infrastructure; no feature effects.
- **Positive, negative, authorization and concurrency tests:** Raw 65536/65537 bytes including whitespace/multibyte; exact int64 tokens; optional unknown fields; wrong source/topic/key; unsupported-first replay; DB error leaves offset; spoofed identity/unknown role fails; malformed input records sanitized metadata only.

- **Verification:** `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/adapter/inbound/... ./internal/application/port/...)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T03

**Publish reviewed F-READY contracts and reusable test harness**

- **Objective / why:** Freeze REST/native ports, mock Auth/Problem/Contest scripts, clock/skew/fence and SMTP doubles, transaction barriers; publish exact F-READY commit and contract manifest; feature-disabled health smoke.
- **Requirements/contracts:** All NC/NTF-RT interfaces; ADR-0005/0009/0014; read the common source pack and exact relevant draft.
- **Prerequisites:** T02; F-READY is the output.

- **Role / wave:** Foundation owner; sequential foundation.

- **Owned files:** `services/notification/internal/testkit/*; internal/application/port/* only reviewed freeze edits; future contract index and test helpers`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Freeze REST/native ports, mock Auth/Problem/Contest scripts, clock/skew/fence and SMTP doubles, transaction barriers; publish exact F-READY commit and contract manifest; feature-disabled health smoke.
- **Positive, negative, authorization and concurrency tests:** Each planned member package compiles against frozen ports; test doubles cover grant/deferral/seal/lost response/channel mismatch; known raw-value corpus matches permanent reference suite; no background side effects under default flags.

- **Verification:** `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/testkit/... ./internal/application/port/...)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T04

**Deliver own inbox, unread count and monotonic read API**

- **Objective / why:** Implement three documented REST use cases and owned repositories; coherent page/count/version and first-read idempotency with current role filtering.
- **Requirements/contracts:** NC-02; notification.openapi.yaml; NFR-S01/S02/R04; read the common source pack and exact relevant draft.
- **Prerequisites:** T03; F-READY required.

- **Role / wave:** Member A: inbox/UI; parallel after prerequisites; assembly at T12.

- **Owned files:** `services/notification/internal/application/usecase/inbox/*; inbound/http/handler/inbox/*; outbound/persistence/postgres/inbox*.go and recipient_state*.go`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Implement three documented REST use cases and owned repositories; coherent page/count/version and first-read idempotency with current role filtering.
- **Positive, negative, authorization and concurrency tests:** API-01..05/10; anonymous/foreign/staff ownership; malformed UUID/body/query; read/read and insert/read races; duplicate effects no unread drift; REPEATABLE READ count/version; empty inbox.

- **Verification:** `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/application/usecase/inbox/... ./internal/adapter/inbound/http/handler/inbox/... ./internal/adapter/outbound/persistence/postgres/...)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T05

**Deliver author moderation and failed pre-check effects**

- **Objective / why:** Map only accepted outcomes to safe author notices, atomically persisting receipt/effect/inbox; preserve historical review/decision references.
- **Requirements/contracts:** NC-01, NC-03; permanent pre-check/moderation schemas; D04; read the common source pack and exact relevant draft.
- **Prerequisites:** T03; F-READY required.

- **Role / wave:** Member B: moderation/digest; parallel after prerequisites; assembly at T12.

- **Owned files:** `services/notification/internal/application/usecase/moderation/*; inbound/kafka/moderation*.go; outbound/persistence/postgres/moderation_effect*.go`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Map only accepted outcomes to safe author notices, atomically persisting receipt/effect/inbox; preserve historical review/decision references.
- **Positive, negative, authorization and concurrency tests:** Problem+Quiz approval/changes/rejection and failed pre-check; passed/system_error no notice; concurrent duplicate/version switch/replay and commit-offset gap; conflict quarantine; no comment/diagnostic/premium content anywhere.

- **Verification:** `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/application/usecase/moderation/... ./internal/adapter/inbound/kafka/...)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T06

**Deliver daily authoritative moderator digest**

- **Objective / why:** Implement durable 09:00 local-date batch, frozen counts/directory pages and restartable unique recipient fanout; approved exclusive 09:15 cutoff with required durable commit proof.
- **Requirements/contracts:** NC-04; D10-02/03; Auth directory and Problem count proto; read the common source pack and exact relevant draft.
- **Prerequisites:** T05; F-READY required.

- **Role / wave:** Member B: moderation/digest; parallel after prerequisites; assembly at T12.

- **Owned files:** `services/notification/internal/application/usecase/digest/*; outbound/problem/review_counts*.go; outbound/auth/digest_directory*.go; outbound/persistence/postgres/digest*.go`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Implement durable 09:00 local-date batch, frozen counts/directory pages and restartable unique recipient fanout; approved exclusive 09:15 cutoff with required durable commit proof.
- **Positive, negative, authorization and concurrency tests:** Nonzero/zero counts; upstream unavailable vs zero; incomplete/expired directory; role eligibility; two schedulers; crash after partial fanout; midnight/UTC+7 date; 09:00/09:15 equality and no historical catch-up. Defaults remain gated until affected owner contracts and runtime acceptance pass.

- **Verification:** `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/application/usecase/digest/... ./internal/adapter/outbound/problem/... ./internal/adapter/outbound/auth/...)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T07

**Deliver owner-scoped realtime invalidation**

- **Objective / why:** Implement separate-purpose ticket and metadata SSE, latest-only coalescing, bounded per-active-user durable version polling and cleanup; preserve Submission behavior.
- **Requirements/contracts:** NTF-RT01..03; NFR-C04/P05; notification.openapi.yaml; read the common source pack and exact relevant draft.
- **Prerequisites:** T03; F-READY required.

- **Role / wave:** Member C: realtime; parallel after prerequisites; assembly at T12.

- **Owned files:** `services/notification/internal/application/usecase/realtime/*; inbound/http/handler/realtime/*; outbound/stream/*; outbound/persistence/postgres/revision*.go`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Implement separate-purpose ticket and metadata SSE, latest-only coalescing, bounded per-active-user durable version polling and cleanup; preserve Submission behavior.
- **Positive, negative, authorization and concurrency tests:** API-06..10; revoked/expired/wrong-purpose/foreign-origin tickets; flush/write failure/cancel; two replicas observe external commits; reconnect snapshot; slow client; no rollback notification; bounded DB/subscriber resources.

- **Verification:** `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/application/usecase/realtime/... ./internal/adapter/outbound/stream/... ./internal/adapter/inbound/http/handler/realtime/...)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T08

**Extract generic SMTP transport with Auth regression evidence**

- **Objective / why:** Separate protocol mechanics from existing Auth templates/policy, classify DATA vs QUIT, implement minimum caller/socket deadlines and cancellation, preserve Auth public behavior. No Notification policy in shared pkg.
- **Requirements/contracts:** NC-06; Accepted ADR-0009; separate refactor workflow; read the common source pack and exact relevant draft.
- **Prerequisites:** T03; F-READY required.

- **Role / wave:** Auth/shared-transport owner (separate refactor); parallel after prerequisites; assembly at T12.

- **Owned files:** `pkg/mailtransport/*; services/auth/internal/adapter/outbound/mail/smtp_provider*.go only; Auth wiring by central owner`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Separate protocol mechanics from existing Auth templates/policy, classify DATA vs QUIT, implement minimum caller/socket deadlines and cancellation, preserve Auth public behavior. No Notification policy in shared pkg.
- **Positive, negative, authorization and concurrency tests:** Existing Auth verification/reset suites and link/template/TLS regression; local SMTP transcript tests for STARTTLS/cert/auth, accepted DATA+failed QUIT, dropped DATA reply, 4xx/5xx, cancellation/cleanup; no external email.

- **Verification:** `(cd pkg && GOTOOLCHAIN=go1.25.8 go test -race ./mailtransport/...); (cd services/auth && GOTOOLCHAIN=go1.25.8 go test -race ./internal/adapter/outbound/mail/... ./internal/application/usecase/auth/...)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T09

**Deliver durable email state and fenced execution controller**

- **Objective / why:** Implement channel store/claims, durable outcome history, only-winner launch controller, Auth resolver client and retry budgets. Can use MailTransport double until T08 merges; actual SMTP acceptance requires T08.
- **Requirements/contracts:** NC-05/06/07/09; MailTransport and DeliveryStore ports; ADR-0009; read the common source pack and exact relevant draft.
- **Prerequisites:** T03; F-READY required.

- **Role / wave:** Central durable-email owner; parallel after prerequisites; assembly at T12.

- **Owned files:** `services/notification/internal/application/usecase/delivery/*; outbound/mail/*; outbound/auth/email_recipient*.go; outbound/persistence/postgres/delivery*.go; cmd/smtp-attempt/*`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Implement channel store/claims, durable outcome history, only-winner launch controller, Auth resolver client and retry budgets. Can use MailTransport double until T08 merges; actual SMTP acceptance requires T08.
- **Positive, negative, authorization and concurrency tests:** Local SMTP outcomes, transient/permanent split, intent/acceptance crash windows, paused stale worker and expired lease, cleanup failure, restart INDETERMINATE no resend, address privacy, current recipient changes, quota/rate saturation. Controller authority belongs only to current fenced launch.

- **Verification:** `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/application/usecase/delivery/... ./internal/adapter/outbound/mail/... ./internal/adapter/outbound/persistence/postgres/...)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T10

**Deliver Contest authorization client and independent reminder channels**

- **Objective / why:** Persist logical channel obligations/aliases and immutable attempts; implement typed Authorize/Resolve/Outcome client, primary in-app recovery and exclusive cutoff barrier; integrate frozen A/D ports via doubles first.
- **Requirements/contracts:** NC-01/08; Accepted ADR-0014; Contest proto; starting-soon schema; read the common source pack and exact relevant draft.
- **Prerequisites:** T03; F-READY required.

- **Role / wave:** Central authorization owner; parallel after prerequisites; assembly at T12.

- **Owned files:** `services/notification/internal/application/usecase/reminder/*; outbound/contest/*; inbound/kafka/reminder*.go; outbound/persistence/postgres/reminder*.go`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Persist logical channel obligations/aliases and immutable attempts; implement typed Authorize/Resolve/Outcome client, primary in-app recovery and exclusive cutoff barrier; integrate frozen A/D ports via doubles first.
- **Positive, negative, authorization and concurrency tests:** All ADR-0014 R01/R02 cases; old/new reschedule order; no replacement under uncertainty; deferral same-attempt advance; seal-vs-authorize; conflicting evidence; email/in_app mismatch; no grant/start extension; clock/lock/commit cutoffs and post-expiry read-only recovery. Real deadline proof remains activation gate.

- **Verification:** `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/application/usecase/reminder/... ./internal/adapter/outbound/contest/... ./internal/adapter/inbound/kafka/...)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T11

**Deliver frontend inbox, unread badge and authorized detail navigation**

- **Objective / why:** Use existing API/AuthProvider, controlled templates and exact reference.subject; wire stream client behind an injected adapter until T07 is ready. No Header/AppShell changes in member PR.
- **Requirements/contracts:** NC-02/03; NTF-RT01/02; REST contract and Problem-owned detail handoff; read the common source pack and exact relevant draft.
- **Prerequisites:** T04; F-READY required.

- **Role / wave:** Member A: inbox/UI; parallel after prerequisites; assembly at T12.

- **Owned files:** `website/src/features/notifications/*; website/tests/notifications-*.test.*; website/src/app/notifications/page.tsx only`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Use existing API/AuthProvider, controlled templates and exact reference.subject; wire stream client behind an injected adapter until T07 is ready. No Header/AppShell changes in member PR.
- **Positive, negative, authorization and concurrency tests:** Own/loading/empty/unavailable/error states, logout/user-switch clears private cache and stream, coherent badge, repeated read, paging inserts, reconnect invalidation, expired session, malformed/non-JSON gateway response, foreign detail denial, Problem unavailable, no premium text/comment cache or unsafe HTML. Actual detail link waits for M1-07 contract.

- **Verification:** `(cd website && npm run typecheck && npm test -- notifications)`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T12

**Integrate reviewed private servers, gateway, configuration and shared wiring**

- **Objective / why:** Land coordinated Auth private servers, existing reviewed client compatibility, route parity and final feature wiring; Foundation/first adapter tasks already own necessary generated artifacts and module/Goose/CI checks. External Problem/Contest servers stay owned outside M1-10. Publish flags disabled and trustworthy listener/security prerequisites.
- **Requirements/contracts:** NC-07/09; all private/REST drafts; ADR-0005/0007/0011; owner gates; read the common source pack and exact relevant draft.
- **Prerequisites:** T04, T06, T07, T08, T09, T10, T11; F-READY required.

- **Role / wave:** Central integration owner with Auth/platform review; sequential central integration.

- **Owned files:** `services/notification/internal/container/*; cmd/server/*; shared config; already reviewed generated pkg/pb/ compatibility wiring; Auth private recipient/directory adapters; envoy/*; website Header/AppShell; final Compose/service assembly (initial migration runner/verify+CI registration moved to F01/F07/F08)`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Land coordinated Auth private servers, existing reviewed client compatibility, route parity and final feature wiring; Foundation/first adapter tasks already own necessary generated artifacts and module/Goose/CI checks. External Problem/Contest servers stay owned outside M1-10. Publish flags disabled and trustworthy listener/security prerequisites.
- **Positive, negative, authorization and concurrency tests:** Private method mTLS/service authorization, missing/ineligible account indistinguishability, directory snapshot pages/retry, gateway spoofed headers and untrusted direct-listener denial; router parity, generated diff reproducibility, schema-startup and disabled-worker config tests; no credentials in examples.

- **Verification:** `GOTOOLCHAIN=go1.25.8 make test-quick; GOTOOLCHAIN=go1.25.8 make test; run reviewed protobuf/router/config checks`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T13

**Verify owned-stack recovery and publish external acceptance gates**

- **Objective / why:** Run real authorized local owning-DB/Kafka/Auth/SMTP and two-replica Notification tests, record each scenario and remaining Problem/Contest managed gate separately; never infer unavailable external readiness from mocks.
- **Requirements/contracts:** All 46 delta scenarios; NFR-D09/R04/P05/C04/A04; dependency matrix; read the common source pack and exact relevant draft.
- **Prerequisites:** T12; F-READY required.

- **Role / wave:** Central acceptance owner plus feature owners; sequential central integration.

- **Owned files:** `services/notification integration tests/test fixtures; owning evidence directory; shared test registration through integration owner`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Run real authorized local owning-DB/Kafka/Auth/SMTP and two-replica Notification tests, record each scenario and remaining Problem/Contest managed gate separately; never infer unavailable external readiness from mocks.
- **Positive, negative, authorization and concurrency tests:** Transactional dedup/concurrency/replay, commit-offset gap, crash/outcome windows, all accepted deadline/fence/channel cases, Auth regression, 2-replica p95<=10s, failure isolation and sanitized observability. External unavailable cases remain explicitly pending and feature gated.

- **Verification:** `Reviewed isolated fixture command after resource approval; GOTOOLCHAIN=go1.25.8 make test; npm --prefix docs/architecture/contracts/events/checks test`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.

### T14

**Publish contracts, runbooks and Gate 2 readiness ledger**

- **Objective / why:** Publish permanent approved contracts/ports, migration/retention/replay/recovery/managed-disabled runbooks and evidence; reconcile all task/child acceptance without editing accepted ADR/product/delivery plan.
- **Requirements/contracts:** NC-09; workflow Gates1/2; all accepted owner handoffs; read the common source pack and exact relevant draft.
- **Prerequisites:** T13; F-READY required.

- **Role / wave:** Central change owner; sequential central integration.

- **Owned files:** `docs/architecture/contracts index; codebase docs; owning service README/runbooks; each approved change tasks/progress only by its owner`.
- **Shared files:** common exclusions above; request central/owning review for any edit.

- **Required behavior/deliverables:** Publish permanent approved contracts/ports, migration/retention/replay/recovery/managed-disabled runbooks and evidence; reconcile all task/child acceptance without editing accepted ADR/product/delivery plan.
- **Positive, negative, authorization and concurrency tests:** Links/anchors, strict all OpenSpec, permanent 206 suite, changed-file/secret/whitespace checks, exact-head hosted CI, independent cross-tool and human Gate2 review; no self-approval or enabled managed mail without owners.

- **Verification:** `openspec validate --all --strict --no-interactive; GOTOOLCHAIN=go1.25.8 make test; git diff --check`. Include fixture opt-in/source identity and non-skipped results for SQL/broker/controller evidence.
- **External dependencies:** see [gate matrix](verification.md#cross-milestone-gates); remote/server/security evidence is not implied by doubles.
- **Done/evidence/PR/non-goals/gap handling:** common task-card rules apply; attach test names, commands, exact SHA, results and honest remaining gates before requesting completion.
