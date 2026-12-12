## 1. Scoped implementation tasks

Assignment is tracked in GitHub; [design.md](design.md) owns technical implementation guidance and file boundaries.
This central copy does not overwrite member task receipts. The M0-14 hold applies only to the shared host;
ordinary work and registered bounded fixtures on independent machines use the approved standing policy.
Each child already has its own Gate1/Apply; task completion still requires actual acceptance evidence. DEV-READY is the approved limited exception described in design.md, not F-READY or a
review/merge/activation waiver. Partial work/evidence never completes a whole task.

- [ ] 1.1 B01 Implement author outcome mapping from accepted facts. Verify: Problem/Quiz approval/changes/rejection/failed-precheck only; safe controlled references; passed/system_error has no failure notice. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-03 author/precheck scenarios. Accepted two Problem-owned event schemas and Foundation decoder; no live server needed. DEV-READY eligible after child Gate1/Apply.

  **Deliverables / ownership:** Own pure moderation mapping/usecase files; output typed safe Effect/Reference. Recipient=payload.user_id, exact content subject/review/decision identity; no comments/diagnostics/content.

  **Acceptance / tests:** Both problem numeric IDs (including>2^53/int64max) and quiz UUID; approved/changes_requested/rejected with rejection category; failed precheck only, passed/system_error no failure notice. Distinct historical decisions remain separate. Unknown optional values tolerated via shared decoder; routing/unsupported/malformed delegated; no raw text/PII projected or logged.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.2 B02 Apply atomic receipts/effects through shared partition infrastructure. Verify: Concurrent duplicate/version replay/commit-offset gap; known-field conflict quarantine; no direct MarkMessage on a later unresolved partition record. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-03 plus Foundation at-most-once/partition invariants, NFR-R04. B01 and frozen EffectUnitOfWork/Store/Frontier. Full actual transaction/broker proof remains separately gated.

  **Deliverables / ownership:** Own feature Kafka adapter and moderation EffectWriter SQL; use the one Foundation transaction for fact/effect/inbox/version/disposition and its frontier after commit. No shared transaction/frontier rewrite or direct later-record MarkMessage.

  **Acceptance / tests:** Concurrent duplicate20facts, version/replay/commit-before-ack redelivery, known-field conflict/no overwrite, writer/commit rollback, empty-effect accepted fact, unsupported-first replay and malformed/unselected disposition without dedup poisoning. Later observed completion cannot cover unresolved earlier record; numeric offset gaps and stale rebalance generation. Conflict disposition mapping must be reviewed before completion; no invented category/success ack. Real SQL/atomicity and broker evidence cannot be inferred from doubles.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.3 B03 Implement approved-direction daily scheduler with advisory-lock ownership. Verify: TestDigestAdvisoryLock requires dedicated session while running; loss cancels/fences writes; 09:00 due, [09:00,09:15), Pending+claimed-undecided, zero closes daily batch. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-04 scheduled/lock/cutoff scenarios. Approved09:00/[09:00,09:15) direction. Standing local scope permits feature/test work; shared persistence promotion and actual resource proof remain selective gates.

  **Deliverables / ownership:** Own digest schedule/lock policy files as design.md; dedicated session advisory lock for real run, cancellation/fencing on lock loss. No worker activation, borrowed pooled session lock or invented migration.

  **Acceptance / tests:** 08:59:59,09:00,09:14:59,exact09:15, UTC/local day boundary; two contenders one owner; lock/session loss during RPC/effect; restart/reacquisition; zero vs unavailable; no historical backlog. Persistent run binding, generation fencing, admission cutoff and actual-commit recovery require reviewed mapping/helper and owning SQL. Retain an actual pre-cutoff-admitted late commit; never infer a physical commit deadline from BEGIN/cancellation or create a post-cutoff replacement.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.4 B04 Generate reviewed count/directory clients before adapter implementation. Verify: Exact digest r2 contracts/ADR0015 now have owner acceptance; adopt approved generated clients before adapters; pinned generation/diff check plus deterministic lost/expired/incomplete snapshot doubles; do not invent wire or wait for real servers to write B01/B02. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-04 authoritative count/directory. Requires appropriate Foundation/child authorization plus actual ADR0015 architecture/Auth acceptance and exact Auth/Problem native/security/queue reviews before generation.

  **Deliverables / ownership:** Only approved count/directory client sets and owned adapters; central coordinates pinned promotion/generation, manifest/hash/diff check before adapter import. Servers remain their owners; no cross-service SQL or public lookup substitution.

  **Acceptance / tests:** Stable same-request/snapshot/page recovery after lost reply; nonzero/zero and complete empty directory; partial/mixed/expired/looped pages and capacity bound; unavailable differs from zero; exact counts, native ID/time validation;2s/call,3calls/5s plus cutoff; mTLS/method identity and wrong-caller negatives. Actual approved source/generation and owner conformance required; draft descriptor/doubles alone do not complete B04.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.5 B05 Implement frozen daily evidence and unique restartable fanout. Verify: No partial directory complete; immutable successful snapshots; daily recipient uniqueness; concurrent controller/restart/cutoff and uncertain commit recovery; no historical batch catch-up. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-04 frozen/fanout/restart/cutoff. B03 policy; B04 for real adapters; central schema/run/request/expiry mapping and reviewed admission/cancellation/primary-recovery helper. Standing local work may proceed; unpromoted shared persistence must not be invented or adopted without review.

  **Deliverables / ownership:** Own digest private storage/fanout logic and later SQL in design.md. Freeze successful counts and COMPLETE recipient evidence, zero closes date; unique daily recipient+matching inbox+version commit atomically without a Kafka fact.

  **Acceptance / tests:** Frozen nonzero/zero and complete-empty set; unavailable not zero, partial/expired/mixed snapshots no effect; changed evidence/overflow rejected. Concurrent controllers/duplicate recipients, stable target IDs, partial restart, lock loss, cutoff and uncertain commit response/primary recovery. After cutoff only recover existing commits, never create/retry backlog. Real unique/FK/locking/generation/rollback/primary-recovery and no-new-attempt cutoff acceptance required; admitted late commits remain actual effects; do not manufacture absent columns.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.6 B06 Verify moderation/digest privacy and owning SQL races. Verify: make test-notification-unit SLICE=moderation; separately approved make test-notification-db SLICE=moderation; source outages differ from zero, no raw details/PII, owner-role/snapshot/cutoff cases. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** NC-03/04 privacy/owning concurrency. Requires actual feature implementation and registered source; independent-machine fixture execution uses standing bounds. Normal lifecycle and shared-host resource gates remain; old one-shot windows are not reused.

  **Deliverables / ownership:** Own moderation*_live_test.go/digest*_live_test.go and privacy tests; central registers feature selectors. SLICE=moderation baseline Foundation tests are not evidence of feature cases.

  **Acceptance / tests:** Actual fact/effect/version atomicity and all duplicate/conflict/offset/daily uniqueness/lock/snapshot/recovery races; non-skipped SQL and least privilege. Capture storage/log/metric output: no raw body/comment/diagnostic/address/premium content or high-cardinality private labels. Record source/limits/cleanup. Queue/eligibility/security/producer readiness needs real owners, not doubles.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

