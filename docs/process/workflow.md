# AstraCode developer workflow

Deliver a small, testable product outcome on a short-lived branch from current
`develop`. Continue an existing PR when it already owns the work. Use the issue
for acceptance criteria and dependencies, the PR for review, and GitHub Actions
for test results. Link the relevant run or report once.

This guide supersedes earlier process instructions in sprint plans, feature
packets, OpenSpec change notes and agent handoffs, including in-flight work.
Keep prior reviews and immutable records. No conversion of existing PRs is
required. Technical specifications, accepted ADRs, security controls, resource
permissions and release requirements still apply.

## 1. Ownership

Give each contributor a product feature or bounded engineering capability.
Identify the user goal, owning module, deliverable, acceptance criteria, contracts,
dependencies, architecture constraints, suggested approach and tests in the
existing issue, change or PR. The feature owner handles integration. Review and
coordination are shared responsibilities. Do not assign permanent evidence,
review relay or Foundation roles.

Run autonomous test loops only on a feature branch with an iteration cap and
automated stop condition, outside sandbox, authentication, outbox and production
deployment code. Keep secrets, personal data and private testcases out of logs.

Work independently in separate worktrees. Agree on shared files and interfaces
before editing. When blocked, tell the dependency owner directly what is missing,
why it matters and a concrete fix. Continue independent work. Escalate only
decisions needing owner authority. Never use production mocks to conceal gaps.

## 2. Risk and verification

Use the highest applicable level across the diff and its effects. A read endpoint
that changes authorization is high risk. A documentation label cannot lower the
risk of a change to an enforcement script.

| Level | Examples | Required verification and review |
| --- | --- | --- |
| 1 · Standard | UI, routine CRUD, read-only endpoints, docs, local refactoring | Targeted tests, relevant contracts, normal GitHub review and all required CI |
| 2 · Business-critical | Contest scoring, Submission, Notification delivery, moderation, cross-service integration, transactions | Level 1 plus independent technical review, targeted integration, regression and failure-path tests, and end-to-end checks where applicable |
| 3 · High-risk | Auth, permissions, secrets, migrations, sandbox, infrastructure, deployment controls, destructive actions and production settings | Level 2 plus safety and compatibility checks, rollback and recovery analysis, necessary authorized environment tests and minimal durable operational records. Obtain explicit owner authorization before sensitive operations |

One qualified independent GitHub review can satisfy both technical and repository
review where the rules permit. A review grants no operational authority.

### Owner-authorized review exception

During the owner-authorized accelerated AstraCode feature campaign, exact-head
technical self-review may satisfy the independent technical review requirement
for campaign PRs into `develop`. The owner extended this exception to F-18
System Design, including its S2 integration, in addition to the original 20
features, their integration and archival. F-19 remains outside the campaign.
The exception ends with the campaign.

Inspect the full diff against the intended base using Gate 2, including
authorization, privacy, concurrency, idempotency, contract and migration
compatibility, and failure recovery. Correct defects and repeat the affected
review on the final head. Record the SHA, findings and tests in the PR.
A separate reviewer can assist. A technical self-review never counts as
a GitHub approval. The existing owner exception can satisfy only that GitHub
approval gate after all other conditions below pass.

Outside the campaign the repository owner designates ChatGPT as the
independent technical reviewer for PRs into `develop`. Codex may use the existing owner bypass for
the GitHub approval requirement alone when all of the following hold.

- An independent ChatGPT technical PASS or the campaign review above covers the exact current PR head.
  Record the reviewed SHA and scope in the PR. Preserve unchanged accepted
  scope and review any new delta and affected dependencies.
- All required CI passes on the current merge candidate. Confirm base
  compatibility and resolve all conflicts and technical or security findings.
- GitHub approval is the only remaining blocker. Recheck the head at merge.
  If it changed or any other gate blocks the merge, stop and re-evaluate.

Keep branch protections and rulesets intact. Never fabricate a GitHub review.
This exception grants no release or environment authority. It cannot waive
operational, security, deployment, recovery or production controls.

## 3. Branches, environments and releases

Keep branch protections, CI and the review requirements in section 2 intact. GitHub Actions owns CI
and immutable publication. Argo CD reconciles authorized application releases.
Follow develop → S2 staging → release tag → main → production manual Sync using
the tested digests. Respect the contest deployment freeze and
[ADR-0017](../architecture/adr/0017-s2-on-demand-and-application-gitops.md).
Maintain credential isolation, admission, migration fencing, signed artifacts,
rollback checks, budget controls and production approvals.

For [S1 production promotion](../architecture/s1-release.md), the authenticated
repository owner may explicitly approve the protected GitHub job even when
they submitted it. This applies only to production GitOps eligibility. An
owner-authorized PR review exception cannot replace that decision. Content
moderation still requires a separately authorized Moderator who is independent
of the author. The owner may act in that role only on eligible contributions
by others, using the normal claim and decision APIs.

## 4. Change lifecycle

