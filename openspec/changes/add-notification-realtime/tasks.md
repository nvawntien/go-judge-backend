## 1. Scoped implementation tasks

Assignment is tracked in GitHub; [design.md](design.md) owns technical implementation guidance and file boundaries.
This central copy does not overwrite member task receipts. The M0-14 hold applies only to the shared host;
ordinary work and registered bounded fixtures on independent machines use the approved standing policy.
Each child already has its own Gate1/Apply; task completion still requires actual acceptance evidence. DEV-READY is the approved limited exception described in design.md, not F-READY or a
review/merge/activation waiver. Partial work/evidence never completes a whole task.

- [ ] 1.1 C01 Issue/verify Notification tickets through shared session policy. Verify: Original session_iat/session_exp and role; exp=min(now+60,session_exp), wrong purpose/owner/cutoff/unavailable negatives; never renew authority. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NTF-RT01; API-06/07/10/13/14. Frozen Tickets/Actor/Revocations. Local wrappers eligible only after child Gate1/Apply.

  **Deliverables / ownership:** Own realtime ticket usecase/handler; wrap shared primitives and exact r1 without new crypto/signing policy or inbox mutation.

  **Acceptance / tests:** Owned success; original exp<60s; invalid/forged/wrong-purpose/owner/key/expired ticket, missing/untrusted metadata; cutoff between originaliat and ticketiat, unavailable revocation, old/new token roles. Ticket cannot renew session or add current-role RPC. No user_id/body override and correct safe errors/no-store.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.2 C02 Implement coherent snapshot and durable version polling. Verify: Same predicate as REST; snapshot unread/version; committed changes only; bounded one poll per active owner per replica. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NTF-RT02, shared NC-02 visibility; API-08/10/11/14. Frozen RevisionReader/schema2; no dependency on Inbox unmerged code.

  **Deliverables / ownership:** Own postgres/revision*.go, polling hub and snapshot usecase; coherent read-only snapshot, bounded one owner poll/replica with per-subscriber authorization/count.

  **Acceptance / tests:** Remote commit visible, rollback no change, missing0/0, exact maxint64 version; Moderator/User same UUID cannot share forbidden count; separate owners isolated; many tabs one owner bounded poll, coalescing and configured queue/query caps; DB unavailable/cancel cleanup. Actual SQL isolation needs authorized resource evidence, not mock sequence.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.3 C03 Implement bounded SSE output and cleanup. Verify: Fresh session/expiry/revocation checks before private output and heartbeat; session-expiry close, 5min cap, Origin/slot/slow-client/write-failure cleanup. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NTF-RT01/03; API-07/09/10/13/14. C01/C02; isolated local HTTP only.

  **Deliverables / ownership:** Own bounded stream lifecycle/output/heartbeat/cleanup adapters using shared CheckOutput. Reject before headers or close after; no production route/Submission/shared policy edit.

  **Acceptance / tests:** Matching/absent vs foreign Origin, exact capacity429, revoked/outage during DB read or heartbeat, pause after session expiry,5min cap, slow-client latest-only, write/flush/cancel/disconnect cleanup and no orphan timer/goroutine. No private output after failed fresh check; accepted token-role refresh policy unchanged; no ticket/URL logging.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.4 C04 Build deterministic reconnect and two-replica fixtures. Verify: Snapshot repairs missed state, Last-Event-ID not replay, old-scope responses ignored; local two-replica test does not enable managed replicas contrary to ADR0007 §5.5. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NTF-RT02 reconnect/current-state repair. C02/C03. DEV-READY allows deterministic construction only; actual two-instance/resource execution separately gated.

  **Deliverables / ownership:** Own independent hub/handler fixture code and frame fixtures, central-coordinated opt-in real replica test design. No unmanaged runner, UI edits or managed multi-replica activation.

  **Acceptance / tests:** Other replica commit/missed wakeup, rollback, reconnect old/future/missing Last-Event-ID returns current filtered snapshot without replay or new effects; owner/scope isolation and cleanup. Full task requires actual applicable replica/resource evidence, not fake clock latency; retain unchecked status while acceptance is incomplete.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.5 C05 Verify authorization transition/concurrency acceptance. Verify: make test-notification-unit SLICE=realtime; authorized make test-notification-db SLICE=realtime; role/session/cutoff/pause/owner mismatch and coalescing/race cases. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NTF-RT01–03 authorization/concurrency. Actual feature code and registered test sources; standing local scope permits own-machine tests before F-READY, while lifecycle/shared-host gates remain.

  **Deliverables / ownership:** Own revision*_live_test.go and realtime auth/polling race tests. Central feature-selector registration required; SLICE=realtime baseline tests do not automatically exercise feature SQL.

  **Acceptance / tests:** Real snapshot isolation/coalescing and authorization transitions: originaliat cutoff, old token role without revocation, new claims, wrong owner, outage/pause/expiry, polling/resource bounds, rebalance-independent durable committed visibility. Actual named SQL cases non-skipped, source/limits/independent cleanup recorded.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.6 C06 Publish visibility/resource evidence and Gate 2 packet. Verify: Measured authorized replica p95/cleanup evidence and exact-head CI; no rewrite of Submission SSE, no managed multi-replica or route activation without owners. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** C01–C05 actual acceptance; normal Foundation dependencies; explicitly authorized real replica/measurement run and exact-head CI.

  **Deliverables / ownership:** Own scenario/visibility/resource evidence, single child progress/task record and draft PR. Record owner/connection load, poll/DB cost, p95 method and cleanup; mocks are not measurements.

  **Acceptance / tests:** Actual two-replica p95<=10s, bounded memory/DB/subscriber cleanup and failure cases; module/race, quick/full, contracts/lifecycle206events, strict OpenSpec/docs/scope/whitespace and exact-head CI. Independent cross-tool/human Gate2; no Submission regression, deployment/public route/managed replicas or lifecycle acceptance inferred.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

