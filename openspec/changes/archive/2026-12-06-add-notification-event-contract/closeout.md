# M1-06 final acceptance and lifecycle preparation

## Accepted completion checkpoints

Independent completion review PASSED PR #88 `84fa257a57c6fb5f43282e8748e8b41ffb4d9135` and PR #90
`2cb33618b5a1bf4525b73594eedd188c8372708c`, each independently verified with 19 successful hosted checks
and three intentional skips. The Orchestrator accepts all 14 M1-06 contract tasks and explicitly accepts
ADR-0014, including ADR0014-R01/R02 and the reviewed bounds. This records supplied human acceptance, not
agent self-approval or a fabricated GitHub review. Prior approval records are retained as history.

Gate 1 and contract completion remain accepted; all 14 boxes stay checked. The schemas, registry, examples,
14 types, six ordering cohorts, permanent checker/archive suite and existing task evidence are unchanged.
ADR-0009 is byte-for-byte preserved. [Accepted ADR-0014](https://github.com/nvawntien/astracode/blob/8a498df41da02349cfa61ba90c94d7f974146737/docs/architecture/adr/0014-contest-reminder-authorization.md) is pinned at acceptance checkpoint `8a498df41da02349cfa61ba90c94d7f974146737`; accepted protocol semantics remain those reviewed at `2cb33618b5a1bf4525b73594eedd188c8372708c`. No new remediation/runtime scope is added.

## Latest develop and integration

Fetched develop is `eff1bd491e5ac03d76248430652f09997cba9dbc`. Both assigned worktrees started clean at the
reviewed heads and matched upstream. Virtual merge-tree checks against develop show no content conflict;
no merge, rebase, reset or other owner's worktree modification is performed. Actual PR mergeability was
MERGEABLE with reviewDecision REVIEW_REQUIRED. Recheck these facts against latest develop before merging.

ADR-0014 is present only on PR #90 across fetched committed refs; there is no competing 0014 on active PR #92
or the other committed refs. Later uncommitted work is not inspected or claimed. Protocol acceptance and
identifier coordination do not waive formal GitHub review or any downstream owner proof requirement.

## Gate 2 readiness against the repository PR template

| Requirement | Evidence / remaining action |
|---|---|
| Gate 1 and scope | Explicit approved exact SHA recorded; 14/14 tasks accepted; new commits only acceptance/lifecycle metadata |
| CI/local verification | Reviewed heads green; new acceptance heads must pass their own hosted checks. Go 1.25.8 quick/full, locked 206-test suite, strict OpenSpec and docs checks rerun |
| Delta scenarios | Every checked task maps actual tests/manual contract review in [apply-evidence.md](apply-evidence.md); all prior accepted technical corrections retained |
| Independent/cross-agent review | Completion PASS supplied by Orchestrator; formal GitHub approval and reviewer/tool attribution for the template remain for the actual reviewer, not fabricated |
| Doc impact | Existing NON-BREAKING event contracts/delta and supplemental ADR cover scope. No runtime structure/data/deployment change. Planned application.md/data.md/integration-events.md are absent and unclaimed; existing security.md is unchanged, runtime owner updates remain separate |
| Feature flag/UI | No new running user-facing feature or UI; screenshots not applicable. Managed email stays disabled |
| Secrets/scope | Synthetic identifiers only; no production runtime, config, migrations, protobuf, infrastructure or shared CI changes |
| Formal review and readiness | Both PRs deliberately stay draft. GitHub shows REVIEW_REQUIRED, so Gate 2 formal approval and ready conversion are not self-certified |

Effective develop rules were read through `/repos/nvawntien/astracode/rules/branches/develop`: one approval,
last-push approval, resolved review threads, extra approval for unattributed changes when applicable, and 17
required status contexts. No code-owner review is currently required. The legacy protection endpoint returned
404; this was a diagnostic fallback, not evidence that rules are absent. No protection was changed/bypassed.

## Bounded documentation-only staging substitution proposal

**ID:** M1-06-CONTRACT-STAGING-SUBSTITUTION. **Status: PROPOSED — explicit Orchestrator approval required.**

Workflow §10 exempts ADR-only work from staging, but no equivalent general exception was found for an OpenSpec
contract-only change. Workflow §4 step 8 and §7 item 2 still list staging before archive. Therefore contract
completion is accepted, while lifecycle archive remains blocked on an explicit decision. No staging/Azure
resources may be started under this proposal.

Proposed exception, only for this M1-06 change and its exact approved final acceptance/merge candidate:

1. Substitute documentation/contract acceptance for a staging deployment ONLY when the entire PR diff is
   confined to `docs/architecture/contracts/` and `openspec/changes/add-notification-event-contract/`, including
   isolated verification tooling. It must add no production service/worker, executable application dependency,
   migration, protobuf, gateway, deployment/infra/config or shared CI change.
2. Require independent contract/completion review, formal Gate 2 approval, all 14 tasks accepted, locked schema/
   routing/privacy/compatibility/raw-byte/archive tests, strict OpenSpec, Markdown/anchor checks and current
   exact-head plus post-merge develop CI. Verify artifact hashes and no runtime diff before approving archive.
3. Apply the substitution only to workflow staging evidence for this contract-only scope. It does NOT waive
   required reviews/checks, explicit merge authorization, canonical-spec archive through OpenSpec, or any
   M1-10/M2-01/other runtime staging/security/deadline/fencing/recovery/managed-readiness obligations.
4. Bind approval to the reviewed final acceptance head/merge candidate recorded on PR #88; any scope expansion
   invalidates it. A future general documentation-only workflow policy requires its own authorization.
5. Even if approved, require SEPARATE explicit archive authorization after merge. No archive command or direct
   canonical spec edit is performed now. If declined, retain the ordinary lifecycle and await a separately
   authorized staging path; do not fabricate deployment evidence or provision resources.

Rationale: these contracts are not a deployed runtime feature; deploying an unchanged stack would not prove
new producer/consumer/RPC correctness. Actual runtime acceptance stays with its owners. This proposal is a
bounded governance decision, not a silent exception or a claim that synthetic tests prove durable behavior.

## Proposed merge/archive sequence — no execution authorized here

1. Keep both PRs draft; obtain formal GitHub review/last-push approval, resolve any review threads and verify
   acceptance-head CI. Obtain explicit final merge authorization before ready conversion or merge.
2. Prefer PR #90 first so Accepted ADR-0014 is on develop, then recheck PR #88 mergeability/required checks
   against that updated develop and merge only under authorization. Never bypass branch rules or force-push.
3. M1-11 follows ADR-only workflow §10: no OpenSpec Apply/archive or staging deployment is needed.
4. For M1-06, obtain explicit approval of the bounded staging substitution above (or satisfy the normal
   separately authorized staging requirement), and separate archive authorization. Until then, do not archive.
5. After the authorized merges/lifecycle decision, perform the OpenSpec archive in a follow-up on develop,
   updating canonical notification specs ONLY through archive. Rerun strict all validation, permanent contract
   tests and link checks on the actual archived tree; confirm the schemas/catalog are preserved. Close the
   change only after the applicable lifecycle criteria are actually satisfied.

No deploy, tag/release, resource provisioning, managed-email activation or downstream runtime work is part of
this sequence's current authorization. Review/merge/archive/provisioning remain separate decisions.

## Verification record

Final local verification and exact acceptance-head hosted evidence are recorded before/after push respectively.
Earlier green reviewed heads are historical acceptance evidence, not substitutes for new-head CI.


Final local results: Go 1.25.8 quick/full verification PASS; locked 206-test suite and isolated archive test PASS;
strict change/all OpenSpec PASS (12 items); local Markdown targets/anchors and whitespace clean. This closeout
changes three Markdown acceptance/progress records only. All schemas, registry, examples, check tools, task
checkboxes and apply-evidence.md bytes match reviewed completion head 84fa257. No production/runtime diff.
No local test/check failed; existing website warnings/OpenSpec informational notices remain. Legacy protection
lookup returned 404 and effective requirements were read through the rules endpoint, without changing settings.
The staging substitution remains PROPOSED; green checks do not approve that exception or authorize archive.