1. **Specify.** Confirm the business outcome and acceptance criteria. For product
   behaviour use the existing OpenSpec change or propose a scoped change. Read
   relevant specs, ownership boundaries, ADRs and cited NFRs. Define interfaces
   before implementation or consumption. Agree on compatibility and failure cases.
   Pure documentation, workflow maintenance and local refactoring without behaviour
   changes can use the PR directly. See [standalone ADRs](#10-adrs).
2. **Implement.** Follow the owning module's conventions. Keep rules in domain
   and application use cases, dependencies behind ports and composition in the
   composition root. Gin routers register routes and middleware. Handlers map
   requests and responses. Preserve service-owned storage, transaction boundaries,
   outbox and attempt correlation. Use existing generators and shared contracts.
   Include the UI, persistence, failure handling and tests needed for the slice.
3. **Verify.** Use targeted checks and `make test-quick` during development.
   Run applicable formatting, vet, race, contract, architecture, integration and
   build checks. Cover every changed scenario with a test or a recorded manual
   result (NFR-D09). Run `openspec validate --all --strict --no-interactive`
   for OpenSpec changes. Use `make test` when full local coverage is needed.
   Reuse green trusted CI for equivalent source, configuration and dependencies.
   Investigate failures and disclose gaps.
4. **Review.** Use the [PR template](../../.github/pull_request_template.md).
   Review code and tests against the criteria and risk level. Recheck new deltas
   and affected dependencies. Reuse accepted unchanged scope unless invalidated.
   Current candidate coverage and repository approval rules still apply.
5. **Merge.** Require the slice's criteria, valid contracts, architecture compliance,
   resolved conflicts and blocking findings, required reviews and green required
   CI. Keep incomplete behaviour disabled. A dependency needs a compatible
   implementation or agreed contract for the work at hand. Unrelated archives
   and paperwork do not block progress.
6. **Integrate and demonstrate.** Use the authorized pipeline. Verify the critical
   journey, smoke checks and relevant recovery paths in the appropriate integrated
   environment. Keep unfinished or unapproved channels disabled. Record remaining
   limitations and close the issue once its acceptance criteria are met.

## 5. Gate 1 checklist — spec review

Gate 1 is a historical name for checking scope, testable SHALL and WHEN/THEN
scenarios, conflicts with existing specs, design constraints and contract impact.
Use `openspec list` and the existing change folder. Mark changed API, event,
proto and gateway contracts BREAKING or NON-BREAKING. No obligatory draft-only
PR, task count or separate permission to begin ordinary implementation.

## 6. Gate 2 checklist — PR review

Gate 2 means review of business correctness, architecture, API compatibility,
authorization, privacy, data integrity, error handling, concurrency, transaction
semantics, test quality and maintainability. Use normal GitHub review or the
[owner-authorized review exception](#owner-authorized-review-exception).
Never self-approve, fabricate approval or bypass any other required gate.

## 7. Definition of done (per change)

Done requires accepted business behaviour, compliant architecture, working
contracts and integration, passing relevant tests and required CI, completed
review, a verified critical journey and disclosed limitations. A merged change
can still need integration. A disabled implementation is not live acceptance.

Use OpenSpec task checkboxes for implementation progress. Archive eligible changes
with the official OpenSpec CLI, review the resulting spec sync and validate
strictly. Never hand-edit canonical specs. Keep the change active if required
behaviour is still missing. No separate archive permission, receipt PR or
post-archive evidence cycle for ordinary features. Respect explicit safety gates
such as controlled mail delivery, operational readiness and contract publication.

## 8. Agents and evidence

Use [AGENTS.md](../../AGENTS.md) for code boundaries. PRs, commits, reviews,
test reports, deployment history and issue criteria are the default evidence.
Session notes are optional. No duplicate ledger, source-hash diary, receipt per
checkpoint or evidence-only commit. Retain existing records and machine inputs
used for safety, reproducibility, authorization or deployment. Never publish secrets.

Report **FEATURE**, **DONE**, **IMPLEMENTATION**, **TESTS**, **PR / COMMIT**,
**BLOCKER + PROPOSED SOLUTION** and **NEXT** concisely. Use IN PROGRESS,
IMPLEMENTED, REVIEW READY, MERGED, INTEGRATED, VERIFIED or BLOCKED. For a blocker,
give the technical impact and proposed fix. Reserve VERIFIED for demonstrated results.

## 9. Changing product documents

Change PRD, FRD and NFR by owner-reviewed PR when product scope or targets change.
Recheck affected work. Foundation F01–F09 is complete and maintenance-only.
Preserve accepted artifacts. Limit changes to reproducible product blockers,
security, correctness or data integrity problems, essential compatibility and
actual operational failures. Assign new work to product owners.

## 10. ADRs

Use an ADR for decisions costly to reverse or spanning capabilities. Author it
directly under `docs/architecture/adr/` as Proposed. Obtain independent human
review through a documentation PR. Maintainers decide acceptance or rejection.
Accepted ADRs are immutable and can be superseded by a later decision.
Standalone ADRs require applicable documentation checks, repository CI and
decision-specific criteria, with no OpenSpec proposal, tasks, progress file,
archive or staging deployment solely for authorship.
