# M1-06 contract-only Apply evidence

## Authorization and boundary

The Orchestrator supplied independent finalized-head PASS for PR #88
`81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d` and PR #90
`1988d5ef113dcf08e78a5cb3d79ba100c857b587`, each with 19 successful checks and three intentional skips,
then explicitly approved **Gate 1 for M1-06 at the reviewed exact SHA** and authorized all 14 contract-only tasks.
This supersedes the previous hold. It is supplied human review/approval, not this agent approving itself.

The worktrees were clean, on assigned branches, equal to the reviewed heads/upstreams. Fetch origin succeeded;
latest develop is eff1bd491e5ac03d76248430652f09997cba9dbc. No later member commits, reset or merge occurred.
OpenSpec spec-driven Apply instructions were read with all context artifacts; initial progress was 0/14.
The CLI emitted existing config rule-shape warnings (rules expected as arrays); shared config is outside this
scope and unchanged. Its generic three-track context does not override the reviewed two-supported-track contract.

All tasks below are contract-level reverification. No production services or new RPC/transport implementation
are included. ADR-0014 stays Proposed and is refined separately on PR #90; protocol acceptance and downstream
runtime completion do not block M1-06. Accepted ADR-0009 is preserved byte-for-byte, including its historical pin.

## Task-by-task completed acceptance evidence

The locked isolated suite is run via `npm --prefix docs/architecture/contracts/events/checks ci --ignore-scripts`
and `npm --prefix docs/architecture/contracts/events/checks test`. It passes 206 tests with zero failures/skips,
retaining the original 185 and the archive-independent inventory assertion. Test names below identify actual
passing checks, not future runtime claims. Documentation/ownership reviews accompany synthetic checks.

| Task | Completed acceptance evidence |
|---|---|
| 1.1 | Accepted committed ADR-0005/0007 reviewed; envelope/registry confirm 65,536 bytes, occurrence time, optional proven correlation, source+fact identity, privacy. `correlation canonical lowercase UUID`, origin-negative and identity-version fixtures pass. |
| 1.2 | Primary design/permanent catalog/registry have the same 14 full types, six cohorts, producer/topic/key and triggers/consumers. `primary design inventory contains exactly the fourteen registry types` and `all fourteen event-side aggregate/cohort handoffs match the committed lane contract` pass; legacy judge/runtime diff empty. |
| 2.1 | Ajv 8.18.0 Draft 2020-12 + ajv-formats compiles the envelope and every registry-selected schema. Every positive example, required/mistyped/UUID/date/numeric and terminal-verdict case passes; raw lexical/range cases preserve lossless int64 identity. |
| 2.2 | `moderation fixtures cover all six outcome and content combinations`, both failed precheck author/content/review cases and `two reminder recipients share contest subject and key, with distinct event IDs` pass. Producer comment/address/source/testcase extra-field negatives pass. |
| 2.3 | `consumer accepts future optional envelope and payload fields`, unsupported-before-valid marker, synthetic same-fact version pairs and replay/backlog/switch fixtures pass. Migration retirement requires parallel release and all-consumer migration; durable effect handoffs remain owner-scoped. |
| 2.4 | Known-source/topic/key/subject mismatches, correlation provenance, producer allowlists and actual raw byte boundary tests pass, including pretty whitespace, escaping, multibyte UTF-8 and 65,536/65,537-byte cases; compact fixture size is not substituted for original bytes. |
| 3.1 | Permanent contract index/catalog/semantics/approvals/handoffs/KPI audit linked and validated; no active-change dependency in permanent suite/docs. `integration-events.md` remains absent and explicitly unclaimed; M1-10/M1-13 handoffs recorded. |
| 3.2 | Locked contract suite, standalone synthetic archive check, strict change/all OpenSpec, Go 1.25.8 quick/full checks and documentation/scope/whitespace checks rerun; actual results recorded below and in progress.md. |
| 4.1 | `standings is independent of ratings; combined completion requires rating evidence` passes; immutable standings/rating-input/application identities and contest-level normal-rating uniqueness are handed to M2-01/M2-03, without implementing corrections/rerating. |
| 4.2 | Duplicate, old/new ordering, contribution replacement, late admission, unknown applicability, equal revision/AttemptID conflict and corrupt same-ID replay cases pass. Trusted receipt/admission/completion distinctions and authoritative background reconciliation stay M2-01-owned. |
| 4.3 | D01/D02 approvals reviewed; normal/catch-up uniqueness, old-grant-after-reschedule, expired grant/start cutoff, stable recovery and stale-worker illustration tests pass. Proposed detailed protocol review and durable authorization/fencing remain M1-10/M2-01 responsibilities. |
| 4.4 | KPI audit and D06 source/denominator/cohort/history/calendar/classification handoff reviewed; actual Pending, two-track enums and DSA contest guards pass. D05 concrete Auth follow-up proposal includes M1-13 prerequisites and atomic publication acceptance; no Auth/Analytics implementation added. |
| 4.5 | Declared-schema revision checks, opaque optional revision strings/objects/wide integers, numeric precision/fraction/exponent/overflow/malformed cases, unsupported-type payload skip and no-poisoned-marker checks pass. |
| 4.6 | Reviewed M1-13 committed db21357 lane registry contract matches unchanged event-side 14-type/six-cohort mapping. Concrete lanes, barriers, atomic publication/recovery stay M1-13-owned; inventory consistency and Problem-owned frontend moderation detail authorization handoffs reviewed. |

## Commands and actual results

- `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS on the clean reviewed baseline in both assigned worktrees.
- Locked npm installation: PASS, zero reported audit vulnerabilities; baseline/full isolated suite: 206 PASS.
- `npm --prefix docs/architecture/contracts/events/checks run test:archive`: isolated before/after suites PASS; no real active directory moved and no OpenSpec archive invoked.
- `openspec validate add-notification-event-contract --strict --no-interactive`: PASS after current metadata update.
- `openspec validate --all --strict --no-interactive`: PASS after current metadata update.
- `GOTOOLCHAIN=go1.25.8 make test`: PASS before task 3.2 was ticked, including Go tests/vet/race, website typecheck/tests/build, Compose and strict OpenSpec. Existing website lint warnings remain.
- Local Markdown links/anchors, schema/registry/examples immutability, planning/catalog consistency, scope and whitespace: PASS before completion; schema/registry/examples/check tools are byte-for-byte unchanged from the reviewed SHA, and no protected runtime paths changed.

Hosted checks must use the pushed completion SHA; previous green heads are historical evidence only. Both PRs
remain draft for final independent review. No merge, actual archive, force-push, deployment, provisioning,
managed email, protection bypass or other-agent worktree change is authorized or performed.


## Completed state

All 14 task boxes were checked sequentially only after their mapped checks and ownership/document review
passed; task 3.2 remained open until full verification ended successfully. OpenSpec Apply now reports 14 complete,
0 remaining. Gate 1 is approved from supplied human review/Orchestrator evidence, not inferred from the CLI.
Final independent review of the completion head remains pending; production runtime Apply stays excluded.
No failed local verification check occurred this session. Existing OpenSpec config-rule warnings/informational
long-requirement notices and website lint warnings are recorded without modifying shared tooling or weakening checks.
Final local summary: 11 authorized Markdown status/evidence files, 55 relative links/heading anchors valid,
zero whitespace errors; schema/registry/example/permanent-checker bytes unchanged. OpenSpec reports all_done
with total 14, complete 14, remaining 0. Strict validation passed one change and all 12 items. Hosted exact-head
results and independent completion-review request are recorded on the existing draft PR after push.
