## 1. Scoped implementation tasks

Assignment is tracked in GitHub; [design.md](design.md) owns technical implementation guidance and file boundaries.
Use the [developer workflow](../../../../docs/process/workflow.md) for implementation and review.
DEV-READY and Gate1/Apply references below describe the original scope. The shared-host hold
and resource limits remain in force. Use only registered fixtures within the approved scope.

- [x] 1.1 A01 Implement one-snapshot page/unread/version queries. Verify: TestInboxSnapshotConsistency races insert/read/list; one shared owner/digest predicate before totals/pagination; empty page and exact decimal version. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-02; API-01/02/03/10/11/14. Depends on frozen InboxStore/schema2; DEV-READY local source is eligible only after child Gate1/Apply. Actual SQL is separately gated.

  **Deliverables / ownership:** Own inbox query/recipient-state repository files and usecase tests defined in design.md. Deliver coherent list/count/native Snapshot; no GET writes or public wiring.

  **Acceptance / tests:** Own empty/multiple/tied-date pages; common owner/digest filter; missing recipient; exact maxint64 version and subject>2^53; invalid/overflowing pagination; DB unavailable/cancel/rollback. Race insert/read with list: rows,total,page,unread_count,version must be from one REPEATABLE READ snapshot. Real SQL isolation evidence is required, not only mock query ordering.


- [x] 1.2 A02 Implement three owned REST operations using shared Actor policy. Verify: API-01..05/10/11; malformed/foreign/staff/anonymous cases; no current-role RPC or custom authorization copy. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-02; API-01..05/10/11/14. Frozen Actor/InboxStore and REST r1; fake stores allow independent handlers before actual SQL.

  **Deliverables / ownership:** Own inbox application usecases and three thin isolated-router HTTP handlers. Reuse shared trust/session check and pkg/response; strict parse/projection/error mapping in design.md. Production registration remains central.

  **Acceptance / tests:** Positive r1 envelopes/Cache-Control and empty inbox; anonymous/spoofed/missing/expired actor, unsupported role, unavailable revocation; repeated/unknown/empty query, page0/limit101; false/null/extra/trailing read body; malformed UUID; identical404 for foreign/missing/hidden even staff; safe503/500 and no invalid-input port mutation.


- [x] 1.3 A03 Implement idempotent read with current snapshot response. Verify: TestReadRetryAfterMutation retains first read_at, no second version bump; returns current coherent version/unread_count after insert/read races. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-02; API-04/05/12/14. A01 locking/snapshot contract and A02 wire shape; local code/doubles under DEV-READY, actual SQL resource-gated.

  **Deliverables / ownership:** Own inbox_read repository and mark-read usecase/tests. One recipient-locked transaction preserves first read_at, bumps version only on a first transition, returns current coherent count/version.

  **Acceptance / tests:** First/repeated/concurrent read retains same timestamp and one increment; insert or other-item read before retry yields newer current version/count without another increment; lock-wait sees latest committed state; cancellation/rollback leaves read/version atomic; uncertain COMMIT recovers on retry; invisible or expired identity cannot mutate. Actual owning SQL races must pass.


- [x] 1.4 A04 Build inbox/UI with scope-bound monotonic state. Verify: API-12/14; ignore lower version and previous credential-scope responses; clear state/close stream on logout/role/user switch; no blind count decrements. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-02 plus existing reference/privacy contracts; API-10/12/14. UI mock work can parallel A01–A03 after Inbox Gate1/Apply; live credential-scope, Problem detail and page/shell integration remain selective gates.

  **Deliverables / ownership:** UI-only files/tests in design.md; backend and UI responsibilities remain disjoint with one child owner/accounting. Reuse apiRequest, exact subject/version strings, scope-bound request/canRetry and optional invalidation adapter; shared Auth changes are limited to the authorized I03 credential boundary and recovery feedback. Verify two-tab marker failure, lock denial, delayed replies, session replacement, logout and stream retirement.

  **Acceptance / tests:** Loading/empty/populated/unavailable/error/read-pending; malformed/non-JSON gateway error; repeated read/no blind decrement; safe detail denial/unavailable; no unsafe HTML/URL/private cache. Concurrent lower/equal-conflicting/old-scope responses, new credential generation for same user, role/user/logout/unmount, page races, reconnect/abort and >2^53/maxint64 values. Live scope/detail criteria cannot be claimed from mocks; keep unfinished acceptance explicit.


