# M1-11 independent review remediation evidence

ADR-0009 is **Accepted** under explicit Orchestrator architecture acceptance after independent Round 3 PASS.
The Orchestrator clarified that Auth/Notification/deployment owner reviews are implementation/managed-readiness
gates, not prerequisites for transport architecture acceptance. No owner sign-off evidence was supplied or
fabricated. ADR-0014 remains **Proposed** pending independent protocol review. Managed sending remains disabled
until all protocol, implementation, security, validity, capacity/isolation and owner activation gates pass.

Baseline PR #90: `8608a4c38a25f947e70a2f8e355fe029edd45a8f`; no post-reviewed commits or worktree modifications.
Accepted architecture: develop `a395294d89933c96354ab38512609b1d08178a39`, ADR-0005 and ADR-0007 read from
committed sources. Accepted ADR-0009's historical exact M1-06 review dependency: `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d` (draft PR #88).
Exact reminder schema and semantic handoff were read from that Git object, not an uncommitted member tree.
Auth adapter, SMTP tests/configuration and verification/password-reset source were inspected locally.

| Finding | Disposition | Remaining review |
|---|---|---|
| M1-11-01 | Ownership fencing, possible-start intent, stale sender, claim-expiry recovery, non-acceptance, accepted DATA/failed QUIT, lost DATA reply and post-acceptance crash obligations specified | Orchestrator-accepted missed-email trade-off; M1-10 schema/worker/transport tests and Auth regression evidence remain required |
| M1-11-02 | Corrected exact contract pinned; pending/claimed obsolete schedule work, expiry and reschedule handoff specified | D01 background authorization and D02 catch-up approved; ADR-0014 exact protocol review and runtime acceptance remain required |
| M1-11-03 | Separate credentials distinguished from shared quota; explicit Notification limits, retry budgets and reserved Auth capacity gate | Measured controlled-recipient burst evidence, sender/TLS/egress/runtime secret identity checks; managed sending disabled |

Validation in astracode-m1-11:

- `make test-quick`: PASS baseline.
- `openspec validate --all --strict --no-interactive`: PASS, 11 items; existing long-requirement informational notices.
- `make test`: PASS: Go test/vet/race, benchmark/JWK checks, website typecheck, 24 test files/620 tests, build, Compose and strict OpenSpec. Ambient Go 1.27 produced a required-version warning; explicit Go 1.25.8 rerun is recorded below.
- Local Markdown target validation: ADR's 10 relative targets exist; external RFC/GitHub links not fetched. References were verified against committed Git objects and current Auth source.
- `git diff --check`: PASS.
- Changed-file scope: ADR-0009 plus this directly necessary review evidence only. No runtime/CI/deployment changes.

No live email, relay quota/load test, recipient lookup RPC, managed secrets/resources or deployment was performed.
No runtime Apply, accepted ADR edits, OpenSpec archive, self-approval, merge or protection bypass occurred.
Hosted exact-head CI and independent re-review requests are recorded on existing draft PR #90 after push.

- `GOTOOLCHAIN=go1.25.8 make test`: PASS with the required toolchain, including all Auth regression suites. No new SMTP uncertainty/runtime claims are inferred from existing tests.
- Final local Markdown check: 11 relative targets in ADR-0009, all exist. Scope and whitespace rechecked before commit.


## Historical Round 2 dependency refresh

Starting PR #90 head: `b37d8133f92baa7598efd740fbf071f4fe92d6ef`, clean and matching upstream/draft PR.
M1-06 Round 2 checkpoint: `a7743a5890d01892a3545b0502ff5743448e1ff8` replaces the previously reviewed
`96e409ff830a18c458d83cb2e083fc866089b17d`. The exact committed reminder schema/semantic handoff were read
through Git objects. Changes here only refresh that dependency and the affected authorization handoff;
SMTP transport, delivery ownership and uncertainty approach are preserved. ADR status remains Proposed.

The recommended restricted background validity authorization requires a supplemental architecture decision,
with durable authorization linearization and reschedule/send race semantics. Catch-up reminders remain a
product recommendation. SMTP uncertainty, Problem-owned details, Auth publication follow-up and M3-04 KPI
handoffs remain pending their identified approvals; no recommendation is treated as accepted.

Round 2 checks from this worktree are recorded below; exact-head hosted evidence and independent Round 3
review request are posted to existing draft PR #90 after push. No runtime implementation is claimed.