## Verification commands and final definition of done

Ordinary verification on independent machines under the already approved child/standing scope; shared-host resource-sensitive work still awaits explicit release:

```sh
GOTOOLCHAIN=go1.25.8 make test-notification-unit SLICE=realtime
# Once the owned feature packages exist, run their focused go test -race commands from services/notification.
GOTOOLCHAIN=go1.25.8 make test-notification-contracts
GOTOOLCHAIN=go1.25.8 make test-quick
GOTOOLCHAIN=go1.25.8 make test
openspec validate add-notification-realtime --strict --no-interactive
openspec validate --all --strict --no-interactive
git diff --check
```

The slice probe proves Foundation contracts, not completed feature behavior. Required feature package/test names
and scenarios must be recorded in each task's actual evidence. Ordinary Go1.25.8 unit probes need no Azure,
Auth/Problem/Contest/Kafka/SMTP server. Never run the proposal-only snapshot validator in Apply CI.

After actual feature-selector registration, own-machine runs use standing authority; shared-host runs still require a separately approved current window:
`NOTIFICATION_FIXTURE_ALLOW=1 NOTIFICATION_RESOURCE_AUTH_REF=<actual-reference> GOTOOLCHAIN=go1.25.8 make test-notification-db SLICE=realtime`.
Preserve one owning isolated resource supervisor, exact source, authorized caps and cleanup; no arbitrary/remote
DSN or automatic retry. Additional broker/replica/performance fixtures need their own approval. No previous
Foundation SQL receipt proves new feature source, no skipped fixture counts as PASS.

Use existing record-task.py only after full acceptance, citing the tested source ancestor and real UTC-Z
receipts; commit child checkbox and namespaced task record together. One child owner maintains progress under40
lines and handles actual participant evidence. Central owns the existing gate ledger; issues and draft PRs,
not copied review packets/status strings, establish assignments and review. No self-referential SHA requirement.
Independent cross-tool and human review plus current exact-head CI are required at Gate2. Task completion is
not whole-child merge/staging/archive/activation permission. Task completion grants no lifecycle authority; registered own-machine fixtures use the standing policy, while shared-host resources remain separately gated.

Focused code verification after owned packages exist: `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/application/usecase/realtime/... ./internal/adapter/inbound/http/handler/realtime/... ./internal/adapter/outbound/stream/...)`.
New TestRevision/TestRealtime owning SQL cases require central selector registration; two-replica latency requires actual authorized measurement.
