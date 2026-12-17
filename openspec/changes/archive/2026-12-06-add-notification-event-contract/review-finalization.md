# Historical architecture finalization checkpoint

This checkpoint subsequently passed independent review; the Orchestrator approved Gate 1 at
`81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d`. See [contract Apply evidence](apply-evidence.md) for the current
14/14 completion. The earlier hold and prepared evidence below are retained as history.

## Human decisions and remaining gates

The Orchestrator supplied independent Round 3 PASS for PR #88 a7743a5 and PR #90 46297e3, then explicitly
approved D01–D06 and ADR-0009's shared transport/uncertainty architecture. See the permanent
[approval record](../../../../docs/architecture/contracts/events/approvals.md) and
[handoffs](../../../../docs/architecture/contracts/events/handoffs.md). No GitHub reviewer identity or owner
sign-off is fabricated. Supplied human decisions are separate from this agent's verification.

The Orchestrator clarified that Auth/Notification/deployment owner reviews are mandatory implementation and
managed-readiness gates, not prerequisites for ADR-0009 architecture acceptance; no such reviews were supplied.
ADR-0009 can be Accepted on PR #90. New ADR-0014 is Proposed and requires independent review before acceptance
or runtime. Its initial committed protocol is `75341a5e1399ba3e469032831d4be65fe08b738e` on PR #90.

The Orchestrator separately clarified: “Finalized exact-head review must precede M1-06 contract-only Apply;
leave task boxes unchecked.” Thus Gate 1 for this finalized checkpoint remains PENDING and all 14 tasks remain
unchecked. No OpenSpec Apply was executed. Contract finalization/preparation below is authorized; no later
milestone's runtime completion is required to complete M1-06 after Gate 1.

## Prepared evidence for the 14 contract tasks

| Task | Prepared contract-level evidence; reverify/execute under Apply after formal Gate 1 |
|---|---|
| 1.1 | Accepted ADR-0005/0007 committed baseline; approval record; envelope byte/time/correlation/privacy and replay tests |
| 1.2 | Permanent catalog and primary design list all 14 types; registry/cohort equality tests; no legacy judge diff |
| 2.1 | Ajv Draft 2020-12 + formats validates every schema/fixture; exact raw numeric/revision guards and malformed/missing/type cases |
| 2.2 | Existing problem/quiz moderation and precheck outcomes, author/review identities, two recipients; producer privacy allowlists |
| 2.3 | Optional fields, unsupported versions without effect markers, stable fact/version/replay/backlog fixtures; runtime effect handoffs |
| 2.4 | Producer and consumer source/topic/key/subject, correlation provenance and 65,536/65,537 actual raw UTF-8 boundaries |
| 3.1 | Permanent architecture contract index, catalog/semantics/approvals/handoffs/KPI links; planned integration-events.md still absent, no claim it exists |
| 3.2 | Locked suite, strict change/all OpenSpec, Go 1.25.8 quick/full checks, Markdown links/anchors and scope/whitespace evidence |
| 4.1 | Separate standings and combined-finish fixtures, immutable rating evidence; M2-01/M2-03 durable uniqueness ownership retained |
| 4.2 | Duplicate/stale/rejudge/late/replay/unknown and equal AttemptID/conflicting verdict cases; M2-01 authoritative admission/recovery handoff |
| 4.3 | D01/D02 approved policy, Proposed ADR-0014 binding/recovery/deadline/race matrix, bounded old-grant examples, M1-10/M2-01 runtime gates |
| 4.4 | Complete KPI audit with D06 M3-04 responsibility; two supported tracks/DSA contest guard; concrete D05 Auth proposal and prerequisites |
| 4.5 | Selected-schema revision/identity lexical validation; unknown optional strings/objects/wide numbers, unsupported payload skip and precision-loss tests |
| 4.6 | Unchanged approved 14-type/six-cohort mapping against M1-13 db21357; lane/runtime ownership, Problem details and all owner handoffs |

## Archive maintainability and scope

The original inventory assertion now reads permanent catalog.md rather than an active OpenSpec path and still
checks all 14 types against registry.json. A separate planning comparison validates the primary design table.
The isolated archive fixture copies only permanent contract tools/docs/dependencies into a temporary tree,
runs all contract/policy suites with a synthetic active change, moves ONLY that synthetic directory under a
synthetic archive and runs them again. Each run contains at least the original 185 checks. Real worktree/change
is never moved; no OpenSpec archive command runs. Permanent docs have no active-change links.

The fixture clears inherited NODE_TEST_CONTEXT for its child runner and requests TAP explicitly. Its first
iteration failed only because nested Node test output was inherited/suppressed; the harness was corrected,
and the final isolated and full suites pass. An intermediate local link check identified this not-yet-created
review file; it now exists and final link checks are rerun. No remaining failed check is hidden.

Approved scope: current change artifacts, permanent event contracts/checks/index, supplemental ADR and directly
necessary ADR evidence in the two assigned worktrees. Registry/cohort mapping is unchanged. Reminder schema
changes describe normal/catch-up and exclusive expiry without adding types/fields; positive examples are
logically distinct. No accepted ADR-0005/0007, runtime, protobuf, migration, gateway, deployment, infrastructure,
shared CI, canonical delivery plan or another owner's worktree/branch is changed.

## Verification commands and results

- Baseline `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS in both worktrees; prior locked contract baseline: 185 PASS.
- `npm --prefix docs/architecture/contracts/events/checks ci --ignore-scripts`: PASS, pinned dependency installation, zero audit vulnerabilities.
- `npm --prefix docs/architecture/contracts/events/checks test`: PASS, 206 checks, zero failures/skips; original 185 retained plus policy/archive/catch-up coverage.
- `npm --prefix docs/architecture/contracts/events/checks run test:archive`: PASS; isolated before/after suites pass without touching real active change.
- `openspec validate add-notification-event-contract --strict --no-interactive`: PASS.
- `openspec validate --all --strict --no-interactive`: PASS, 12 items; existing informational long-requirement notices.
- `GOTOOLCHAIN=go1.25.8 make test`: PASS; existing website lint warnings remain. No new durable runtime correctness inferred.
- Markdown local links/heading anchors, planning/catalog/registry consistency, unchanged cohort mapping, whitespace and changed-file allowlist: final results recorded after checks below.

Exact-head hosted results and independent review requests are posted to existing draft PRs after push. No task
is marked complete on this preparation evidence; formal Gate 1 review precedes the authorized contract-only Apply.

Final local verification: 19 authorized changed files; 13 changed Markdown files, 55 local links/anchors, zero errors. Registry/cohort mapping is byte-for-byte unchanged; all 14 task boxes remain unchecked. Protected runtime/legacy-judge/protobuf/migration/gateway/deployment/shared-CI diffs are empty. External links are pinned committed references, not live-service readiness evidence.

Hosted-trigger investigation: the first finalization head ce39c1e had no GitHub Actions runs because GitHub reported a documentation-only merge conflict. M1-03 had changed the adjacent REST table entry on develop. The completed event index was moved to an independent section, preserving the existing table and allowing both contributions to merge cleanly. A virtual `git merge-tree --write-tree --name-only` check verifies mergeability without modifying either worktree or merging develop. No earlier green head is presented as final-head CI evidence.