- [ ] 1.7 B07 Publish evidence and source-readiness gates. Verify: CI and scenario coverage pass; real Problem counts/details/quiz producer/Auth directory remain explicit activation gates, not fabricated from doubles; normal lifecycle receipts required. Owned files and parent cards: [permanent ledger](../../../docs/architecture/notification/program.md#task-accounting).

  **Requirements / prerequisites:** Actual B01–B06 criteria, exact contracts/source/CI; pending gates remain pending in a partial checkpoint.

  **Deliverables / ownership:** Own child documentation, one progress/task record and draft PR evidence. Map each NC-03/04 scenario to real tests/results, reference correct producer/Auth/Problem details/counts/directory boundaries.

  **Acceptance / tests:** Module/race, permitted feature/resource tests, quick/full, permanent206 events/contracts/lifecycle, strict OpenSpec/link/scope/whitespace and exact-head CI; independent cross-tool/human review. No invented remote readiness or lifecycle completion; managed activation, merge/staging/archive remain separately unauthorized.

  **Completion evidence:** Committed implementation ancestor, actual commands/test names/results/skips and owned diff; update this checkbox and existing namespaced child receipt together only when all criteria pass. Record partial/blocker state in progress.md.

## Verification commands and final definition of done

Ordinary verification on independent machines under the already approved child/standing scope; shared-host resource-sensitive work still awaits explicit release:

```sh
GOTOOLCHAIN=go1.25.8 make test-notification-unit SLICE=moderation
# Once the owned feature packages exist, run their focused go test -race commands from services/notification.
GOTOOLCHAIN=go1.25.8 make test-notification-contracts
GOTOOLCHAIN=go1.25.8 make test-quick
GOTOOLCHAIN=go1.25.8 make test
openspec validate add-moderation-notifications --strict --no-interactive
openspec validate --all --strict --no-interactive
git diff --check
```

The slice probe proves Foundation contracts, not completed feature behavior. Required feature package/test names
and scenarios must be recorded in each task's actual evidence. Ordinary Go1.25.8 unit probes need no Azure,
Auth/Problem/Contest/Kafka/SMTP server. Never run the proposal-only snapshot validator in Apply CI.

After actual feature-selector registration, own-machine runs use standing authority; shared-host runs still require a separately approved current window:
`NOTIFICATION_FIXTURE_ALLOW=1 NOTIFICATION_RESOURCE_AUTH_REF=<actual-reference> GOTOOLCHAIN=go1.25.8 make test-notification-db SLICE=moderation`.
Preserve one owning isolated resource supervisor, exact source, authorized caps and cleanup; no arbitrary/remote
DSN or automatic retry. Additional broker/replica/performance fixtures need their own approval. No previous
Foundation SQL receipt proves new feature source, no skipped fixture counts as PASS.

Use existing record-task.py only after full acceptance, citing the tested source ancestor and real UTC-Z
receipts; commit child checkbox and namespaced task record together. One child owner maintains progress under40
lines and handles actual participant evidence. Central owns the existing gate ledger; issues and draft PRs,
not copied review packets/status strings, establish assignments and review. No self-referential SHA requirement.
Independent cross-tool and human review plus current exact-head CI are required at Gate2. Task completion is
not whole-child merge/staging/archive/activation permission. Task completion grants no lifecycle authority; registered own-machine fixtures use the standing policy, while shared-host resources remain separately gated.

Focused code verification after owned packages exist: `(cd services/notification && GOTOOLCHAIN=go1.25.8 go test -race ./internal/application/usecase/moderation/... ./internal/application/usecase/digest/... ./internal/adapter/inbound/kafka/...)`.
Native generation commands are permitted only for owner-approved sets in B04; descriptor syntax or a mock port is not approval.