- [x] 1.5 A05 Verify owned SQL, authorization and frontend contracts. Verify: make test-notification-unit SLICE=inbox; authorized make test-notification-db SLICE=inbox; concurrent read/insert/retry, safe detail-unavailable and 40+ API example conformance. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-02 all six scenarios; A01–A04 actual deliverables. Standing DEV-READY authorizes local implementation/registered owning-SQL tests. Task completion still requires every actual scenario/prerequisite; merge/lifecycle depends on genuine Foundation readiness.

  **Deliverables / ownership:** Own Inbox SQL/HTTP acceptance and coordinated UI evidence. Author inbox*_live_test.go; central harness owner must register actual selectors. The central registered SLICE=inbox selects the two actual feature groups and rejects absent source; historical Foundation fallback is not Inbox acceptance.

  **Acceptance / tests:** Non-skipped named feature SQL for isolation, uniqueness/rollback/read/insert/retry races and least privilege; full auth/foreign/role visibility matrix, API examples and UI stale-state/error/detail-unavailable conformance. Capture actual source, authorized limits/duration and independent cleanup. A skipped fixture or unavailable Problem contract is not passed acceptance.

- [x] 1.6 A06 Document Inbox behaviour and request independent review. Verify: make test-quick/full, exact-head CI, scenario references and disabled/public integration status; no staging/archive/activation claim before actual receipts. Owned files and parent cards: [permanent ledger](../../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** All A01–A05 acceptance and current Foundation prerequisites; exact reviewed source/contract pin required. Preparing a partial checkpoint never completes this task.

  **Deliverables / ownership:** Keep the feature documentation and PR current. Scenario→test/source/result mapping, actual UI contributor evidence, changed-file scope and unresolved owner/resource gates.

  **Acceptance / tests:** Go1.25.8 quick/full, own module/race/UI tests, permanent contract/lifecycle checks, strict child/all OpenSpec, links/whitespace and exact-head hosted CI. Independent technical review request only after criteria pass. No self-approval, merge/staging/archive or activation claim.

## Verification commands and final definition of done

Ordinary verification on independent machines under the already approved child/standing scope; shared-host resource-sensitive work still awaits explicit release:

```sh
GOTOOLCHAIN=go1.25.8 make test-notification-unit SLICE=inbox
# Once the owned feature packages exist, run their focused go test -race commands from services/notification.
GOTOOLCHAIN=go1.25.8 make test-notification-contracts
GOTOOLCHAIN=go1.25.8 make test-quick
GOTOOLCHAIN=go1.25.8 make test
openspec validate add-notification-inbox --strict --no-interactive
openspec validate --all --strict --no-interactive
git diff --check
```

The slice probe proves Foundation contracts, not completed feature behavior. Required feature package/test names
and scenarios must be recorded in each task's actual evidence. Ordinary Go1.25.8 unit probes need no Azure,
Auth/Problem/Contest/Kafka/SMTP server. Never run the proposal-only snapshot validator in Apply CI.

After actual feature-selector registration, own-machine runs use standing authority; shared-host runs still require a separately approved current window:
`NOTIFICATION_FIXTURE_ALLOW=1 NOTIFICATION_RESOURCE_AUTH_REF=<actual-reference> GOTOOLCHAIN=go1.25.8 make test-notification-db SLICE=inbox`.
Preserve one owning isolated resource supervisor, exact source, authorized caps and cleanup; no arbitrary/remote
DSN or automatic retry. Additional broker/replica/performance fixtures need their own approval. No previous
Foundation SQL receipt proves new feature source, no skipped fixture counts as PASS.

Track verified tasks here and link tests in the PR under the [developer workflow](../../../../docs/process/workflow.md). Keep operational limits intact. For resource use, registered own-machine fixtures use the standing policy, while shared-host resources remain separately gated.

Frontend focused verification on independent machines within standing scope (the shared-host hold remains): `(cd website && npm run typecheck && npm test -- notifications)`.
Backend focused commands after owned packages exist: `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/application/usecase/inbox/... ./internal/adapter/inbound/http/handler/inbox/...)`;
repository cases use the actual TestInbox/TestRead names in postgres. Backend owner records UI evidence; no separate UI progress/approval framework.