- `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS on clean reviewed baseline.
- `GOTOOLCHAIN=go1.25.8 make test`: PASS after dependency/handoff refresh, including existing Auth regressions, website tests/build, Compose and strict OpenSpec. Existing website lint warnings remain.
- `openspec validate --all --strict --no-interactive`: PASS, 11 items; existing informational notices only.
- `python /tmp/check-r2-docs.py b37d813`: PASS, 2 changed Markdown files, 11 local links and applicable heading anchors, zero errors; external links not fetched.
- `git show a7743a5:docs/architecture/contracts/events/semantics.md` and the reminder schema: PASS, exact dependency inspected. These files are absent from this secondary branch and were read only through committed Git objects.
- `git diff --check`, reviewed-head two-file allowlist, unchanged SMTP section and Proposed-status assertions: PASS.
- No failed or skipped local verification checks in this round. No managed readiness, production mail or durable new runtime behavior tested/claimed.


## Orchestrator architecture finalization checkpoint

Starting reviewed head: `46297e3d612da09ef9c940496803cfd1230f85de`; latest fetched develop:
`eff1bd491e5ac03d76248430652f09997cba9dbc`. Worktrees were clean and matched their reviewed heads; no member
commits were reset, merged or discarded. Existing technical corrections remain intact.

The Orchestrator explicitly approved D01–D06 and ADR-0009 transport/uncertainty architecture, and clarified
that architecture acceptance does not require already-completed owner readiness reviews. ADR-0009 records
that supplied human acceptance after Round 3 review; it does not claim agent self-approval or owner signatures.
The new ADR-0014 detailed protocol is Proposed, not Accepted. Its initial committed version is
`75341a5e1399ba3e469032831d4be65fe08b738e`; final review is requested on this PR's pushed head.

D01 binds durable per-attempt authorization and a logical linearization point against rescheduling. A legitimate
authorized old-revision attempt may finish within its original bound; new obsolete grants and stale-worker
reuse remain forbidden. Proposed protocol details include idempotent recovery, immutable evidence, a 30-second
maximum grant, exclusive start deadlines and explicit physical-controller proof obligations. Contest transactions
and SMTP are not atomic. D02 catch-up shares normal reminder uniqueness and original start expiry. D03 no-uncertain
resend, Auth isolation, all privacy/security requirements and managed-disable gates remain intact.

ADR numbering was checked across fetched committed refs and active PRs: highest identifier 0013, no committed
0014. ADR-0014 is reserved here; no other worktree/branch or accepted ADR-0007 was edited. The canonical plan
is unchanged. Auth follow-up and M3-04/other owner handoffs are prepared in M1-06's permanent contracts.

Verification from astracode-m1-11:

- `GOTOOLCHAIN=go1.25.8 make test-quick`: PASS on reviewed clean baseline.
- `GOTOOLCHAIN=go1.25.8 make test`: PASS after finalization, including Auth regressions, website tests/build, Compose and strict OpenSpec; existing website lint warnings remain.
- `openspec validate --all --strict --no-interactive`: PASS, 11 items; existing informational notices only.
- Local Markdown links/anchors, status/approval/dependency consistency and scoped changed-file/whitespace checks: final results below.
- Exact M1-06 contract is `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d`; schema/semantic/approval evidence read from committed Git objects. Primary source files remain absent locally on this secondary branch.

Per explicit Orchestrator clarification, finalized exact-head review precedes M1-06 contract-only Apply. All
14 boxes remain unchecked; no Apply was run. This does not require another milestone's runtime completion.
Both PRs remain draft pending independent final artifact/protocol review; no merge, archive, deployment,
provisioning, managed email, protection bypass or production runtime work occurred. Synthetic examples do not
prove durable protocol/runtime correctness. Exact-head hosted results are recorded on existing PR #90 after push.

Final local checks: 3 ADR/evidence files only; 13 relative Markdown targets/applicable anchors valid; whitespace clean. ADR-0009 Accepted, ADR-0014 Proposed, exact M1-06 pin and retained owner/managed-disable gates asserted. The first M1-06 finalization head had a shared-index merge conflict that prevented PR-triggered Actions; a scoped index-placement follow-up makes the final pinned head mergeable without merging develop. Hosted evidence must refer to the final head, not a previous green run.

## Final M1-06 contract-only Apply checkpoint — separate from Accepted ADR history

Independent finalized-head review passed M1-06 `81ad219f71c0172b84f4e35ca94c4b14ccb2ce2d` and M1-11
`1988d5ef113dcf08e78a5cb3d79ba100c857b587`. The Orchestrator explicitly approved M1-06 Gate 1 at that exact
reviewed SHA and authorized all 14 contract-only Apply tasks. They are reverified complete at
`84fa257a57c6fb5f43282e8748e8b41ffb4d9135` (existing draft PR #88), with 206 isolated tests, archive independence,
strict validation, Go 1.25.8 quick/full and documentation/scope checks. This final Apply checkpoint is recorded
here separately; Accepted ADR-0009 and its historical review pin are unchanged.

ADR-0014 remains Proposed with focused R01/R02 refinements and independent re-review required; see
[focused protocol evidence](0014-review-evidence.md). Protocol acceptance and downstream runtime completion
are not blockers for the completed M1-06 contract scope. All owner implementation and managed-activation gates
remain mandatory; managed email stays disabled. Exact final-head hosted evidence follows on the existing PRs.
